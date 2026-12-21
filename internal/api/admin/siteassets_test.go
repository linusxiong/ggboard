package admin_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/linusxiong/ggboard/internal/api/admin"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/service/siteasset"
	"github.com/linusxiong/ggboard/internal/testutil"
)

const testSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 12"><path d="M0 0"/></svg>`

func TestSiteAssetUpload(t *testing.T) {
	a := testutil.NewTestApp(t)
	r := testutil.NewRouterWith(t, a, admin.Register)
	root := testutil.Login(t, a, testutil.CreateAdmin(t, a, "root@example.com"))
	staff := testutil.Login(t, a, testutil.CreateStaff(t, a, "staff@example.com"))
	upload := func(token, contentType string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		return testutil.DoWithHeaders(t, r, http.MethodPost, "/api/v1/admin/site/assets", body, token, map[string]string{"Content-Type": contentType})
	}

	rec := upload(root, "image/svg+xml", []byte(testSVG))
	testutil.ExpectStatus(t, rec, http.StatusOK)
	got := testutil.Decode[map[string]any](t, rec)
	url, _ := got["url"].(string)
	if _, ext, ok := model.ParseSiteAssetPath(url); !ok || ext != "svg" || len(got) != 5 || got["content_type"] != "image/svg+xml" ||
		got["size"] != float64(len(testSVG)) || got["width"] != 24.0 || got["height"] != 12.0 {
		t.Fatalf("answer = %v", got)
	}
	// The setting takes the path; the upload itself changed nothing.
	if a.Settings.String("logo") != "" {
		t.Fatal("the upload changed the logo")
	}
	testutil.ExpectStatus(t, testutil.Do(t, r, http.MethodPut, "/api/v1/admin/settings", map[string]any{"logo": url, "logo_display": "image"}, root), http.StatusOK)
	if a.Settings.String("logo") != url {
		t.Fatalf("logo = %q", a.Settings.String("logo"))
	}
	rec = testutil.Do(t, r, http.MethodPut, "/api/v1/admin/settings", map[string]any{
		"favicon":         "/brand/" + strings.Repeat("0", 32) + ".png",
		"landing_content": map[string]any{"en": map[string]any{"features": []any{map[string]any{"icon": "x", "title": "t"}}}},
	}, root)
	testutil.ExpectStatus(t, rec, http.StatusBadRequest)
	if e := testutil.DecodeError(t, rec); len(e.Errors["landing_content.en.features.0.icon"]) != 1 {
		t.Fatalf("errors = %v", e.Errors)
	}

	for _, tc := range []struct {
		name, token, contentType string
		body                     []byte
		status                   int
	}{
		{"no login", "", "image/svg+xml", []byte(testSVG), http.StatusUnauthorized},
		{"staff", staff, "image/svg+xml", []byte(testSVG), http.StatusForbidden},
		{"form", root, "multipart/form-data; boundary=x", []byte("--x--"), http.StatusUnsupportedMediaType},
		{"json", root, "application/json", []byte("{}"), http.StatusUnsupportedMediaType},
		{"empty", root, "image/png", nil, http.StatusBadRequest},
		{"not an image", root, "image/png", []byte("GIF89a"), http.StatusBadRequest},
		{"script", root, "image/svg+xml", []byte(strings.Replace(testSVG, "<path", "<script/><path", 1)), http.StatusBadRequest},
		{"too large", root, "image/svg+xml", append([]byte(testSVG), bytes.Repeat([]byte(" "), siteasset.MaxSize)...), http.StatusRequestEntityTooLarge},
	} {
		if rec := upload(tc.token, tc.contentType, tc.body); rec.Code != tc.status {
			t.Errorf("%s: %d %s, want %d", tc.name, rec.Code, rec.Body, tc.status)
		}
	}
	// The type comes from the bytes, not from the header; exactly the limit is accepted.
	full := append([]byte(testSVG), bytes.Repeat([]byte(" "), siteasset.MaxSize-len(testSVG))...)
	for _, ct := range []string{"image/png", "application/octet-stream", ""} {
		if rec := upload(root, ct, full); rec.Code != http.StatusOK || testutil.Decode[map[string]any](t, rec)["content_type"] != "image/svg+xml" {
			t.Errorf("Content-Type %q: %d %s", ct, rec.Code, rec.Body)
		}
	}
	var n int64
	if err := a.DB.Model(&model.SiteAsset{}).Count(&n).Error; err != nil || n != 2 {
		t.Fatalf("%d rows (%v), want the two accepted files", n, err)
	}
}

// endless never ends; reading more than limit of it fails the test.
type endless struct {
	t     *testing.T
	limit int
}

func (r *endless) Read(p []byte) (int, error) {
	if r.limit -= len(p); r.limit < 0 {
		r.t.Error("the body was read past the limit")
		return 0, errors.New("too much")
	}
	return len(p), nil
}

// The limit holds while the body is read, also when no Content-Length announces its size.
func TestSiteAssetUploadStopsReading(t *testing.T) {
	a := testutil.NewTestApp(t)
	r := testutil.NewRouterWith(t, a, admin.Register)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/site/assets", io.NopCloser(&endless{t: t, limit: 2 * siteasset.MaxSize}))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "image/png")
	req.Header.Set("Authorization", "Bearer "+testutil.Login(t, a, testutil.CreateAdmin(t, a, "root@example.com")))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	testutil.ExpectStatus(t, rec, http.StatusRequestEntityTooLarge)
}
