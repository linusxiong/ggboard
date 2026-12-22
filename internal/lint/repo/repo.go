// Package repo checks the files a Go analyzer does not see: documents, workflows, the Dockerfile and shell scripts.
// Like the rules of package lint, every check stops mistakes of MISTAKES.md from coming back.
package repo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/linusxiong/ggboard/internal/lint"
)

// Rule is a check over the repository's files with the MISTAKES.md entries it enforces.
type Rule struct {
	Name     string
	Doc      string
	Mistakes []int
	run      func(*check)
}

// Rules returns every repository check, by name.
func Rules() []Rule {
	return []Rule{
		{"binaries", "no compiled program is committed", []int{205}, binaries},
		{"dependabot", "every Dependabot group names its patterns", []int{312}, dependabot},
		{"docpairs", "both languages of a document have the same outline and link to their own language", []int{158}, docPairs},
		{"docrefs", "links between documents and references to their sections lead somewhere", []int{92}, docRefs},
		{"dockerfile", "every file that steers pnpm is copied before the install", []int{58}, dockerfile},
		{"invisible", "no invisible character in a source file", []int{132}, invisible},
		{"mistakes", "entries, index and references of MISTAKES.md agree, and it lists every rule", []int{92, 389}, mistakes},
		{"shell", "no shell pattern that fails, kills or deletes by accident", []int{22, 65, 175, 311, 322}, shell},
		{"tables", "every table row has the cells of its header", []int{32, 87, 90}, tables},
		{"toolversions", "Go, Node, pnpm, govulncheck and golangci-lint have one version everywhere", []int{338, 346}, toolVersions},
		{"workflowref", "a reusable workflow builds the ref it is given, not its caller's", []int{225}, workflowRef},
	}
}

// Check runs every check on the files git tracks under root, and on new ones it does not ignore.
func Check(root string) ([]lint.Finding, error) {
	ls := exec.CommandContext(context.Background(), "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	ls.Dir = root
	out, err := ls.Output()
	if err != nil {
		return nil, fmt.Errorf("repo: git ls-files: %w", err)
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("repo: %w", err)
	}
	defer func() { _ = dir.Close() }()
	files := map[string][]byte{}
	for name := range strings.SplitSeq(string(out), "\x00") {
		if name == "" || strings.HasPrefix(name, ".claude/") {
			continue
		}
		info, err := dir.Lstat(filepath.FromSlash(name))
		if errors.Is(err, fs.ErrNotExist) || err == nil && !info.Mode().IsRegular() {
			continue // deleted but not committed yet, a link, a submodule
		}
		if err != nil {
			return nil, fmt.Errorf("repo: %w", err)
		}
		if files[name], err = dir.ReadFile(filepath.FromSlash(name)); err != nil {
			return nil, fmt.Errorf("repo: %w", err)
		}
	}
	return checkFiles(files), nil
}

func checkFiles(files map[string][]byte) []lint.Finding {
	c := &check{files: files}
	for _, r := range Rules() {
		c.rule = r
		r.run(c)
	}
	return lint.SortFindings(c.found)
}

type check struct {
	files map[string][]byte // by slash-separated path
	rule  Rule
	found []lint.Finding
}

func (c *check) report(file string, line, mistake int, format string, args ...any) {
	msg := fmt.Sprintf("%s (MISTAKES #%d)", fmt.Sprintf(format, args...), mistake)
	c.found = append(c.found, lint.Finding{File: file, Line: line, Column: 1, Rule: c.rule.Name, Message: msg})
}

// text yields the files with one of the extensions (every file without any) that are text.
func (c *check) text(exts ...string) func(yield func(string, string) bool) {
	return func(yield func(string, string) bool) {
		for name, content := range c.files {
			match := len(exts) == 0
			for _, ext := range exts {
				match = match || strings.HasSuffix(name, ext)
			}
			if !match || bytes.IndexByte(content[:min(len(content), 8000)], 0) >= 0 {
				continue
			}
			if !yield(name, string(content)) {
				return
			}
		}
	}
}

// lines yields the lines of s, counted from 1.
func lines(s string) func(yield func(int, string) bool) {
	return func(yield func(int, string) bool) {
		n := 0
		for line := range strings.SplitSeq(s, "\n") {
			n++
			if !yield(n, line) {
				return
			}
		}
	}
}
