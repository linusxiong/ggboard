package update

import (
	"regexp"
	"strings"
)

// semverRe is the regular expression of semver.org (2.0.0): MAJOR.MINOR.PATCH, an optional pre-release and optional
// build metadata. Captures: 1-3 the numbers, 4 the pre-release, 5 the build metadata.
var semverRe = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)` +
	`(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?` +
	`(?:\+([0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$`)

// describeRe is the suffix `git describe --tags` adds to a build after a tag: -<commits since the tag>-g<hash>.
var describeRe = regexp.MustCompile(`-\d+-g[0-9a-f]{4,64}$`)

// Version is a parsed semantic version.
type Version struct {
	Major, Minor, Patch string // decimal, without leading zeros
	Pre                 []string
	Build               string
}

// ParseSemver parses "1.2.3", "1.2.3-rc.1" or "1.2.3+build" (no leading "v").
func ParseSemver(s string) (Version, bool) {
	m := semverRe.FindStringSubmatch(s)
	if m == nil {
		return Version{}, false
	}
	v := Version{Major: m[1], Minor: m[2], Patch: m[3], Build: m[5]}
	if m[4] != "" {
		v.Pre = strings.Split(m[4], ".")
	}
	return v, true
}

// String is the version without a leading "v": "1.2.3", "1.2.3-rc.1", "1.2.3+build".
func (v Version) String() string {
	s := v.Major + "." + v.Minor + "." + v.Patch
	if len(v.Pre) > 0 {
		s += "-" + strings.Join(v.Pre, ".")
	}
	if v.Build != "" {
		s += "+" + v.Build
	}
	return s
}

// BaseVersion returns the release a build is based on, from the version `ggboard version` prints (main.version, set
// by `make build` and the release workflows to `git describe --tags --always --dirty` or the tag):
//
//	v1.2.3                     → 1.2.3
//	v1.2.3-rc.1                → 1.2.3-rc.1
//	v1.2.3-4-gabc1234          → 1.2.3 (4 commits after v1.2.3)
//	v1.2.3-4-gabc1234-dirty    → 1.2.3
//	dev, abc1234, 1.2.3, v1.2  → false
//
// The suffixes are removed from the end before the rest is parsed, since a pre-release may itself contain hyphens.
func BaseVersion(current string) (Version, bool) {
	s := strings.TrimSpace(current)
	rest, ok := strings.CutPrefix(s, "v")
	if !ok {
		return Version{}, false
	}
	rest = strings.TrimSuffix(rest, "-dirty")
	if loc := describeRe.FindStringIndex(rest); loc != nil {
		rest = rest[:loc[0]]
	}
	return ParseSemver(rest)
}

// Compare returns -1, 0 or +1 as a has lower, equal or higher precedence than b (semver.org §11; build metadata is
// ignored).
func Compare(a, b Version) int {
	for _, p := range [][2]string{{a.Major, b.Major}, {a.Minor, b.Minor}, {a.Patch, b.Patch}} {
		if c := compareNumeric(p[0], p[1]); c != 0 {
			return c
		}
	}
	switch {
	case len(a.Pre) == 0 && len(b.Pre) == 0:
		return 0
	case len(a.Pre) == 0:
		return 1 // 1.2.3 > 1.2.3-rc.1
	case len(b.Pre) == 0:
		return -1
	}
	for i := 0; i < len(a.Pre) && i < len(b.Pre); i++ {
		if c := compareIdentifier(a.Pre[i], b.Pre[i]); c != 0 {
			return c
		}
	}
	return sign(len(a.Pre) - len(b.Pre))
}

// compareIdentifier compares two pre-release identifiers: numeric ones numerically, others in ASCII order, and a
// numeric identifier is lower than an alphanumeric one.
func compareIdentifier(a, b string) int {
	an, bn := isNumeric(a), isNumeric(b)
	switch {
	case an && bn:
		return compareNumeric(a, b)
	case an:
		return -1
	case bn:
		return 1
	}
	return strings.Compare(a, b)
}

// compareNumeric compares decimal strings without leading zeros (any length: no overflow).
func compareNumeric(a, b string) int {
	if len(a) != len(b) {
		return sign(len(a) - len(b))
	}
	return strings.Compare(a, b)
}

func isNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
