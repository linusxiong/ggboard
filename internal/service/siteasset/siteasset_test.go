package siteasset_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/service/siteasset"
	"github.com/linusxiong/ggboard/internal/settings"
	"github.com/linusxiong/ggboard/internal/testutil"
)

var bg = context.Background()

func svg(label string) []byte {
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="20"><title>` + label + `</title></svg>`)
}

// inTx runs the write in a plain transaction (the API adds the check of the administrator).
func inTx(a *app.App) func(func(*gorm.DB) error) error {
	return func(run func(*gorm.DB) error) error { return a.DB.Transaction(run) }
}

func save(t *testing.T, a *app.App, data []byte) siteasset.Info {
	t.Helper()
	info, err := siteasset.Of(a).Save(data, inTx(a))
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func count(t *testing.T, a *app.App) (n int64) {
	t.Helper()
	if err := a.DB.Model(&model.SiteAsset{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSaveAndOpen(t *testing.T) {
	a := testutil.NewTestApp(t)
	st := siteasset.Of(a)
	data := svg(strings.Repeat("logo ", 400))
	info := save(t, a, data)
	if _, ext, ok := model.ParseSiteAssetPath(info.Path); !ok || ext != "svg" || info.ContentType != "image/svg+xml" ||
		info.Size != len(data) || info.Width != 10 || info.Height != 20 {
		t.Fatalf("info = %+v", info)
	}
	// The same file again is the same row and the same path.
	if again := save(t, a, data); again != info || count(t, a) != 1 {
		t.Fatalf("second upload = %+v, %d rows", again, count(t, a))
	}
	f, err := st.Open(bg, info.Path)
	if err != nil || !bytes.Equal(f.Data, data) || f.Info != info || len(f.GZ) == 0 || len(f.GZ) >= len(data) {
		t.Fatalf("open = %+v %v", f, err)
	}
	if again, err := st.Open(bg, info.Path); err != nil || again != f {
		t.Fatalf("second open = %p %v, want the cached %p", again, err, f)
	}
	for _, p := range []string{"", "/brand/", info.Path + "/", strings.TrimSuffix(info.Path, "svg") + "png", "/brand/" + strings.Repeat("0", 32) + ".svg",
		"/brand/../brand/x.svg", strings.ToUpper(info.Path)} {
		if _, err := st.Open(bg, p); !errors.Is(err, siteasset.ErrNotFound) {
			t.Errorf("%q: %v, want not found", p, err)
		}
	}
	if _, err := st.Save([]byte("GIF89a"), inTx(a)); err == nil || count(t, a) != 1 {
		t.Fatalf("a refused file: %v, %d rows", err, count(t, a))
	}
	refused := errors.New("no longer an administrator")
	if _, err := st.Save(svg("other"), func(func(*gorm.DB) error) error { return refused }); !errors.Is(err, refused) || count(t, a) != 1 {
		t.Fatalf("a refused caller: %v, %d rows", err, count(t, a))
	}
}

// Rows no setting refers to go once they are a day old, at the next upload and not before.
func TestUnusedImagesAreDeleted(t *testing.T) {
	a := testutil.NewTestApp(t)
	logo, dark, old, recent := save(t, a, svg("logo")), save(t, a, svg("dark")), save(t, a, svg("old")), save(t, a, svg("recent"))
	if err := a.Settings.Set(map[string]any{"logo": logo.Path, "logo_dark": dark.Path, "favicon": "https://example.com/f.ico"}); err != nil {
		t.Fatal(err)
	}
	age := func(d time.Duration, infos ...siteasset.Info) {
		t.Helper()
		for _, in := range infos {
			hash, _, _ := model.ParseSiteAssetPath(in.Path)
			if err := a.DB.Model(&model.SiteAsset{}).Where("hash = ?", hash).UpdateColumn("used_at", time.Now().Add(-d)).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	exists := func(in siteasset.Info) bool {
		t.Helper()
		_, err := siteasset.Of(a).Open(bg, in.Path)
		if err != nil && !errors.Is(err, siteasset.ErrNotFound) {
			t.Fatal(err)
		}
		return err == nil
	}
	age(48*time.Hour, logo, dark, old)
	age(23*time.Hour, recent)
	if !exists(old) {
		t.Fatal("deleted before the next upload")
	}
	first := save(t, a, svg("new"))
	if !exists(logo) || !exists(dark) || exists(old) || !exists(recent) || !exists(first) {
		t.Fatalf("logo %v dark %v old %v recent %v new %v", exists(logo), exists(dark), exists(old), exists(recent), exists(first))
	}

	// Uploading an old unused file again keeps it for the setting that is about to be saved.
	age(48*time.Hour, recent)
	save(t, a, svg("recent"))
	if !exists(recent) {
		t.Fatal("the image just uploaded was deleted")
	}

	// A setting that is saved counts as use, and one that no longer refers to an image frees it.
	age(48*time.Hour, logo, first)
	if err := a.Settings.Set(map[string]any{"logo": first.Path}); err != nil {
		t.Fatal(err)
	}
	save(t, a, svg("another"))
	if exists(logo) || !exists(first) {
		t.Fatalf("after changing the logo: old %v new %v", exists(logo), exists(first))
	}
}

// A path that is not in the index is answered from memory: anyone can ask for /brand/<random>.
func TestUnknownPathsCostNoQuery(t *testing.T) {
	a := testutil.NewTestApp(t)
	info := save(t, a, svg("logo"))
	var queries atomic.Int32
	if err := a.DB.Callback().Query().Before("gorm:query").Register("count", func(*gorm.DB) { queries.Add(1) }); err != nil {
		t.Fatal(err)
	}
	st := siteasset.Of(a)
	for i := range 100 {
		if _, err := st.Open(bg, fmt.Sprintf("/brand/%032x.png", i)); !errors.Is(err, siteasset.ErrNotFound) {
			t.Fatal(err)
		}
		if _, err := st.Open(bg, info.Path); err != nil {
			t.Fatal(err)
		}
	}
	if n := queries.Load(); n != 2 { // the index, the file
		t.Fatalf("%d queries", n)
	}
}

// An index that was read before an upload committed must not hide the new image afterwards (MISTAKES #242).
func TestUploadDuringIndexLoad(t *testing.T) {
	a := testutil.NewTestApp(t)
	st := siteasset.Of(a)
	loaded, release := make(chan struct{}), make(chan struct{})
	var once atomic.Bool
	if err := a.DB.Callback().Query().After("gorm:query").Register("gate", func(tx *gorm.DB) {
		if tx.Statement.Table == "site_assets" && once.CompareAndSwap(false, true) {
			close(loaded) // the rows are read; the index is not stored yet
			<-release
		}
	}); err != nil {
		t.Fatal(err)
	}
	reader := make(chan error, 1)
	go func() {
		_, err := st.Open(bg, "/brand/"+strings.Repeat("0", 32)+".png")
		reader <- err
	}()
	<-loaded
	saved := make(chan siteasset.Info, 1)
	go func() {
		info, err := st.Save(svg("logo"), inTx(a))
		if err != nil {
			t.Error(err)
		}
		saved <- info
	}()
	for count(t, a) == 0 { // committed while the reader still holds the old rows
		time.Sleep(time.Millisecond)
	}
	close(release)
	if err := <-reader; !errors.Is(err, siteasset.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := st.Open(bg, (<-saved).Path); err != nil {
		t.Fatalf("the uploaded image: %v", err)
	}
}

func TestImageKeys(t *testing.T) {
	if got := strings.Join(settings.ImageKeys(), " "); got != "logo logo_dark favicon" {
		t.Fatalf("image settings = %s", got)
	}
}
