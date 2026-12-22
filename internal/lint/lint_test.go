package lint

import (
	"bufio"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const root = "../.."

// Every rule has a package under testdata named like it. A line ending in "// want <rule>…" must have exactly these
// findings, any other line none; all rules run on all of them, so a rule that fires in another's example shows too.
func TestRules(t *testing.T) {
	var patterns []string
	want := map[string][]string{}
	for _, r := range Rules() {
		if len(r.Mistakes) == 0 {
			t.Errorf("%s names no entry of MISTAKES.md", r.Name)
		}
		files, _ := filepath.Glob(filepath.Join("testdata", r.Name, "*.go"))
		found := false
		for _, name := range files {
			for line, rules := range wanted(t, name) {
				want[fmt.Sprintf("internal/lint/%s:%d", filepath.ToSlash(name), line)] = rules
				found = found || slices.Contains(rules, r.Name)
			}
		}
		if !found {
			t.Errorf("testdata/%s has no example that the rule reports", r.Name)
			continue
		}
		patterns = append(patterns, "./internal/lint/testdata/"+r.Name)
	}
	got := map[string][]string{}
	for _, f := range run(t, patterns...) {
		at := fmt.Sprintf("%s:%d", f.File, f.Line)
		got[at] = append(got[at], f.Rule)
		if !strings.Contains(f.Message, "(MISTAKES #") {
			t.Errorf("%s does not name its MISTAKES.md entry", f)
		}
	}
	for at := range maps.Keys(want) {
		if !slices.Equal(got[at], want[at]) {
			t.Errorf("%s: reported %v, want %v", at, got[at], want[at])
		}
		delete(got, at)
	}
	for at, rules := range got {
		t.Errorf("%s: unexpected %v", at, rules)
	}
}

func TestIgnore(t *testing.T) {
	var got []string
	for _, f := range run(t, "./internal/lint/testdata/ignore") {
		got = append(got, fmt.Sprintf("%d %s: %s", f.Line, f.Rule, f.Message))
	}
	want := []string{
		"9 ignore: say why the finding is right as it stands",
		"10 nilresult: when url.Parse fails",
		`11 ignore: no rule is named "nilresults"`,
		"12 ignore: silences nothing",
	}
	if len(got) != len(want) {
		t.Fatalf("findings = %q", got)
	}
	for i, w := range want {
		if !strings.HasPrefix(got[i], w) {
			t.Errorf("finding %d = %q, want %q…", i, got[i], w)
		}
	}
}

// Code that does not compile has to be an error: skipping it would look like a clean result.
func TestBrokenPackage(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":  "module example.com/broken\n\ngo 1.27\n",
		"main.go": "package broken\n\nfunc f() int { return undefined }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Run(dir, "./..."); err == nil || !strings.Contains(err.Error(), "does not compile") {
		t.Fatalf("err = %v", err)
	}
}

func run(t *testing.T, patterns ...string) []Finding {
	t.Helper()
	dir, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	fs, err := Run(dir, patterns...)
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func wanted(t *testing.T, name string) map[int][]string {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[int][]string{}
	sc := bufio.NewScanner(f)
	for line := 1; sc.Scan(); line++ {
		if _, rules, ok := strings.Cut(sc.Text(), "// want "); ok {
			out[line] = strings.Fields(rules)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
