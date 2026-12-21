package model

import (
	"strings"
	"time"
)

// SiteAssetPrefix is the public path uploaded brand images are served under (docs/BRANDING.md §2).
const SiteAssetPrefix = "/brand/"

// siteAssetHashLen is the length of SiteAsset.Hash: the first 128 bits of the SHA-256 of the file, in hex.
const siteAssetHashLen = 32

// SiteAsset is one uploaded brand image (logo, favicon), served as /brand/<hash>.<ext>. It is stored in the database so
// that backups and `ggboard db copy` include it. Settings refer to it by path; see internal/service/siteasset.
type SiteAsset struct {
	Hash        string `gorm:"primaryKey;size:32" json:"hash"` // content hash: the same file twice is one row
	Ext         string `gorm:"size:8;not null" json:"ext"`     // png, jpg, webp, ico or svg
	ContentType string `gorm:"size:64;not null" json:"content_type"`
	Size        int    `gorm:"not null;default:0" json:"size"`
	Width       int    `gorm:"not null;default:0" json:"width"` // pixels; 0 = unknown
	Height      int    `gorm:"not null;default:0" json:"height"`
	// Data is the file: at most 512 KiB, a BLOB (LONGBLOB on MySQL, BYTEA on PostgreSQL).
	Data      []byte    `gorm:"not null" json:"-"`
	CreatedAt time.Time `json:"created_at"`
	// UsedAt is the last upload of the file or the last save of a setting that refers to it; rows nothing refers to are
	// deleted once it is a day old.
	UsedAt time.Time `gorm:"not null" json:"used_at"`
}

// Path is the public path of the image.
func (a *SiteAsset) Path() string { return SiteAssetPrefix + a.Hash + "." + a.Ext }

// ParseSiteAssetPath splits /brand/<hash>.<ext>. ok is false for anything that is not the path of an uploaded image;
// it says nothing about whether the image exists.
func ParseSiteAssetPath(p string) (hash, ext string, ok bool) {
	name, found := strings.CutPrefix(p, SiteAssetPrefix)
	if !found {
		return "", "", false
	}
	hash, ext, found = strings.Cut(name, ".")
	if !found || len(hash) != siteAssetHashLen || strings.Trim(hash, "0123456789abcdef") != "" {
		return "", "", false
	}
	switch ext {
	case "png", "jpg", "webp", "ico", "svg":
		return hash, ext, true
	}
	return "", "", false
}
