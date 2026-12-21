//go:build integration

package db_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/config"
	"github.com/linusxiong/ggboard/internal/db"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/service/siteasset"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// Uploaded images on real servers: a file at the size limit comes back byte for byte, the second upload of a file is
// an upsert, saving a setting locks the row, and unused rows are deleted.
func TestIntegrationSiteAssets(t *testing.T) {
	for _, driver := range []string{config.DriverPostgres, config.DriverMySQL} {
		t.Run(driver, func(t *testing.T) {
			dsn := db.ITDatabase(t, driver)
			a := testutil.NewTestApp(t, testutil.WithConfig(func(c *config.Config) {
				c.Database = config.DatabaseConfig{Driver: driver, DSN: dsn}
			}))
			save := func(data []byte) siteasset.Info {
				t.Helper()
				info, err := siteasset.Of(a).Save(data, func(run func(*gorm.DB) error) error { return a.DB.Transaction(run) })
				if err != nil {
					t.Fatal(err)
				}
				return info
			}
			// A PNG header and then every byte value up to the limit.
			ihdr := []byte("IHDR\x00\x00\x02\x00\x00\x00\x02\x00\x08\x00\x00\x00\x00")
			png := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d"), ihdr...)
			png = binary.BigEndian.AppendUint32(png, crc32.ChecksumIEEE(ihdr))
			png = append(png, bytes.Repeat(allBytes(), siteasset.MaxSize/256)...)[:siteasset.MaxSize]
			logo := save(png)
			if again := save(png); again != logo || logo.Size != siteasset.MaxSize || logo.Width != 512 {
				t.Fatalf("info = %+v, then %+v", logo, again)
			}
			unused := save([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
			if err := a.Settings.Set(map[string]any{"logo": logo.Path}); err != nil {
				t.Fatal(err)
			}
			if err := a.DB.Model(&model.SiteAsset{}).Where("1 = 1").UpdateColumn("used_at", time.Now().Add(-48*time.Hour)).Error; err != nil {
				t.Fatal(err)
			}
			save([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1"/>`))
			if f, err := siteasset.Of(a).Open(bg, logo.Path); err != nil || !bytes.Equal(f.Data, png) {
				t.Fatalf("the logo: %v", err)
			}
			if _, err := siteasset.Of(a).Open(bg, unused.Path); !errors.Is(err, siteasset.ErrNotFound) {
				t.Fatalf("the unused image: %v", err)
			}
			if err := a.Settings.Set(map[string]any{"favicon": unused.Path}); err == nil {
				t.Fatal("a deleted image was accepted")
			}
		})
	}
}
