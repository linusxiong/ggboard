package nodesvc_test

import (
	"bytes"
	"encoding/json"
	"sync"
	"testing"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/model"
	nodesvc "github.com/linusxiong/ggboard/internal/service/node"
	usersvc "github.com/linusxiong/ggboard/internal/service/user"
	"github.com/linusxiong/ggboard/internal/testutil"
)

func addNode(t *testing.T, a *app.App, typ string, settings model.JSONMap, groups ...uint64) *nodesvc.Resolved {
	t.Helper()
	n := model.Node{Type: typ, Name: typ, Host: "node.example.com", Port: "443", ServerPort: 443, Rate: 1, Show: true,
		GroupIDs: model.JSONSlice[uint64](groups), ProtocolSettings: settings}
	if err := a.DB.Create(&n).Error; err != nil {
		t.Fatal(err)
	}
	r, err := nodesvc.New(a).Resolve(t.Context(), n.ID)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Nodes that serve the same users in the same shape share one encoded list; every other node has its own.
func TestUserBodiesAreSharedBetweenEqualNodes(t *testing.T) {
	a := testutil.NewTestApp(t)
	ctx, svc := t.Context(), nodesvc.New(a)
	testutil.SeedUsers(t, a, 30, 1, "g1-")
	testutil.SeedUsers(t, a, 5, 2, "g2-")
	vless := addNode(t, a, model.NodeVless, nil, 1)
	vmess := addNode(t, a, model.NodeVmess, nil, 1)
	both := addNode(t, a, model.NodeVless, nil, 1, 2)
	trojan := addNode(t, a, model.NodeTrojan, nil, 1)
	mieru := addNode(t, a, model.NodeMieru, nil, 1)
	ss := addNode(t, a, model.NodeShadowsocks, model.JSONMap{"cipher": "aes-128-gcm"}, 1)
	ss128 := addNode(t, a, model.NodeShadowsocks, model.JSONMap{"cipher": "2022-blake3-aes-128-gcm"}, 1)
	ss256 := addNode(t, a, model.NodeShadowsocks, model.JSONMap{"cipher": "2022-blake3-aes-256-gcm"}, 1)

	uni := func(r *nodesvc.Resolved) *nodesvc.Body {
		t.Helper()
		b, err := svc.UniProxyUsers(ctx, r)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	soga := func(r *nodesvc.Resolved) *nodesvc.Body {
		t.Helper()
		b, err := svc.SogaUsers(ctx, r)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if uni(vless) != uni(vmess) || uni(vless) != uni(ss256) {
		t.Error("UniProxy lists of the same group are encoded more than once")
	}
	if b := uni(both); b == uni(vless) || bytes.Count(b.JSON, []byte(`"uuid"`)) != 35 {
		t.Errorf("list of two groups: %s", b.JSON)
	}
	if soga(vless) != soga(vmess) || soga(trojan) != soga(ss) {
		t.Error("soga lists of the same shape are encoded more than once")
	}
	distinct := map[string]string{}
	for name, r := range map[string]*nodesvc.Resolved{"uuid": vless, "password": trojan, "mieru": mieru, "ss128": ss128, "ss256": ss256} {
		body := string(soga(r).JSON)
		if other := distinct[body]; other != "" {
			t.Errorf("%s and %s have the same list", name, other)
		}
		distinct[body] = name
	}

	// Whatever is shared, each element carries exactly what model.UserCredentials derives for the node.
	var users []model.User
	a.DB.Where("group_id = 1").Order("id").Find(&users)
	for _, r := range []*nodesvc.Resolved{vless, vmess, trojan, mieru, ss, ss128, ss256} {
		var got []nodesvc.SogaUser
		if err := json.Unmarshal(soga(r).JSON, &got); err != nil || len(got) != len(users) {
			t.Fatalf("%s: %d users, %v", r.P.Type, len(got), err)
		}
		for i := range users {
			c := model.UserCredentials(&users[i], r.P)
			want := nodesvc.SogaUser{ID: users[i].ID, DeviceLimit: *users[i].DeviceLimit}
			switch {
			case r.P.Type == model.NodeVless || r.P.Type == model.NodeVmess:
				want.UUID = c.UUID
			case r.P.Type == model.NodeMieru:
				want.Username, want.Password = c.MieruUser, c.MieruPass
			case c.SS2022Key != "":
				want.Password = c.SS2022Key
			default:
				want.Password = c.Password
			}
			if got[i] != want {
				t.Fatalf("%s %v: %+v, want %+v", r.P.Type, r.P.ProtocolSettings, got[i], want)
			}
		}
	}
}

// A node that asks after an invalidation never gets a list from before it, also while other nodes' requests are
// still encoding the old one.
func TestUserBodiesFollowInvalidation(t *testing.T) {
	a := testutil.NewTestApp(t)
	ctx, svc := t.Context(), nodesvc.New(a)
	users := testutil.SeedUsers(t, a, 200, 1, "ban-")
	nodes := make([]*nodesvc.Resolved, 8)
	for i := range nodes {
		nodes[i] = addNode(t, a, model.NodeVless, nil, 1)
	}
	for _, u := range users[:20] {
		var wg sync.WaitGroup
		for _, r := range nodes {
			wg.Go(func() { _, _ = svc.UniProxyUsers(ctx, r) })
		}
		if err := a.DB.Model(&model.User{}).Where("id = ?", u.ID).Update("banned", true).Error; err != nil {
			t.Fatal(err)
		}
		usersvc.New(a).InvalidateNodeUsers()
		for _, r := range nodes {
			wg.Go(func() {
				b, err := svc.UniProxyUsers(ctx, r)
				if err != nil {
					t.Error(err)
				} else if bytes.Contains(b.JSON, []byte(u.UUID)) {
					t.Errorf("user %d is banned and still in the list", u.ID)
				}
			})
		}
		wg.Wait()
	}
	b, err := svc.UniProxyUsers(ctx, nodes[0])
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(b.JSON, []byte(`"uuid"`)); n != 180 {
		t.Fatalf("%d users left", n)
	}
}
