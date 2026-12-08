package xboardimport

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/linusxiong/ggboard/internal/console"
)

func printReport() *Report {
	r := &Report{Source: "mysql 127.0.0.1/xboard", Target: "sqlite", Flavor: FlavorLegacy, Migrations: 33,
		DryRun: true, SourceTZ: "Asia/Shanghai",
		Warnings:        []Warning{{"plans#2", "name \x1b]0;pwned\x07 truncated"}},
		SkippedTables:   []SkippedTable{{"v2_order", 120, "historical orders are never imported"}},
		DisabledCoupons: []string{"SPRING (#4)"}}
	for _, n := range []string{"plans", "users", "tickets", "ticket_messages"} {
		t := r.Table(n)
		t.Source, t.Imported = 5, 4
		t.Skipped = t.Source - t.Imported
	}
	return r
}

// A pipe or a file gets exactly WriteSummary; a terminal gets the styled report with the same content, and data
// from the source database never reaches it as escape sequences.
func TestReportPrint(t *testing.T) {
	r := printReport()
	var plain, want bytes.Buffer
	r.Print(console.New(&plain, console.Style{}))
	r.WriteSummary(&want)
	if plain.String() != want.String() {
		t.Fatalf("plain Print differs from WriteSummary:\n%s\n---\n%s", plain.String(), want.String())
	}

	for _, style := range []console.Style{{Pretty: true}, {Pretty: true, Color: true}} {
		var out bytes.Buffer
		r.Print(console.New(&out, style))
		got := out.String()
		for _, s := range []string{"Xboard import", "DRY RUN", "users", "tickets / messages", "5/5", "v2_order 120 rows",
			"Warnings (1)", "[plans#2]", "Dry run: nothing was written.", "Post-import checklist", "SPRING (#4)"} {
			if !strings.Contains(got, s) {
				t.Errorf("%+v: report lacks %q:\n%s", style, s, got)
			}
		}
		for i, item := range r.checklist() {
			if !strings.Contains(got, item) {
				t.Errorf("%+v: checklist item %d missing", style, i+1)
			}
		}
		if strings.Contains(got, "\x1b]") || strings.Contains(got, "\a") {
			t.Errorf("%+v: escape sequence from the source reached the terminal: %q", style, got)
		}
		if style.Color != strings.Contains(got, "\x1b[") {
			t.Errorf("%+v: colour escapes present = %v", style, !style.Color)
		}
	}
}

// The checklist and the warnings name admin pages by the labels the English admin UI shows (web/src/i18n/en): the
// panel (nav.json adminPanel), a page (nav.json admin.*) and, under Settings, a group (admin-settings.json
// groups.*.title). The checklist used to send admins to an "Admin → Settings → Mail" group that does not exist.
func TestAdminPathsUseUILabels(t *testing.T) {
	read := func(file string, v any) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "i18n", "en", file))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, v); err != nil {
			t.Fatal(err)
		}
	}
	var nav struct {
		AdminPanel string            `json:"adminPanel"`
		Admin      map[string]string `json:"admin"`
	}
	var settings struct {
		Groups map[string]struct{ Title string } `json:"groups"`
	}
	read("nav.json", &nav)
	read("admin-settings.json", &settings)
	pages, groups := map[string]bool{}, map[string]bool{}
	for _, label := range nav.Admin {
		pages[label] = true
	}
	for _, g := range settings.Groups {
		groups[g.Title] = true
	}

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	path := regexp.MustCompile(`Admin(?: → [^→),.:;"\s]+(?: [^→),.:;"\s]+)*)+`) // segments are words: "Node connection"
	found := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range path.FindAllString(string(src), -1) {
			found++
			seg := strings.Split(m, " → ")
			for i := range seg {
				seg[i] = strings.TrimSpace(seg[i])
			}
			ok := seg[0] == nav.AdminPanel && pages[seg[1]]
			if len(seg) > 2 {
				ok = ok && seg[1] == nav.Admin["settings"] && len(seg) == 3 && groups[seg[2]]
			}
			if !ok {
				t.Errorf("%s: %q is not a page of the admin UI", f, m)
			}
		}
	}
	if found < 5 {
		t.Fatalf("found only %d admin paths; the scan is broken", found)
	}
	if want := "Admin → " + nav.Admin["settings"] + " → " + settings.Groups["email"].Title; !strings.Contains(strings.Join(printReport().checklist(), "\n"), want) {
		t.Errorf("the checklist does not name %q", want)
	}
}
