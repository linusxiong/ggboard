// Package traffic aggregates node traffic reports in memory and flushes them to the database: users.u/d increments
// (multiplied by the node rate) plus daily stat_users / stat_nodes upserts.
package traffic

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/linusxiong/ggboard/internal/config"
	dbx "github.com/linusxiong/ggboard/internal/db"
	"github.com/linusxiong/ggboard/internal/model"
)

// Usage is the raw upload/download of one user in one report.
type Usage struct{ Up, Down int64 }

type entry struct {
	rate     float64
	up, down int64
}

// shard is the pending traffic of one node. Reports of different nodes never wait for each other.
type shard struct {
	mu sync.Mutex
	m  map[uint64]entry // user id → pending
}

// Accumulator is safe for concurrent use.
type Accumulator struct {
	// mu is held shared for the whole of an addition and exclusively to take the window over for a flush (or to add a
	// node to it), so a flush never misses an addition that is still in progress.
	mu    sync.RWMutex
	nodes map[uint64]*shard
	now   func() time.Time
	chunk int // chunkPairs, smaller in tests
}

// New returns an empty accumulator.
func New() *Accumulator {
	return &Accumulator{nodes: map[uint64]*shard{}, now: time.Now, chunk: chunkPairs}
}

// SetClock replaces the time source used to pick record_at (tests).
func (a *Accumulator) SetClock(now func() time.Time) {
	a.mu.Lock()
	a.now = now
	a.mu.Unlock()
}

// Add records raw bytes for (nodeID, userID). rate is the node multiplier applied to user usage
// (the latest rate wins for the pending entry). Negative values are ignored.
func (a *Accumulator) Add(nodeID, userID uint64, rate float64, up, down int64) {
	a.AddReport(nodeID, rate, map[uint64]Usage{userID: {Up: up, Down: down}})
}

// AddReport is Add for every user of one node report, under one lock.
func (a *Accumulator) AddReport(nodeID uint64, rate float64, users map[uint64]Usage) {
	if len(users) == 0 {
		return
	}
	if rate < 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		rate = 1
	}
	s := a.acquire(nodeID, len(users))
	defer a.mu.RUnlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, t := range users {
		up, down := max(t.Up, 0), max(t.Down, 0)
		if up == 0 && down == 0 {
			continue
		}
		e := s.m[id]
		s.m[id] = entry{rate: rate, up: satAdd(e.up, up), down: satAdd(e.down, down)}
	}
}

// acquire returns the shard of nodeID with a.mu held shared; the caller releases it.
func (a *Accumulator) acquire(nodeID uint64, size int) *shard {
	for {
		a.mu.RLock()
		if s := a.nodes[nodeID]; s != nil {
			return s
		}
		a.mu.RUnlock()
		a.mu.Lock()
		if a.nodes[nodeID] == nil {
			a.nodes[nodeID] = &shard{m: make(map[uint64]entry, size)}
		}
		a.mu.Unlock()
	}
}

// satAdd adds two non-negative counters, saturating at MaxInt64 instead of wrapping to a negative value
// (a wrapped counter would lower the user's usage).
func satAdd(a, b int64) int64 {
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// Pending returns the number of buffered (node, user) pairs.
func (a *Accumulator) Pending() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	n := 0
	for _, s := range a.nodes {
		s.mu.Lock()
		n += len(s.m)
		s.mu.Unlock()
	}
	return n
}

// pair is the traffic of one user on one node in the window being flushed.
type pair struct {
	user, node uint64
	entry
}

const (
	// chunkPairs is about how many pairs one transaction writes. The write lock of SQLite is released between chunks:
	// a full window of a large panel (hundreds of thousands of pairs) would otherwise hold every other writer up for
	// seconds. Typical windows fit in one chunk.
	chunkPairs = 10_000
	// maxPause bounds the pause between two chunks on SQLite.
	maxPause = 50 * time.Millisecond
)

// Flush writes everything buffered so far, ordered by user, in transactions of about chunkPairs pairs. Each
// transaction is complete in itself: a user's increments, the matching stat_users rows and the chunk's part of
// stat_nodes. When one fails, that chunk and everything after it is merged back into the buffer (the chunks before it
// are committed), so nothing is lost and nothing is written twice.
func (a *Accumulator) Flush(ctx context.Context, db *gorm.DB) error {
	pairs, now := a.take()
	day := model.Day(now)
	for len(pairs) > 0 {
		n := chunkEnd(pairs, a.chunk)
		start := time.Now()
		if err := write(ctx, db, pairs[:n], day); err != nil {
			a.restore(pairs)
			return err
		}
		pairs = pairs[n:]
		if len(pairs) > 0 && db.Dialector.Name() == config.DriverSQLite {
			// SQLite's lock is not fair: writers waiting for it poll (busy_timeout), so the next chunk would
			// usually get it first. Leave them a gap as long as the chunk held it.
			sleep(ctx, min(time.Since(start), maxPause))
		}
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// chunkEnd returns the end of the first chunk of pairs (ordered by user): at least size pairs, unless there are
// fewer, and never a part of a user.
func chunkEnd(pairs []pair, size int) int {
	if len(pairs) <= size {
		return len(pairs)
	}
	n := size
	for n < len(pairs) && pairs[n].user == pairs[n-1].user {
		n++
	}
	return n
}

// take empties the buffer and returns its pairs ordered by user and node (a deterministic order keeps lock
// acquisition consistent across concurrent writers) and the current time.
func (a *Accumulator) take() ([]pair, time.Time) {
	a.mu.Lock()
	nodes := a.nodes
	a.nodes = make(map[uint64]*shard, len(nodes))
	now := a.now()
	a.mu.Unlock()
	// No addition can reach these shards any more: additions hold a.mu.
	n := 0
	for _, s := range nodes {
		n += len(s.m)
	}
	pairs := make([]pair, 0, n)
	for node, s := range nodes {
		for user, e := range s.m {
			pairs = append(pairs, pair{user: user, node: node, entry: e})
		}
	}
	slices.SortFunc(pairs, func(x, y pair) int {
		if c := cmp.Compare(x.user, y.user); c != 0 {
			return c
		}
		return cmp.Compare(x.node, y.node)
	})
	return pairs, now
}

// restore merges pairs back into the buffer; the rate of an entry reported meanwhile wins.
func (a *Accumulator) restore(pairs []pair) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range pairs {
		s := a.nodes[p.node]
		if s == nil {
			s = &shard{m: map[uint64]entry{}}
			a.nodes[p.node] = s
		}
		cur, ok := s.m[p.user]
		if !ok {
			s.m[p.user] = p.entry
			continue
		}
		s.m[p.user] = entry{rate: cur.rate, up: satAdd(cur.up, p.up), down: satAdd(cur.down, p.down)}
	}
}

// scaled returns floor(v × rate) (docs/NODE_PROTOCOLS.md §2.3), clamped to [0, MaxInt64]: converting a
// float64 ≥ 2^63 to int64 is implementation-defined in Go.
func scaled(v int64, rate float64) int64 {
	f := math.Floor(float64(v) * rate)
	if !(f > 0) { // also NaN
		return 0
	}
	if f >= math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(f)
}

// maxUserID is the largest id a user row can have (signed BIGINT on every dialect); larger ids cannot be bound
// as query parameters by database/sql and would make every flush fail.
const maxUserID = math.MaxInt64

// userUsage is what one chunk adds to a user.
type userUsage struct {
	id   uint64
	u, d int64
}

// statUserRow is model.StatUser without its id: GORM would ask for the generated ids of a multi-row insert
// (RETURNING) and read them back, a third of the statement's cost.
type statUserRow struct {
	UserID   uint64
	NodeID   uint64
	Rate     float64
	U        int64     `gorm:"column:u"`
	D        int64     `gorm:"column:d"`
	RecordAt time.Time `gorm:"type:date"`
}

// TableName maps the row to the table of model.StatUser.
func (statUserRow) TableName() string { return "stat_users" }

const statUserColumns = 6

// write stores one chunk (pairs ordered by user) in one transaction.
func write(ctx context.Context, db *gorm.DB, pairs []pair, day time.Time) error {
	users := make([]userUsage, 0, len(pairs))
	statUsers := make([]statUserRow, 0, len(pairs))
	nodes := map[uint64]Usage{}
	for i := range pairs {
		p := &pairs[i]
		n := nodes[p.node]
		nodes[p.node] = Usage{Up: satAdd(n.Up, p.up), Down: satAdd(n.Down, p.down)}
		if p.user == 0 || p.user > maxUserID {
			continue
		}
		su, sd := scaled(p.up, p.rate), scaled(p.down, p.rate)
		if len(users) == 0 || users[len(users)-1].id != p.user {
			users = append(users, userUsage{id: p.user})
		}
		last := &users[len(users)-1]
		last.u, last.d = satAdd(last.u, su), satAdd(last.d, sd)
		statUsers = append(statUsers, statUserRow{UserID: p.user, NodeID: p.node, Rate: p.rate, U: su, D: sd, RecordAt: day})
	}
	statNodes := make([]model.StatNode, 0, len(nodes))
	for id, t := range nodes {
		statNodes = append(statNodes, model.StatNode{NodeID: id, U: t.Up, D: t.Down, RecordAt: day})
	}
	slices.SortFunc(statNodes, func(x, y model.StatNode) int { return cmp.Compare(x.NodeID, y.NodeID) })

	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Unknown uids are ignored (docs/NODE_PROTOCOLS.md §2.3): a node may report a deleted user, and a
		// bogus id must not poison the batch (it would be restored and fail every later flush).
		unknown, err := addUsage(tx, users)
		if err != nil {
			return err
		}
		if len(unknown) > 0 {
			statUsers = slices.DeleteFunc(statUsers, func(r statUserRow) bool { return unknown[r.UserID] })
		}
		if len(statUsers) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "user_id"}, {Name: "node_id"}, {Name: "record_at"}},
				DoUpdates: clause.Assignments(map[string]any{
					"u":    AddExcluded(tx, "stat_users", "u"),
					"d":    AddExcluded(tx, "stat_users", "d"),
					"rate": Excluded(tx, "rate"),
				}),
			}).CreateInBatches(&statUsers, dbx.BatchRows(tx, statUserColumns)).Error; err != nil {
				return fmt.Errorf("traffic: upsert stat_users: %w", err)
			}
		}
		return upsertNodes(tx, statNodes)
	})
}

// addUsage adds every usage to users.u / users.d (saturating; a negative stored counter becomes MaxInt64) with
// multi-row updates and returns the ids that have no user row.
func addUsage(tx *gorm.DB, users []userUsage) (map[uint64]bool, error) {
	var unknown map[uint64]bool
	for part := range slices.Chunk(users, dbx.BatchRows(tx, 3)) {
		args := make([]any, 0, 3*len(part))
		for _, u := range part {
			args = append(args, u.id, u.u, u.d)
		}
		res := tx.Exec(addUsageSQL(tx.Dialector.Name(), len(part)), args...)
		if res.Error != nil {
			return nil, fmt.Errorf("traffic: update users: %w", res.Error)
		}
		if res.RowsAffected == int64(len(part)) {
			continue // every id matched a row
		}
		// Some id has no row (or, on MySQL, a row kept its values): ask which exist.
		ids := make([]uint64, len(part))
		for i, u := range part {
			ids[i] = u.id
		}
		var known []uint64
		if err := tx.Model(&model.User{}).Where("id IN ?", ids).Order("id").Pluck("id", &known).Error; err != nil {
			return nil, fmt.Errorf("traffic: load users: %w", err)
		}
		for _, id := range ids {
			if _, ok := slices.BinarySearch(known, id); !ok {
				if unknown == nil {
					unknown = map[uint64]bool{}
				}
				unknown[id] = true
			}
		}
	}
	return unknown, nil
}

// addUsageSQL returns the statement that adds n rows of (id, u, d) parameters to the users with those ids. Every
// value is cast: an untyped parameter of a derived table would be text (PostgreSQL) or floating point (MySQL).
func addUsageSQL(dialect string, n int) string {
	add := func(col string) string {
		return "CASE WHEN users." + col + " < 0 OR users." + col + " > 9223372036854775807 - v." + col +
			" THEN 9223372036854775807 ELSE users." + col + " + v." + col + " END"
	}
	if dialect == config.DriverMySQL {
		const row = "SELECT CAST(? AS SIGNED) AS id, CAST(? AS SIGNED) AS u, CAST(? AS SIGNED) AS d"
		return "UPDATE users JOIN (" + row + strings.Repeat(" UNION ALL "+row, n-1) + ") AS v ON users.id = v.id SET users.u = " +
			add("u") + ", users.d = " + add("d")
	}
	const row = "(CAST(? AS BIGINT),CAST(? AS BIGINT),CAST(? AS BIGINT))"
	return "WITH v(id,u,d) AS (VALUES " + row + strings.Repeat(","+row, n-1) + ") UPDATE users SET u = " + add("u") + ", d = " + add("d") +
		" FROM v WHERE users.id = v.id"
}

func upsertNodes(tx *gorm.DB, statNodes []model.StatNode) error {
	if len(statNodes) == 0 {
		return nil
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "node_id"}, {Name: "record_at"}},
		DoUpdates: clause.Assignments(map[string]any{
			"u": AddExcluded(tx, "stat_nodes", "u"),
			"d": AddExcluded(tx, "stat_nodes", "d"),
		}),
	}).CreateInBatches(&statNodes, dbx.BatchRows(tx, 4)).Error; err != nil {
		return fmt.Errorf("traffic: upsert stat_nodes: %w", err)
	}
	return nil
}

// Excluded returns the dialect-specific reference to the proposed insert value of col inside an upsert
// (excluded.col on SQLite/PostgreSQL, VALUES(col) on MySQL).
func Excluded(db *gorm.DB, col string) clause.Expr {
	if db.Dialector.Name() == "mysql" {
		return gorm.Expr("VALUES(" + col + ")")
	}
	return gorm.Expr("excluded." + col)
}

// AddExcluded returns a saturating sum for accumulating upserts on any supported dialect.
func AddExcluded(db *gorm.DB, table, col string) clause.Expr {
	ex := Excluded(db, col)
	old := table + "." + col
	return gorm.Expr("CASE WHEN "+old+" < 0 OR "+old+" > ? - "+ex.SQL+" THEN ? ELSE "+old+" + "+ex.SQL+" END", math.MaxInt64, math.MaxInt64)
}
