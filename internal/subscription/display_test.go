package subscription

import "testing"

// NodeProxies normalizes a name once when nothing renames it, so normalizing again must change nothing.
func FuzzDisplayNameIdempotent(f *testing.F) {
	for _, s := range []string{"香港 01", " a , b = c ", "a\u2028b\x00c", "🇭🇰  x\t", "\xff\xfe", "\u3000x\u00a0", "a\u200db"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if once := DisplayName(s, false); DisplayName(once, false) != once {
			t.Fatalf("%q: %q, then %q", s, once, DisplayName(once, false))
		}
	})
}
