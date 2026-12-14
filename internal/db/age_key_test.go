package db

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/config"
	"github.com/linusxiong/ggboard/internal/model"
)

// legacySubscriptionKey is subscription_keys before post-quantum keys: public_key was varchar(128), enough for an
// X25519 "age1…" (62 characters) but not for a hybrid "age1pq1…" (1,959).
type legacySubscriptionKey struct {
	UserID        uint64 `gorm:"primaryKey;autoIncrement:false"`
	PublicKey     string `gorm:"size:128;not null"`
	PrivateKeyEnc string `gorm:"type:text;not null"`
	Enabled       bool   `gorm:"not null;default:false"`
	CreatedAt     time.Time
}

const legacyAgePublicKey = "age1zvkyg2lqzraa2lnjvqej32nkuu0ues2s82hzrye869xeexvn73equnujwj"

// legacyAgeKeys creates the varchar(128) subscription_keys table with one X25519 key.
func legacyAgeKeys(t *testing.T, d *gorm.DB) {
	t.Helper()
	if err := d.Table("subscription_keys").Migrator().CreateTable(&legacySubscriptionKey{}); err != nil {
		t.Fatal(err)
	}
	row := legacySubscriptionKey{UserID: 7, PublicKey: legacyAgePublicKey, PrivateKeyEnc: "v1.sealed", Enabled: true,
		CreatedAt: time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC)}
	if err := d.Table("subscription_keys").Create(&row).Error; err != nil {
		t.Fatal(err)
	}
}

// checkAgeKeyColumn asserts Migrate widened public_key without touching the legacy row, so a hybrid key fits.
func checkAgeKeyColumn(t *testing.T, d *gorm.DB) {
	t.Helper()
	var legacy model.SubscriptionKey
	if err := d.First(&legacy, "user_id = ?", 7).Error; err != nil {
		t.Fatal(err)
	}
	if legacy.PublicKey != legacyAgePublicKey || legacy.PrivateKeyEnc != "v1.sealed" || !legacy.Enabled {
		t.Fatalf("legacy row = %+v", legacy)
	}
	hybrid := "age1pq1" + strings.Repeat("q", 1952)
	if err := d.Create(&model.SubscriptionKey{UserID: 9, PublicKey: hybrid, PrivateKeyEnc: "v1.sealed", CreatedAt: time.Now()}).Error; err != nil {
		t.Fatalf("insert a hybrid key: %v", err)
	}
	if err := d.Model(&model.SubscriptionKey{}).Where("user_id = ?", 7).Update("public_key", hybrid).Error; err != nil {
		t.Fatalf("regenerate the legacy key: %v", err)
	}
	var got []model.SubscriptionKey
	if err := d.Order("user_id").Find(&got).Error; err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].PublicKey != hybrid || got[1].PublicKey != hybrid {
		t.Fatalf("keys = %d rows, lengths %d", len(got), len(got[0].PublicKey))
	}
	if err := Migrate(d); err != nil { // idempotent
		t.Fatal(err)
	}
}

func TestUpgradeAgeKeyColumn(t *testing.T) {
	d, err := Open(config.DatabaseConfig{Driver: config.DriverSQLite, DSN: filepath.Join(t.TempDir(), "t.db")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Close(d) })
	legacyAgeKeys(t, d)
	if err := Migrate(d); err != nil {
		t.Fatal(err)
	}
	checkAgeKeyColumn(t, d)
}
