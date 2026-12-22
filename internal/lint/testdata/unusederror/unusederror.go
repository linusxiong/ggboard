package unusederror

import "github.com/linusxiong/ggboard/internal/httpx"

func validate(name string) error {
	e := httpx.Validation(nil)
	if name == "" {
		e.WithField("name", "is required") // want unusederror
	}
	return e.WithField("name", "is required")
}
