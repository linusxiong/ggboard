// Package lint holds the project's own Go rules. Each one stops a mistake of MISTAKES.md from coming back: an entry
// belongs here when a type checker can recognise its pattern and today's code is free of it, or says why it is not.
// The table "已由 lint 固定的条目" in MISTAKES.md lists every rule with its entries; cmd/gglint runs them.
//
// A finding that is right as it stands is silenced where it is, with a reason:
//
//	//gglint:ignore pointerkey -- the flight holds the slice, so its address cannot be reused
//
// The comment goes on the line of the finding or on the line above it. One without a reason, one that names no rule and
// one that silences nothing are findings themselves.
package lint

import (
	"errors"
	"fmt"
	"go/token"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/packages"
)

// Rule is an analyzer with the MISTAKES.md entries it enforces.
type Rule struct {
	*analysis.Analyzer
	Mistakes []int
}

// Rules returns every Go rule, by name.
func Rules() []Rule {
	return []Rule{
		{batchSize, []int{355}},
		{bulkQueue, []int{40}},
		{deleteBind, []int{44}},
		{detachedCtx, []int{39}},
		{etagCompare, []int{115}},
		{ginBind, []int{319}},
		{gormEmbedded, []int{96}},
		{gormReuse, []int{20}},
		{hostPort, []int{117}},
		{lateRelease, []int{239}},
		{logPath, []int{62, 266}},
		{nilResult, []int{171}},
		{pointerKey, []int{63}},
		{rawSQL, []int{248}},
		{secretLog, []int{57}},
		{serveMemory, []int{354}},
		{slogPointer, []int{31}},
		{sqlTime, []int{19}},
		{timeEqual, []int{227}},
		{unusedError, []int{50}},
	}
}

// Finding is one problem at a position. File is relative to the directory that was checked.
type Finding struct {
	File    string
	Line    int
	Column  int
	Rule    string
	Message string
}

func (f Finding) String() string {
	return fmt.Sprintf("%s:%d:%d: %s (%s)", f.File, f.Line, f.Column, f.Message, f.Rule)
}

// SortFindings orders findings by position and drops repeats: a package and its test variant report the same file.
func SortFindings(fs []Finding) []Finding {
	slices.SortFunc(fs, func(a, b Finding) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		if a.Column != b.Column {
			return a.Column - b.Column
		}
		return strings.Compare(a.Rule+a.Message, b.Rule+b.Message)
	})
	return slices.Compact(fs)
}

// Run checks the packages that match patterns, tests included, with every rule. dir is the module root.
func Run(dir string, patterns ...string) ([]Finding, error) {
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadSyntax | packages.NeedModule, Dir: dir, Tests: true}, patterns...)
	if err != nil {
		return nil, fmt.Errorf("lint: load packages: %w", err)
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("lint: no packages match %s", strings.Join(patterns, " "))
	}
	// A package that does not compile would be skipped, which looks the same as one without findings.
	var broken []error
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			broken = append(broken, e)
		}
	})
	if len(broken) > 0 {
		return nil, fmt.Errorf("lint: the code does not compile: %w", errors.Join(broken...))
	}

	rules := Rules()
	analyzers := make([]*analysis.Analyzer, len(rules))
	known := map[string]bool{}
	for i, r := range rules {
		analyzers[i] = r.Analyzer
		known[r.Name] = true
	}
	graph, err := checker.Analyze(analyzers, pkgs, nil)
	if err != nil {
		return nil, fmt.Errorf("lint: %w", err)
	}
	at := func(p token.Position, rule, msg string) Finding {
		if rel, err := filepath.Rel(dir, p.Filename); err == nil {
			p.Filename = filepath.ToSlash(rel)
		}
		return Finding{File: p.Filename, Line: p.Line, Column: p.Column, Rule: rule, Message: msg}
	}

	// A file is parsed once for its package and once more for the test variant, so directives are keyed by position.
	ignores := map[string]*ignore{}
	var out []Finding
	for _, pkg := range pkgs {
		for _, file := range pkg.Syntax {
			for _, group := range file.Comments {
				for _, c := range group.List {
					ig, ok := parseIgnore(c.Text)
					if !ok {
						continue
					}
					f := at(pkg.Fset.Position(c.Pos()), "ignore", "")
					switch {
					case !known[ig.rule]:
						f.Message = fmt.Sprintf("no rule is named %q", ig.rule)
						out = append(out, f)
					case ig.reason == "":
						f.Message = "say why the finding is right as it stands: //gglint:ignore " + ig.rule + " -- <reason>"
						out = append(out, f)
					default:
						ig.at = f
						ignores[fmt.Sprintf("%s:%d:%s", f.File, f.Line, ig.rule)] = &ig
					}
				}
			}
		}
	}
	silenced := func(f Finding) bool {
		for _, line := range []int{f.Line, f.Line - 1} {
			if ig := ignores[fmt.Sprintf("%s:%d:%s", f.File, line, f.Rule)]; ig != nil {
				ig.used = true
				return true
			}
		}
		return false
	}
	for _, act := range graph.Roots {
		if act.Err != nil {
			return nil, fmt.Errorf("lint: %s: %w", act, act.Err)
		}
		for _, d := range act.Diagnostics {
			if f := at(act.Package.Fset.Position(d.Pos), act.Analyzer.Name, d.Message); !silenced(f) {
				out = append(out, f)
			}
		}
	}
	for _, ig := range ignores {
		if !ig.used {
			ig.at.Message = "silences nothing: remove it"
			out = append(out, ig.at)
		}
	}
	return SortFindings(out), nil
}

type ignore struct {
	rule, reason string
	at           Finding
	used         bool
}

// parseIgnore reads "//gglint:ignore <rule> -- <reason>".
func parseIgnore(comment string) (ignore, bool) {
	rest, ok := strings.CutPrefix(comment, "//gglint:ignore")
	if !ok {
		return ignore{}, false
	}
	rule, reason, _ := strings.Cut(rest, "--")
	return ignore{rule: strings.TrimSpace(rule), reason: strings.TrimSpace(reason)}, true
}
