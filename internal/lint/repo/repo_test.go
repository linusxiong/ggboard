package repo

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/linusxiong/ggboard/internal/lint"
)

// only runs one check over files given as path → content and returns its findings as "path:line".
func only(t *testing.T, name string, files map[string]string) []string {
	t.Helper()
	i := slices.IndexFunc(Rules(), func(r Rule) bool { return r.Name == name })
	if i < 0 {
		t.Fatalf("no check is named %s", name)
	}
	c := &check{files: map[string][]byte{}, rule: Rules()[i]}
	for f, content := range files {
		c.files[f] = []byte(content)
	}
	c.rule.run(c)
	out := []string{}
	for _, f := range lint.SortFindings(c.found) {
		out = append(out, fmt.Sprintf("%s:%d", f.File, f.Line))
	}
	return out
}

func TestChecks(t *testing.T) {
	const fence = "```"
	tested := map[string]bool{"mistakes": true} // TestMistakes
	for _, tc := range []struct {
		rule, name string
		files      map[string]string
		want       []string
	}{
		{"binaries", "ELF", map[string]string{"bench": "\x7fELF\x02\x01", "run.sh": "#!/bin/sh\n"}, []string{"bench:1"}},

		{"dependabot", "a catch-all group without patterns", map[string]string{".github/dependabot.yml": `
updates:
  - package-ecosystem: npm
    groups:
      react:
        patterns: [react]
      web-dev:
        dependency-type: development
`}, []string{".github/dependabot.yml:7"}},

		{"docpairs", "same outline", map[string]string{
			"G.md":       "# Guide\n\n[简体中文](G.zh-CN.md)\n\n## 1. Install\n\n### 1.1 Docker\n",
			"G.zh-CN.md": "# 指南\n\n<a href=\"G.md\">English</a>\n\n## 1. 安装\n\n### 1.1 Docker\n",
		}, []string{}},
		{"docpairs", "a section in one language only", map[string]string{
			"G.md":       "# Guide\n\n[简体中文](G.zh-CN.md)\n\n## 1. Install\n\n## 2. Upgrade\n",
			"G.zh-CN.md": "# 指南\n\n[English](G.md)\n\n## 1. 安装\n",
		}, []string{"G.md:7"}},
		{"docpairs", "another order", map[string]string{
			"G.md":       "# Guide\n\n[简体中文](G.zh-CN.md)\n\n## 1. Install\n\n## 2. Upgrade\n",
			"G.zh-CN.md": "# 指南\n\n[English](G.md)\n\n## 2. 升级\n\n## 1. 安装\n",
		}, []string{"G.zh-CN.md:5"}},
		{"docpairs", "links to the other language", map[string]string{
			"G.md": "# G\n\n[简体中文](G.zh-CN.md)\n\n[deploy](D.zh-CN.md)\n", "G.zh-CN.md": "# G\n\n[English](G.md)\n\n[部署](D.md)\n",
			"D.md": "# D\n\n[简体中文](D.zh-CN.md)\n", "D.zh-CN.md": "# D\n",
		}, []string{"D.zh-CN.md:1", "G.md:5", "G.zh-CN.md:5"}},

		{"docrefs", "links and sections", map[string]string{
			"docs/A.md": "# A\n\n## 2. Two parts\n\n1. one\n2. two\n\n[ok](B.md#5-end) [ok](#2-two-parts) [dir](../web) `[T](kind)`\n[gone](C.md)\n[gone](B.md#6-more)\n",
			"docs/B.md": "# B\n\n## 5. End\n",
			"web/a.ts":  "// docs/A.md §2, docs/A.md §2.2\n// docs/A.md §2.3\n// docs/A.md §3\n",
			// What a dated report says was true on its day.
			"docs/REVIEW_2026-10-22.md": "docs/A.md §9\n",
		}, []string{"docs/A.md:9", "docs/A.md:10", "web/a.ts:2", "web/a.ts:3"}},

		{"dockerfile", "a pnpm file is missing", map[string]string{
			"deploy/Dockerfile": "COPY web/package.json web/pnpm-lock.yaml ./\nRUN pnpm install --frozen-lockfile\n",
			"web/package.json":  "{}", "web/pnpm-lock.yaml": "x", "web/pnpm-workspace.yaml": "x",
		}, []string{"deploy/Dockerfile:2"}},

		{"invisible", "raw characters and escapes", map[string]string{
			"a.go": "x := \"a\u2028b\"\ny := \"a\\u2028b\"\n", "b.ts": "\ufeffconst a = 1\n", "logo.png": "\x00\u2028",
		}, []string{"a.go:1", "b.ts:1"}},

		{"shell", "each pattern", map[string]string{"a.sh": strings.Join([]string{
			"set -euo pipefail",
			`tar tzf "$f" | grep -q config`,
			`x="$(curl "$u" | head -n1)"`,
			"pkill -f 'ggboard serve'",
			"kill $(lsof -t -i :8080)",
			`rm -rf "$WORK"/*`,
			"ssh host 'bash -s' <<EOF",
			"# pkill -f in a comment",
			`grep -q config "$f"`,
			`rm -rf "${WORK:?}"/* "$WORK"`,
			`kill "$PID"`,
		}, "\n"), "b.sh": "ls | head -n1\n"}, []string{"a.sh:2", "a.sh:3", "a.sh:4", "a.sh:5", "a.sh:6", "a.sh:7"}},

		{"tables", "cells", map[string]string{"a.md": strings.Join([]string{
			"| a | b |", "| --- | --- |", "| 1 | 2 |", "| `x|y` | 2 |", `| x\|y | 2 |`, "",
			"| a | b |", "| --- |", "",
			fence, "| a |", "| --- | --- |", fence,
		}, "\n")}, []string{"a.md:4", "a.md:8"}},

		{"toolversions", "one place is behind", map[string]string{
			"go.mod":                    "module x\n\ngo 1.27.5\n",
			"deploy/Dockerfile":         "FROM golang:1.26-alpine AS build\nRUN npm install -g pnpm@12.30.1\n",
			".github/workflows/ci.yml":  "          go-version: \"1.27.x\"\n        run: go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...\n          version: v2.16.0\n",
			".github/workflows/web.yml": "          version: 12\n",
			"CONTRIBUTING.md":           "go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...\ngo install …/golangci-lint@v2.15.0\ngo install …/golangci-lint@v2.16.0\n",
		}, []string{"CONTRIBUTING.md:2", "deploy/Dockerfile:1"}},

		{"workflowref", "caller and input", map[string]string{
			".github/workflows/docker.yml": "on:\n  workflow_call:\nenv:\n  A: ${{ github.ref }}\n  B: ${{ inputs.ref || github.ref }}\n  # github.ref\n",
			".github/workflows/ci.yml":     "on: push\nenv:\n  A: ${{ github.ref }}\n",
		}, []string{".github/workflows/docker.yml:4"}},
	} {
		tested[tc.rule] = true
		if got := only(t, tc.rule, tc.files); !slices.Equal(got, tc.want) {
			t.Errorf("%s, %s: %v, want %v", tc.rule, tc.name, got, tc.want)
		}
	}
	for _, r := range Rules() {
		if !tested[r.Name] {
			t.Errorf("no test for %s", r.Name)
		}
		if len(r.Mistakes) == 0 {
			t.Errorf("%s names no entry of MISTAKES.md", r.Name)
		}
	}
}

func TestMistakes(t *testing.T) {
	table := "## " + ruleTable + "\n\n| 位置 | 规则 | 条目 | 检查内容 |\n| --- | --- | --- | --- |\n"
	entries := map[int]bool{}
	row := func(where, name string, nums []int) {
		list := strings.Trim(strings.ReplaceAll(fmt.Sprint(nums), " ", ", "), "[]")
		table += fmt.Sprintf("| %s | `%s` | %s | … |\n", where, name, list)
		for _, n := range nums {
			entries[n] = true
		}
	}
	for _, r := range lint.Rules() {
		row("Go", r.Name, r.Mistakes)
	}
	for _, r := range Rules() {
		row("仓库", r.Name, r.Mistakes)
	}
	nums := slices.Sorted(maps.Keys(entries))
	index := "| 主题 | 条目 |\n| --- | --- |\n| 全部 | " + strings.Trim(strings.ReplaceAll(fmt.Sprint(nums), " ", ", "), "[]") + " |\n\n9001 → 19。\n\n"
	body := "\n## 2026-10-21\n"
	for _, n := range nums {
		body += fmt.Sprintf("\n### %d. x\n", n)
	}
	good := index + table + body
	const ref = "// see MISTAKES " // apart from the numbers, or this file would refer to entries that do not exist

	for _, tc := range []struct {
		name, doc, source string
		want              int
	}{
		{"all agree", good, ref + "#19 and #9001\n", 0},
		{"a reference to nothing", good, ref + "#19 and #9999\n", 1},
		{"an entry missing from the index", good + "\n### 9100. y\n", "", 1},
		{"a number used twice", good + "\n### 19. y\n", "", 1},
		{"an index number without entry", strings.Replace(good, "| 全部 | ", "| 全部 | 9200, ", 1), "", 1},
		{"a rule missing from the table", strings.Replace(good, "`sqltime`", "`sqltimes`", 1), "", 2}, // and a row for no rule
		{"a row with other entries", strings.Replace(good, "`sqltime` | 19", "`sqltime` | 20", 1), "", 1},
	} {
		if got := only(t, "mistakes", map[string]string{mistakesFile: tc.doc, "a.go": tc.source}); len(got) != tc.want {
			t.Errorf("%s: %v, want %d findings", tc.name, got, tc.want)
		}
	}
	web := map[string]string{mistakesFile: good, "web/lint/code.mjs": "  'no-x': rule([19], () => ({})),\n  'no-y': rule(\n    [20, 31],\n"}
	if got := only(t, "mistakes", web); len(got) != 2 {
		t.Errorf("two web rules missing from the table: %v", got)
	}
}
