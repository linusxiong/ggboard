package update_test

import (
	"testing"

	"github.com/linusxiong/ggboard/internal/service/update"
)

func TestBaseVersion(t *testing.T) {
	for in, want := range map[string]string{
		"v1.2.3":                         "1.2.3",
		"v1.2.3-rc.1":                    "1.2.3-rc.1",
		"v1.2.3-4-gabc1234":              "1.2.3",
		"v1.2.3-4-gabc1234-dirty":        "1.2.3",
		"v1.2.3-dirty":                   "1.2.3",
		"v1.2.3-rc.1-12-g0123456789ab":   "1.2.3-rc.1",
		"v1.2.3-rc.1-12-g0123456-dirty":  "1.2.3-rc.1",
		"v10.20.30":                      "10.20.30",
		" v1.2.3 ":                       "1.2.3",
		"v1.2.3+build.5":                 "1.2.3+build.5",
		"v1.0.0-alpha-beta.1-3-gdeadbee": "1.0.0-alpha-beta.1",
		"dev":                            "",
		"test":                           "",
		"abc1234":                        "", // `git describe --always` without a tag
		"abc1234-dirty":                  "",
		"1.2.3":                          "", // not as `ggboard version` prints it
		"v1.2":                           "",
		"v01.2.3":                        "",
		"v1.2.3-":                        "",
		"":                               "",
	} {
		v, ok := update.BaseVersion(in)
		got := ""
		if ok {
			got = v.String()
		}
		if got != want {
			t.Errorf("BaseVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompare(t *testing.T) {
	// Each version has lower precedence than the next (semver.org §11, plus multi-digit numbers).
	ordered := []string{
		"0.9.9", "1.0.0-0", "1.0.0-1", "1.0.0-2", "1.0.0-10", "1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta",
		"1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.2.3-rc.1", "1.2.3",
		"1.2.4", "1.10.0", "2.0.0", "10.0.0", "100000000000000000000.0.0",
	}
	parse := func(s string) update.Version {
		v, ok := update.ParseSemver(s)
		if !ok {
			t.Fatalf("ParseSemver(%q) failed", s)
		}
		return v
	}
	for i := range ordered {
		for j := range ordered {
			want := 0
			switch {
			case i < j:
				want = -1
			case i > j:
				want = 1
			}
			if got := update.Compare(parse(ordered[i]), parse(ordered[j])); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
	if update.Compare(parse("1.2.3+a"), parse("1.2.3+b")) != 0 {
		t.Error("build metadata must not count")
	}
	for _, bad := range []string{"v1.2.3", "1.2", "1.2.3.4", "1.02.3", "1.2.3-01", "1.2.3-a..b", "latest", ""} {
		if _, ok := update.ParseSemver(bad); ok {
			t.Errorf("ParseSemver(%q) accepted", bad)
		}
	}
}

func TestHasSecuritySection(t *testing.T) {
	for notes, want := range map[string]bool{
		"### Added\n- x\n\n### Security\n- CVE fixed": true,
		"### Fixed\r\n- y\r\n### Security\r\n- z":     true,
		"## 简体中文\n\n### 修复\n- a\n\n### 安全\n- b":       true,
		"### security":     true,
		"  ### Security  ": true,
		"### Fixed\n- Security of the login form is improved.": false,
		"## Security":        false,
		"#### Security":      false,
		"### Security fixes": false,
		"### 安全性":            false,
		"    ### Security":   false, // indented code block
		"":                   false,
	} {
		if got := update.HasSecuritySection(notes); got != want {
			t.Errorf("HasSecuritySection(%q) = %v, want %v", notes, got, want)
		}
	}
}
