// Command gglint runs the project's own checks: the Go rules of internal/lint on the packages that match its arguments
// (./... without any) and the repository checks of internal/lint/repo. Exit code 1 means findings, 2 that it could not
// run. `make lint` and CI run it; the frontend has its own rules in web/lint.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/linusxiong/ggboard/internal/lint"
	"github.com/linusxiong/ggboard/internal/lint/repo"
)

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "gglint:", err)
		code = 2
	}
	os.Exit(code)
}

func run(patterns []string) (int, error) {
	root, err := moduleRoot()
	if err != nil {
		return 0, err
	}
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	findings, err := lint.Run(root, patterns...)
	if err != nil {
		return 0, err
	}
	files, err := repo.Check(root)
	if err != nil {
		return 0, err
	}
	findings = lint.SortFindings(append(findings, files...))
	for _, f := range findings {
		fmt.Println(f)
	}
	if len(findings) > 0 {
		return 1, fmt.Errorf("%d findings", len(findings))
	}
	return 0, nil
}

// moduleRoot is the closest parent of the working directory that has a go.mod.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod above the working directory")
		}
		dir = parent
	}
}
