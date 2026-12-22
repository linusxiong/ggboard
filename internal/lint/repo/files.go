package repo

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func binaries(c *check) {
	magic := map[string][]byte{"ELF": {0x7f, 'E', 'L', 'F'}, "Mach-O": {0xcf, 0xfa, 0xed, 0xfe}, "Windows": {'M', 'Z', 0x90, 0x00}}
	for name, content := range c.files {
		for kind, prefix := range magic {
			if bytes.HasPrefix(content, prefix) {
				c.report(name, 1, 205, "a compiled %s program; build with -o outside the repository", kind)
			}
		}
	}
}

// invisible looks for characters no editor shows: they break a parser far from where the mistake is, or change what
// the code says. A source file writes them as escapes.
func invisible(c *check) {
	names := map[rune]string{
		0x00AD: "soft hyphen", 0x200B: "zero width space", 0x2028: "line separator", 0x2029: "paragraph separator",
		0x202A: "bidi control", 0x202B: "bidi control", 0x202D: "bidi control", 0x202E: "bidi control",
		0x2060: "word joiner", 0x2066: "bidi control", 0x2067: "bidi control", 0x2068: "bidi control", 0xFEFF: "byte order mark",
		0xFFFE: "noncharacter", 0xFFFF: "noncharacter",
	}
	for name, content := range c.text() {
		for n, line := range lines(content) {
			for _, r := range line {
				if what, ok := names[r]; ok {
					c.report(name, n, 132, "contains a %s (U+%04X); write it as an escape", what, r)
				}
			}
		}
	}
}

func dockerfile(c *check) {
	const name = "deploy/Dockerfile"
	copied := ""
	for n, line := range lines(string(c.files[name])) {
		if strings.HasPrefix(line, "COPY web/") {
			copied += line + " "
		}
		if !strings.HasPrefix(line, "RUN pnpm install") {
			continue
		}
		for _, f := range []string{".npmrc", ".pnpmfile.cjs", ".pnpmfile.mjs", "package.json", "pnpm-lock.yaml", "pnpm-workspace.yaml"} {
			if c.files["web/"+f] != nil && !strings.Contains(copied, "web/"+f+" ") {
				c.report(name, n, 58, "web/%s is not copied before pnpm install, which then resolves without it", f)
			}
		}
	}
}

func dependabot(c *check) {
	const name = ".github/dependabot.yml"
	var cfg struct {
		Updates []struct {
			Groups yaml.Node `yaml:"groups"`
		} `yaml:"updates"`
	}
	if err := yaml.Unmarshal(c.files[name], &cfg); err != nil {
		c.report(name, 1, 312, "cannot be read: %v", err)
		return
	}
	for _, u := range cfg.Updates {
		for i := 0; i+1 < len(u.Groups.Content); i += 2 {
			key, group := u.Groups.Content[i], u.Groups.Content[i+1]
			var g struct {
				Patterns []string `yaml:"patterns"`
			}
			if err := group.Decode(&g); err != nil || len(g.Patterns) == 0 {
				c.report(name, key.Line, 312, "group %q has no patterns, so it ranks above every wildcard and takes packages from the other groups; write patterns: ['*']", key.Value)
			}
		}
	}
}

// callerRef is the ref or commit of the run that started a workflow.
var callerRef = regexp.MustCompile(`github\.(ref|ref_name|sha)\b|\bGITHUB_(REF|REF_NAME|SHA)\b`)

func workflowRef(c *check) {
	for name, content := range c.text(".yml", ".yaml") {
		if !strings.HasPrefix(name, ".github/workflows/") || !regexp.MustCompile(`(?m)^  workflow_call:`).MatchString(content) {
			continue
		}
		for n, line := range lines(content) {
			code, _, _ := strings.Cut(line, "#")
			if m := callerRef.FindString(code); m != "" && !strings.Contains(code, "inputs.") {
				c.report(name, n, 225, "%s belongs to the workflow that calls this one; take the ref from an input", m)
			}
		}
	}
}

var shellPatterns = []struct {
	mistake  int
	pipefail bool // only with set -o pipefail
	re       *regexp.Regexp
	msg      string
}{
	{322, true, regexp.MustCompile(`\|\s*(grep\s+(-\w*q|-\w*m\b|--quiet|--max-count)|head\b|sed\s+(-n\s+)?'?\d*q)`),
		"the last command stops reading early, the one before it dies of SIGPIPE and pipefail fails the pipeline; read the output into a variable or file first"},
	{22, false, regexp.MustCompile(`\b(pkill|pgrep)\s+(-\w+\s+)*-\w*f`),
		"-f matches whole command lines, this script's too; keep the PID ($!) and use that"},
	{65, false, regexp.MustCompile("\\bkill\\b[^|;&]*(\\$\\(|`)\\s*lsof"),
		"stops whatever holds the port; keep the PID of what this script started"},
	{175, false, regexp.MustCompile(`\brm\s+-\w*r\w*\s+[^;&|]*\$(\w+|\{\w+\})"?/`),
		`an empty variable makes this delete from /; write "${VAR:?}/…"`},
	{311, false, regexp.MustCompile(`\bssh\b.*\bbash\s+-s\b.*<<`),
		"a command that reads stdin (docker exec -i) swallows the rest of the script; copy the script over and run the file"},
}

func shell(c *check) {
	pipefail := regexp.MustCompile(`(?m)^\s*set\s+-\w*o?\s*pipefail`)
	for name, content := range c.text(".sh") {
		strict := pipefail.MatchString(content)
		for n, line := range lines(content) {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			for _, p := range shellPatterns {
				if (strict || !p.pipefail) && p.re.MatchString(line) {
					c.report(name, n, p.mistake, "%s", p.msg)
				}
			}
		}
	}
}

// toolVersions compares the places that name a tool's version. They are updated by hand, or by different bots.
func toolVersions(c *check) {
	const workflows = ".github/workflows/"
	for _, tool := range []struct {
		name    string
		mistake int
		places  []*regexp.Regexp // the version is the first group
		in      func(file string) bool
	}{
		{"Go", 338, []*regexp.Regexp{
			regexp.MustCompile(`^go (\d+\.\d+)`), regexp.MustCompile(`golang:(\d+\.\d+)`), regexp.MustCompile(`go-version: "?(\d+\.\d+)`),
		}, func(f string) bool {
			return f == "go.mod" || f == "deploy/Dockerfile" || strings.HasPrefix(f, workflows)
		}},
		{"Node", 346, []*regexp.Regexp{regexp.MustCompile(`FROM .*\bnode:(\d+)`), regexp.MustCompile(`node-version: "?(\d+)`)},
			func(f string) bool { return f == "deploy/Dockerfile" || strings.HasPrefix(f, workflows) }},
		{"pnpm", 346, []*regexp.Regexp{regexp.MustCompile(`pnpm@(\d+)`), regexp.MustCompile(`^\s+version: (\d+)$`), regexp.MustCompile(`"packageManager": "pnpm@(\d+)`)},
			func(f string) bool {
				return f == "deploy/Dockerfile" || f == "web/package.json" || strings.HasPrefix(f, workflows)
			}},
		{"govulncheck", 338, []*regexp.Regexp{regexp.MustCompile(`govulncheck@(v[\d.]+\d)`)},
			func(f string) bool { return strings.HasPrefix(f, workflows) || strings.HasPrefix(f, "CONTRIBUTING") }},
		{"golangci-lint", 338, []*regexp.Regexp{regexp.MustCompile(`golangci-lint@(v[\d.]+\d)`), regexp.MustCompile(`^\s+version: (v\d+\.\d+\.\d+)$`)},
			func(f string) bool { return f == ".github/workflows/ci.yml" || strings.HasPrefix(f, "CONTRIBUTING") }},
	} {
		type place struct {
			file string
			line int
		}
		found := map[string][]place{}
		for name, content := range c.text() {
			if !tool.in(name) {
				continue
			}
			for n, line := range lines(content) {
				for _, re := range tool.places {
					if m := re.FindStringSubmatch(line); m != nil {
						found[m[1]] = append(found[m[1]], place{name, n})
					}
				}
			}
		}
		if len(found) < 2 {
			continue
		}
		// The most common version is right as far as anyone can tell; the others are reported against it.
		common := ""
		for v, at := range found {
			if len(at) > len(found[common]) || len(at) == len(found[common]) && v > common {
				common = v
			}
		}
		for v, at := range found {
			for _, p := range at {
				if v != common {
					c.report(p.file, p.line, tool.mistake, "%s %s here, %s in %s", tool.name, v, common, found[common][0].file+":"+strconv.Itoa(found[common][0].line))
				}
			}
		}
	}
}
