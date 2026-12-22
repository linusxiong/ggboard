package repo

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/linusxiong/ggboard/internal/lint"
)

// prose yields the lines of a Markdown document outside fenced code blocks.
func prose(doc string) func(yield func(int, string) bool) {
	return func(yield func(int, string) bool) {
		fence := ""
		for n, line := range lines(doc) {
			mark := strings.TrimLeft(line, " \t>")
			if fence != "" {
				if strings.HasPrefix(mark, fence) {
					fence = ""
				}
				continue
			}
			if strings.HasPrefix(mark, "```") || strings.HasPrefix(mark, "~~~") {
				fence = mark[:3]
				continue
			}
			if !yield(n, line) {
				return
			}
		}
	}
}

type heading struct {
	line, level int
	text        string
}

var headingLine = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*$`)

func headings(doc string) []heading {
	var out []heading
	for n, line := range prose(doc) {
		if m := headingLine.FindStringSubmatch(line); m != nil {
			out = append(out, heading{n, len(m[1]), m[2]})
		}
	}
	return out
}

const zhSuffix = ".zh-CN.md"

var (
	numbering = regexp.MustCompile(`^(?:\[?v?(\d+(?:\.\d+)*)\]?)`)
	mdLink    = regexp.MustCompile(`\]\(([^()\s]+)(?:\s+"[^"]*")?\)|\bhref="([^"]+)"`)
	codeSpan  = regexp.MustCompile("`[^`]*`")
)

// links returns the targets a line of Markdown links to, in Markdown or HTML.
func links(line string) []string {
	var out []string
	for _, m := range mdLink.FindAllStringSubmatch(codeSpan.ReplaceAllString(line, ""), -1) {
		out = append(out, m[1]+m[2])
	}
	return out
}

// docPairs compares X.md with X.zh-CN.md: the same headings levels in the same order, with the same numbers.
func docPairs(c *check) {
	for zh, content := range c.text(zhSuffix) {
		en := strings.TrimSuffix(zh, zhSuffix) + ".md"
		if c.files[en] == nil {
			c.report(zh, 1, 158, "has no English version %s", path.Base(en))
			continue
		}
		a, b := headings(string(c.files[en])), headings(content)
		for i := range max(len(a), len(b)) {
			switch {
			case i >= len(a):
				c.report(zh, b[i].line, 158, "%q has no counterpart in %s", b[i].text, path.Base(en))
			case i >= len(b):
				c.report(en, a[i].line, 158, "%q has no counterpart in %s", a[i].text, path.Base(zh))
			case a[i].level != b[i].level || numbering.FindString(a[i].text) != numbering.FindString(b[i].text):
				c.report(zh, b[i].line, 158, "the outline differs from %s:%d: %q there, %q here", path.Base(en), a[i].line, a[i].text, b[i].text)
			default:
				continue
			}
			break // everything after the first difference is shifted
		}
		for _, side := range []struct{ file, other, doc string }{{en, zh, string(c.files[en])}, {zh, en, content}} {
			first := map[string]int{} // the first line that links to a document
			for n, line := range prose(side.doc) {
				for _, target := range links(line) {
					target, _, _ = strings.Cut(target, "#")
					if target = path.Join(path.Dir(side.file), target); first[target] == 0 {
						first[target] = n
					}
				}
			}
			if n := first[side.other]; n == 0 || n > 25 {
				c.report(side.file, 1, 158, "does not link to its other language at the top")
			}
			for target, n := range first {
				other := strings.TrimSuffix(target, ".md") + zhSuffix
				if side.file == en {
					other = strings.TrimSuffix(target, zhSuffix) + ".md"
				}
				wrong := strings.HasSuffix(target, ".md") && strings.HasSuffix(target, zhSuffix) == (side.file == en)
				if wrong && target != side.other && c.files[other] != nil && first[other] == 0 { // naming both is on purpose
					c.report(side.file, n, 158, "links to %s; the version in this language is %s", path.Base(target), path.Base(other))
				}
			}
		}
	}
}

var sectionRef = regexp.MustCompile(`\b([A-Za-z][\w./-]*\.md)\)?\s*§\s?(\d+(?:\.\d+)*)`)

// docRefs follows relative links (with their #anchor) and "docs/X.md §3.2" references.
func docRefs(c *check) {
	dirs := map[string]bool{".": true}
	for name := range c.files {
		for d := path.Dir(name); d != "."; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	anchors := map[string][]string{}
	for name, doc := range c.text(".md") {
		seen := map[string]int{}
		for _, h := range headings(doc) {
			id := anchor(h.text)
			if n := seen[id]; n > 0 {
				anchors[name] = append(anchors[name], id+"-"+strconv.Itoa(n))
			} else {
				anchors[name] = append(anchors[name], id)
			}
			seen[id]++
		}
	}
	for name, doc := range c.text(".md") {
		for n, line := range prose(doc) {
			for _, link := range links(line) {
				if strings.Contains(link, ":") || strings.HasPrefix(link, "/") || strings.HasPrefix(link, "../../") {
					continue // another site, or a page of the repository on GitHub
				}
				target, frag, hasFrag := strings.Cut(link, "#")
				file := name
				if target != "" {
					decoded, err := url.PathUnescape(target)
					if err != nil {
						decoded = target
					}
					file = path.Join(path.Dir(name), decoded)
				}
				if c.files[file] == nil && !dirs[file] {
					c.report(name, n, 92, "links to %s, which does not exist", target)
					continue
				}
				if frag, err := url.PathUnescape(frag); hasFrag && err == nil && strings.HasSuffix(file, ".md") && !slices.Contains(anchors[file], frag) &&
					!strings.Contains(string(c.files[file]), `id="`+frag+`"`) {
					c.report(name, n, 92, "%s has no heading #%s", file, frag)
				}
			}
		}
	}
	sections := map[string]map[string]bool{}
	for name, content := range c.text() {
		if isRecord(name) || strings.HasPrefix(name, "internal/lint/") {
			continue
		}
		for n, line := range lines(content) {
			for _, m := range sectionRef.FindAllStringSubmatch(line, -1) {
				file := c.document(name, m[1])
				if file == "" {
					continue
				}
				if sections[file] == nil {
					sections[file] = numbered(string(c.files[file]))
				}
				if !sections[file][m[2]] {
					c.report(name, n, 92, "%s has no section %s", file, m[2])
				}
			}
		}
	}
}

var listItem = regexp.MustCompile(`^ {0,3}(\d+)\.\s`)

// numbered returns what § can refer to: the numbers of the headings, and item M of a list under heading N as N.M.
func numbered(doc string) map[string]bool {
	out := map[string]bool{}
	section := ""
	for _, line := range prose(doc) {
		if m := headingLine.FindStringSubmatch(line); m != nil {
			section = numbering.FindString(m[2])
			out[section] = true
		} else if m := listItem.FindStringSubmatch(line); m != nil {
			out[section+"."+m[1]] = true
		}
	}
	return out
}

// isRecord reports whether a document tells what was true on its day, so that its references may be outdated.
func isRecord(name string) bool {
	return name == "MISTAKES.md" || strings.HasPrefix(path.Base(name), "CHANGELOG") || regexp.MustCompile(`_\d{4}-\d{2}-\d{2}\.md$`).MatchString(name)
}

// document finds the file a reference means: relative to the repository, to the file that has it, or in docs/.
func (c *check) document(from, ref string) string {
	for _, p := range []string{ref, path.Join(path.Dir(from), ref), "docs/" + ref} {
		if c.files[p] != nil {
			return p
		}
	}
	return ""
}

var anchorMarkup = regexp.MustCompile("`|\\*\\*|\\[([^\\]]*)\\]\\([^)]*\\)|<[^>]*>")

// anchor is the id GitHub gives a heading.
func anchor(text string) string {
	text = anchorMarkup.ReplaceAllString(text, "$1")
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Mn, r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

var delimiterRow = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)

func tables(c *check) {
	for name, doc := range c.text(".md") {
		previous, columns := "", 0
		for n, line := range prose(doc) {
			switch {
			case !strings.Contains(line, "|"):
				columns = 0
			case columns == 0 && strings.Contains(line, "-") && delimiterRow.MatchString(line) && strings.Contains(previous, "|"):
				columns = cells(previous)
				if got := cells(line); got != columns {
					c.report(name, n, 32, "the table has %d header cells and %d delimiters, so it is not shown as a table", columns, got)
				}
			case columns > 0 && cells(line) != columns:
				c.report(name, n, 32, "the row has %d cells and its header %d; write a | inside a cell as \\|", cells(line), columns)
			}
			previous = line
		}
	}
}

// cells counts the cells of a table row. A | inside backticks still separates cells unless it is escaped.
func cells(row string) int {
	row = strings.TrimSpace(row)
	row = strings.TrimPrefix(row, "|")
	if strings.HasSuffix(row, "|") && !strings.HasSuffix(row, `\|`) {
		row = strings.TrimSuffix(row, "|")
	}
	return strings.Count(row, "|") - strings.Count(row, `\|`) + 1
}

const mistakesFile = "MISTAKES.md"

var (
	entryTitle  = regexp.MustCompile(`^(\d+)\.\s`)
	numberList  = regexp.MustCompile(`^\d+(, \d+)*$`)
	mergedRule  = regexp.MustCompile(`([\d、]+) → ([\d、]+)`)
	digits      = regexp.MustCompile(`\d+`)
	mistakesRef = regexp.MustCompile(`MISTAKES(?:\.md)?\s+(#\d+(?:(?:,| and|、| 和|/)\s*#\d+)*)`)
	webRule     = regexp.MustCompile(`'([\w-]+)': (?:rule|cssRule)\(\s*\[([\d, ]+)\]`)
)

// ruleTable is the heading in MISTAKES.md above the table of enforced entries.
const ruleTable = "已由 lint 固定的条目"

func mistakes(c *check) {
	doc := string(c.files[mistakesFile])
	entries := map[int]int{}
	for _, h := range headings(doc) {
		if m := entryTitle.FindStringSubmatch(h.text); m != nil && h.level == 3 {
			n, _ := strconv.Atoi(m[1])
			if first, dup := entries[n]; dup {
				c.report(mistakesFile, h.line, 92, "entry %d exists already, on line %d", n, first)
			}
			entries[n] = h.line
		}
	}
	indexed, merged, listed := map[int]bool{}, map[int]bool{}, map[string]string{}
	inRules := false
	for n, line := range prose(doc) {
		if m := headingLine.FindStringSubmatch(line); m != nil {
			if entryTitle.MatchString(m[2]) {
				break // the entries: the tables are above them
			}
			inRules = strings.HasPrefix(m[2], ruleTable)
		}
		cols := strings.Split(strings.Trim(strings.ReplaceAll(line, `\|`, " "), "| "), "|")
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
		}
		switch {
		case inRules && len(cols) == 4 && strings.HasPrefix(cols[1], "`"):
			key := cols[0] + "/" + strings.Trim(cols[1], "`")
			listed[key] = cols[2]
			for _, d := range digits.FindAllString(cols[2], -1) {
				if num, _ := strconv.Atoi(d); entries[num] == 0 {
					c.report(mistakesFile, n, 92, "%s names entry %s, which does not exist", key, d)
				}
			}
		case !inRules && len(cols) == 2 && numberList.MatchString(cols[1]):
			for _, d := range digits.FindAllString(cols[1], -1) {
				num, _ := strconv.Atoi(d)
				indexed[num] = true
				if entries[num] == 0 {
					c.report(mistakesFile, n, 92, "the index lists entry %d, which does not exist", num)
				}
			}
		}
		for _, m := range mergedRule.FindAllStringSubmatch(line, -1) {
			for _, d := range digits.FindAllString(m[1], -1) {
				num, _ := strconv.Atoi(d)
				merged[num] = true
			}
			for _, d := range digits.FindAllString(m[2], -1) {
				if num, _ := strconv.Atoi(d); entries[num] == 0 {
					c.report(mistakesFile, n, 92, "merged into entry %d, which does not exist", num)
				}
			}
		}
	}
	for num, line := range entries {
		if !indexed[num] {
			c.report(mistakesFile, line, 92, "entry %d is missing from the index at the top", num)
		}
	}
	for name, content := range c.text() {
		for n, line := range lines(content) {
			for _, m := range mistakesRef.FindAllStringSubmatch(line, -1) {
				for _, d := range digits.FindAllString(m[1], -1) {
					if num, _ := strconv.Atoi(d); entries[num] == 0 && !merged[num] {
						c.report(name, n, 92, "MISTAKES.md has no entry %d", num)
					}
				}
			}
		}
	}

	want := map[string][]int{}
	for _, r := range lint.Rules() {
		want["Go/"+r.Name] = r.Mistakes
	}
	for _, r := range Rules() {
		want["仓库/"+r.Name] = r.Mistakes
	}
	for name, content := range c.text(".mjs") {
		if !strings.HasPrefix(name, "web/lint/") {
			continue
		}
		for _, m := range webRule.FindAllStringSubmatch(content, -1) {
			var nums []int
			for _, d := range digits.FindAllString(m[2], -1) {
				num, _ := strconv.Atoi(d)
				nums = append(nums, num)
			}
			want["前端/"+m[1]] = nums
		}
	}
	for key, nums := range want {
		parts := make([]string, len(nums))
		for i, num := range nums {
			parts[i] = strconv.Itoa(num)
		}
		if list := strings.Join(parts, ", "); listed[key] != list {
			c.report(mistakesFile, 1, 92, "the table %q needs a row for %s with the entries %s (it has %q)", ruleTable, key, list, listed[key])
		}
		delete(listed, key)
	}
	for key := range listed {
		c.report(mistakesFile, 1, 92, "the table %q lists %s, which is no rule", ruleTable, key)
	}
}
