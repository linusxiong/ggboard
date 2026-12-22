package servememory

import (
	"bytes"
	"net/http"
	"os"
	"time"
)

func serve(w http.ResponseWriter, r *http.Request, body []byte, f *os.File) {
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body)) // want servememory
	http.ServeContent(w, r, "", time.Time{}, f)
}
