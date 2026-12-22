// Package siteasset stores and serves the brand images an administrator uploads (docs/BRANDING.md §2): the table
// site_assets behind an in-memory cache.
package siteasset

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/httpx"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/settings"
)

const (
	// MaxSize is the largest accepted image.
	MaxSize = 512 << 10
	// maxPixels is the largest accepted width and height: a small file can declare a size that exhausts the memory of
	// every browser that shows it.
	maxPixels = 4096
	// keepUnused is how long an image no setting refers to is kept: an administrator uploads first and saves later.
	keepUnused = 24 * time.Hour
	// maxCached bounds the file contents kept in memory. A site uses three images at most.
	maxCached = 8 << 20
)

// ErrNotFound means there is no such image.
var ErrNotFound = errors.New("siteasset: not found")

// Info describes a stored image.
type Info struct {
	Path          string
	ContentType   string
	Size          int
	Width, Height int // 0 = unknown
}

// File is a stored image with its content, ready to be served.
type File struct {
	Info
	Data []byte
	GZ   []byte // gzip encoding of an SVG; nil for the compressed formats
	ETag string // content hash, unquoted
}

// Store reads and writes site_assets. Reads are public and unauthenticated, so they cost a query only the first time:
// the index of all images is kept in memory, and a path that is not in it is answered without asking the database.
type Store struct {
	db  *gorm.DB
	now func() time.Time

	mu     sync.Mutex // held while loading and while dropping what is cached
	index  atomic.Pointer[map[string]*entry]
	cached int // bytes of file contents in index, guarded by mu
}

type entry struct {
	info Info
	file atomic.Pointer[File]
}

// Of returns the store of a, or nil once a is closed.
func Of(a *app.App) *Store {
	s, _ := a.Component("siteasset", func() any { return newStore(a.DB) }).(*Store)
	return s
}

func newStore(db *gorm.DB) *Store { return &Store{db: db, now: time.Now} }

// Stat describes the image served at path (/brand/<hash>.<ext>).
func (s *Store) Stat(ctx context.Context, path string) (Info, error) {
	e, err := s.lookup(ctx, path)
	if err != nil {
		return Info{}, err
	}
	return e.info, nil
}

// Open returns the image served at path.
func (s *Store) Open(ctx context.Context, path string) (*File, error) {
	e, err := s.lookup(ctx, path)
	if err != nil {
		return nil, err
	}
	if f := e.file.Load(); f != nil {
		return f, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if f := e.file.Load(); f != nil {
		return f, nil
	}
	hash, _, _ := model.ParseSiteAssetPath(path)
	var rows []model.SiteAsset
	if err := s.db.WithContext(ctx).Where("hash = ?", hash).Limit(1).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("siteasset: read %s: %w", hash, err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	f := &File{Info: e.info, Data: rows[0].Data, ETag: hash}
	if f.ContentType == typeSVG {
		gz, err := httpx.GzipBytes(f.Data)
		if err != nil {
			return nil, err
		}
		if len(gz) < len(f.Data) {
			f.GZ = gz
		}
	}
	size := len(f.Data) + len(f.GZ)
	if s.cached+size > maxCached {
		s.dropFiles()
	}
	// The index may have been replaced while this request waited; the entry then belongs to no one and is not counted.
	if idx := s.index.Load(); idx != nil && (*idx)[path] == e {
		e.file.Store(f)
		s.cached += size
	}
	return f, nil
}

func (s *Store) lookup(ctx context.Context, path string) (*entry, error) {
	if _, _, ok := model.ParseSiteAssetPath(path); !ok {
		return nil, ErrNotFound
	}
	idx := s.index.Load()
	if idx == nil {
		var err error
		if idx, err = s.loadIndex(ctx); err != nil {
			return nil, err
		}
	}
	e := (*idx)[path]
	if e == nil {
		return nil, ErrNotFound
	}
	return e, nil
}

// loadIndex reads the index under mu: forget (after a write was committed) waits for a load that may have read the rows
// from before the write, and drops its result.
func (s *Store) loadIndex(ctx context.Context) (*map[string]*entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx := s.index.Load(); idx != nil {
		return idx, nil
	}
	var rows []model.SiteAsset
	if err := s.db.WithContext(ctx).Omit("data").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("siteasset: read the index: %w", err)
	}
	idx := make(map[string]*entry, len(rows))
	for i := range rows {
		idx[rows[i].Path()] = &entry{info: infoOf(&rows[i])}
	}
	s.index.Store(&idx)
	return &idx, nil
}

func (s *Store) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.index.Store(nil)
	s.cached = 0
}

// dropFiles frees the file contents (mu held).
func (s *Store) dropFiles() {
	if idx := s.index.Load(); idx != nil {
		for _, e := range *idx {
			e.file.Store(nil)
		}
	}
	s.cached = 0
}

func infoOf(a *model.SiteAsset) Info {
	return Info{Path: a.Path(), ContentType: a.ContentType, Size: a.Size, Width: a.Width, Height: a.Height}
}

// Save checks data (Inspect), stores it and deletes the images no setting has referred to for a day. The write runs in
// inTx, the caller's transaction (which also checks that the caller may do this).
func (s *Store) Save(data []byte, inTx func(func(*gorm.DB) error) error) (Info, error) {
	img, err := Inspect(data)
	if err != nil {
		return Info{}, err
	}
	sum := sha256.Sum256(data)
	now := s.now()
	row := model.SiteAsset{
		Hash: hex.EncodeToString(sum[:16]), Ext: img.Ext, ContentType: img.ContentType,
		Size: len(data), Width: img.Width, Height: img.Height, Data: data, CreatedAt: now, UsedAt: now,
	}
	err = inTx(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "hash"}},
			DoUpdates: clause.AssignmentColumns([]string{"used_at"}),
		}).Create(&row).Error; err != nil {
			return err
		}
		return deleteUnused(tx, now.Add(-keepUnused))
	})
	if err != nil {
		return Info{}, err
	}
	s.forget()
	return infoOf(&row), nil
}

// deleteUnused deletes the images last used before cutoff that no stored setting refers to.
func deleteUnused(tx *gorm.DB, cutoff time.Time) error {
	var rows []model.Setting
	if err := tx.Where(map[string]any{"key": settings.ImageKeys()}).Find(&rows).Error; err != nil {
		return err
	}
	used := []string{}
	for _, r := range rows {
		var v string
		if json.Unmarshal([]byte(r.Value), &v) != nil {
			continue // not a string: no image
		}
		if hash, _, ok := model.ParseSiteAssetPath(v); ok && !slices.Contains(used, hash) {
			used = append(used, hash)
		}
	}
	q := tx.Where("used_at < ?", cutoff)
	if len(used) > 0 {
		q = q.Where("hash NOT IN ?", used)
	}
	return q.Delete(&model.SiteAsset{}).Error
}
