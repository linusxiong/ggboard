package static

import (
	"io/fs"
	"regexp"
)

// BuildHeader is the response header that carries the build id of the served frontend (internal/router sets it on
// every response). The SPA compares it with the build id of the page it runs (web/src/lib/build.ts): a different id
// means a newer frontend has been deployed and the chunks the page has not loaded yet may be gone.
const BuildHeader = "X-GGBoard-Build"

// buildMeta matches the build id that `pnpm build` writes into index.html (web/vite.config.ts): 12 lowercase hex
// characters derived from the build's hashed file names. Anything else is ignored, never echoed into a header.
var (
	buildMeta = regexp.MustCompile(`<meta\s[^>]*\bname="ggboard-build"[^>]*>`)
	buildID   = regexp.MustCompile(`\bcontent="([0-9a-f]{12})"`)
)

// buildOf reads the build id of the frontend in fsys: index.html, else the plain shell (ShellFile). "" when neither
// exists or has a valid id (a dev build, or a build from before build ids).
func buildOf(fsys fs.FS) string {
	for _, name := range []string{"index.html", ShellFile} {
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			continue
		}
		if m := buildID.FindSubmatch(buildMeta.Find(b)); m != nil {
			return string(m[1])
		}
	}
	return ""
}

// Build returns the build id of the served frontend, read once when the handler was created ("" = none).
func (h *Handler) Build() string { return h.build }
