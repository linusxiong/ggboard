package ignore

import "net/url"

func paths(raw string) string {
	//gglint:ignore nilresult -- raw is one of our own constants
	a, _ := url.Parse(raw)
	b, _ := url.Parse(raw) //gglint:ignore nilresult -- raw is one of our own constants
	//gglint:ignore nilresult
	c, _ := url.Parse(raw)
	//gglint:ignore nilresults -- no such rule
	//gglint:ignore pointerkey -- nothing here to silence
	return a.Path + b.Path + c.Path
}
