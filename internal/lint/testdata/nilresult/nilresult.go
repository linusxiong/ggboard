package nilresult

import (
	"encoding/json"
	"net/url"
)

func query(raw string) string {
	u, _ := url.Parse(raw) // want nilresult
	b, _ := json.Marshal(u.Query())
	_, _ = url.Parse(raw)
	v, err := url.Parse(raw)
	if err != nil {
		return string(b)
	}
	return v.Path
}
