package testutil

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/db"
	"github.com/linusxiong/ggboard/internal/logx"
	"github.com/linusxiong/ggboard/internal/model"
	usersvc "github.com/linusxiong/ggboard/internal/service/user"
)

// Bulk fixtures for benchmarks: rows are inserted directly (no password hashing, no API), so tens of thousands of
// users take a second or two.

// SeedUsers inserts n available users of group gid (200 GB, expiring in a year) named "<prefix><i>@example.com" and
// returns them with their ids.
func SeedUsers(t testing.TB, a *app.App, n int, gid uint64, prefix string) []model.User {
	t.Helper()
	exp := time.Now().AddDate(1, 0, 0)
	users := make([]model.User, n)
	for i := range users {
		users[i] = model.User{
			Email: fmt.Sprintf("%s%d@example.com", prefix, i), PasswordHash: "x", UUID: uuid.NewString(), Token: usersvc.NewToken(),
			GroupID: &gid, TransferEnable: 200 << 30, U: int64(i) << 10, D: int64(i) << 14, ExpiredAt: &exp, DeviceLimit: Ptr(3),
		}
	}
	if err := db.CreateBatched(a.DB, &users).Error; err != nil {
		t.Fatalf("testutil: seed users: %v", err)
	}
	usersvc.New(a).InvalidateNodeUsers()
	return users
}

// SeedNodes inserts n visible nodes of group gid with the protocol mix of scripts/bench (vless REALITY, vmess WS,
// trojan, shadowsocks 2022, hysteria2, anytls) and returns them with their ids.
func SeedNodes(t testing.TB, a *app.App, n int, gid uint64) []model.Node {
	t.Helper()
	cities := []string{"Hong Kong", "Tokyo", "Singapore", "Los Angeles", "Taipei", "Seoul", "London", "Frankfurt", "Amsterdam", "Toronto"}
	codes := []string{"HK", "JP", "SG", "US", "TW", "KR", "GB", "DE", "NL", "CA"}
	nodes := make([]model.Node, n)
	for i := range nodes {
		host := fmt.Sprintf("n%03d.bench.example.com", i+1)
		nd := model.Node{
			Name: fmt.Sprintf("%s %02d", cities[i%len(cities)], i/len(cities)+1), GroupIDs: model.JSONSlice[uint64]{gid}, Host: host,
			Port: "443", ServerPort: 443, Tags: model.JSONSlice[string]{codes[i%len(codes)]}, Rate: 1, Show: true, Sort: i,
		}
		switch i % 6 {
		case 0:
			nd.Type = model.NodeVless
			nd.ProtocolSettings = model.JSONMap{"network": "tcp", "tls": 2, "flow": "xtls-rprx-vision", "tls_settings": map[string]any{
				"server_name": "www.example.org", "dest": "www.example.org:443", "server_port": "443", "short_id": "0123abcd",
				"public_key":  "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0",
				"private_key": "2KZ4uouMKgI8nR-LDJNP1_MHisCJOmKGj9jUjZLncVU", "fingerprint": "chrome",
			}}
		case 1:
			nd.Type = model.NodeVmess
			nd.ProtocolSettings = model.JSONMap{"network": "ws", "network_settings": map[string]any{"path": "/vmess",
				"headers": map[string]any{"Host": host}}, "tls": 1, "tls_settings": map[string]any{"server_name": host}}
		case 2:
			nd.Type = model.NodeTrojan
			nd.ProtocolSettings = model.JSONMap{"network": "tcp", "server_name": host}
		case 3:
			nd.Type = model.NodeShadowsocks
			nd.ProtocolSettings = model.JSONMap{"cipher": "2022-blake3-aes-128-gcm", "server_key": "MDEyMzQ1Njc4OWFiY2RlZg=="}
		case 4:
			nd.Type = model.NodeHysteria
			nd.ProtocolSettings = model.JSONMap{"version": 2, "up_mbps": 500, "down_mbps": 1000, "obfs": "salamander", //nolint:gosec // G101: made-up test data
				"obfs_password": "bench-obfs", "server_name": host}
		case 5:
			nd.Type = model.NodeAnyTLS
			nd.ProtocolSettings = model.JSONMap{"tls": 1, "server_name": host}
		}
		nodes[i] = nd
	}
	if err := db.CreateBatched(a.DB, &nodes).Error; err != nil {
		t.Fatalf("testutil: seed nodes: %v", err)
	}
	return nodes
}

// LogToFile makes a log like `ggboard serve` does by default: info level, logfmt, written to a file, with the ring
// buffer. Call it before building a router (the middleware keeps the logger it was built with).
func LogToFile(t testing.TB, a *app.App) {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "server.log"))
	if err != nil {
		t.Fatalf("testutil: log file: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	log, err := logx.New("info", "text", f, a.Logs)
	if err != nil {
		t.Fatalf("testutil: logger: %v", err)
	}
	a.Log = log
}
