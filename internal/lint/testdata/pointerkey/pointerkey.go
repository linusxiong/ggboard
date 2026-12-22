package pointerkey

import (
	"fmt"
	"reflect"
)

type catalog struct{ version int }

func keys(c *catalog) (string, uintptr, string) {
	k := fmt.Sprintf("catalog:%p", c) // want pointerkey
	p := reflect.ValueOf(c).Pointer() // want pointerkey
	return k, p, fmt.Sprintf("catalog:%d", c.version)
}
