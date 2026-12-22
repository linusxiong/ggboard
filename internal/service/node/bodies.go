package nodesvc

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/sync/singleflight"

	"github.com/linusxiong/ggboard/internal/cache"
	"github.com/linusxiong/ggboard/internal/model"
	usersvc "github.com/linusxiong/ggboard/internal/service/user"
)

// pver identifies the version of P a body is rendered from. Keys are built after Resolve, so a request that
// resolved P just before an admin write (and Invalidate) would otherwise store a body rendered from the old P
// under the new cache generation, serving stale settings until CacheTTL.
func pver(p *model.Node) string { return strconv.FormatInt(p.UpdatedAt.UnixNano(), 36) }

// UniProxyConfig returns the encoded UniProxy config of r.P (cached per P and intervals; node/route writes
// invalidate it through Invalidate).
func (s *Service) UniProxyConfig(ctx context.Context, r *Resolved) (*Body, error) {
	iv := s.Intervals()
	k := s.key("uniproxy", u64(r.P.ID), pver(r.P), strconv.Itoa(iv.Push), strconv.Itoa(iv.Pull))
	lctx := context.WithoutCancel(ctx) // singleflight: the load is shared by concurrent callers, so it must not fail because the first caller went away
	return cache.GetOrLoad(s.a.Cache, k, CacheTTL, func() (*Body, error) {
		routes, err := s.Routes(lctx, r.P.RouteIDs)
		if err != nil {
			return nil, err
		}
		return NewBody(RenderUniProxyConfig(r.P, routes, iv))
	})
}

// SogaNode returns the encoded soga /node body of r.P (cached like UniProxyConfig).
func (s *Service) SogaNode(_ context.Context, r *Resolved) (*Body, error) {
	iv := s.Intervals()
	k := s.key("soga", u64(r.P.ID), pver(r.P), strconv.Itoa(iv.Push), strconv.Itoa(iv.Pull))
	return cache.GetOrLoad(s.a.Cache, k, CacheTTL, func() (*Body, error) {
		if Network(r.P) == "httpupgrade" {
			s.a.Log.Warn("soga has no httpupgrade transport; stream_type sent verbatim", "node_id", r.P.ID)
		}
		return NewBody(RenderSogaNode(r.P, iv))
	})
}

// AuditRules returns the encoded soga /audit_rules body of r.P (cached).
func (s *Service) AuditRules(ctx context.Context, r *Resolved) (*Body, error) {
	lctx := context.WithoutCancel(ctx) // singleflight: the load is shared by concurrent callers, so it must not fail because the first caller went away
	return cache.GetOrLoad(s.a.Cache, s.key("audit", u64(r.P.ID), pver(r.P)), CacheTTL, func() (*Body, error) {
		routes, err := s.Routes(lctx, r.P.RouteIDs)
		if err != nil {
			return nil, err
		}
		return NewBody(RenderAuditRules(routes))
	})
}

// WhiteList returns the encoded soga /white_list body (settings server_white_list, [] when unset).
func (s *Service) WhiteList() (*Body, error) {
	list := s.a.Settings.Strings("server_white_list")
	if list == nil {
		list = []string{}
	}
	return NewBody(list)
}

// usersBody caches an encoded user list together with the usersvc slice it was built from: usersvc returns the
// same backing array while its 60 s cache entry lives, so an identical slice means an identical body.
type usersBody struct {
	src  []usersvc.NodeUser
	body *Body
}

func sameUsers(a, b []usersvc.NodeUser) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// userBodies makes concurrent requests for one missing body wait for a single encoding. After an invalidation every
// node of a group asks for the same list at about the same time.
var userBodies singleflight.Group

// usersBody returns the encoding of users (the list of r's groups) in shape, which names everything besides the list
// that render depends on: the body, with its gzip form, is shared by every node that serves these users in this shape.
func (s *Service) usersBody(r *Resolved, shape string, users []usersvc.NodeUser, render func() any) (*Body, error) {
	groups := make([]string, len(r.Groups))
	for i, g := range r.Groups {
		groups[i] = u64(g)
	}
	k := s.key("users", shape, strings.Join(groups, ","))
	cached := func() *Body {
		if c, ok := cache.GetAs[*usersBody](s.a.Cache, k); ok && sameUsers(c.src, users) {
			return c.body
		}
		return nil
	}
	if b := cached(); b != nil {
		return b, nil
	}
	// The list is part of the flight's key: a request that already has a newer list must not get the older body.
	//gglint:ignore pointerkey -- the flight's function holds users, so the address is not reused while the key is in use
	flight := fmt.Sprintf("%p %d %s", users, len(users), k) // %p of a slice is the address of its first element
	v, err, _ := userBodies.Do(flight, func() (any, error) {
		if b := cached(); b != nil {
			return b, nil
		}
		b, err := NewBody(render())
		if err != nil {
			return nil, err
		}
		s.a.Cache.Set(k, &usersBody{src: users, body: b}, CacheTTL)
		return b, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*Body), nil
}

// AvailableUsers returns the users P serves: available users in groups(P) ∪ groups(children of P), by id.
// The slice is shared with the usersvc cache: do not mutate it.
func (s *Service) AvailableUsers(ctx context.Context, r *Resolved) ([]usersvc.NodeUser, error) {
	return usersvc.New(s.a).AvailableUsersForGroups(ctx, r.Groups)
}

// UniProxyUsers returns the encoded UniProxy /user body {"users":[{id,uuid,speed_limit,device_limit}]}.
func (s *Service) UniProxyUsers(ctx context.Context, r *Resolved) (*Body, error) {
	users, err := s.AvailableUsers(ctx, r)
	if err != nil {
		return nil, err
	}
	return s.usersBody(r, "uniproxy", users, func() any {
		return struct {
			Users []usersvc.NodeUser `json:"users"`
		}{Users: users}
	})
}

// SogaUser is one element of the soga /users array. Exactly one credential shape is filled per node type.
type SogaUser struct {
	ID          uint64 `json:"id"`
	UUID        string `json:"uuid,omitempty"`
	Username    string `json:"username,omitempty"`
	Password    string `json:"password,omitempty"`
	SpeedLimit  int    `json:"speed_limit"`
	DeviceLimit int    `json:"device_limit"`
	TCPLimit    int    `json:"tcp_limit"` // users.conn_limit
}

// sogaCredentials says how a soga user element of node p carries the credential: which of the three shapes, and the
// cipher the shadowsocks-2022 user key is derived for ("" otherwise). It is all of p that the list depends on.
func sogaCredentials(p *model.Node) (shape, cipher string) {
	switch p.Type {
	case model.NodeVmess, model.NodeVless:
		return "uuid", ""
	case model.NodeMieru:
		return "username", ""
	case model.NodeShadowsocks:
		var ss model.ShadowsocksSettings
		if err := ss.Decode(p.ProtocolSettings); err == nil && ss.Is2022() {
			return "password", ss.Cipher
		}
	}
	return "password", ""
}

// SogaUserList converts node users to the soga shape for node p (docs/NODE_PROTOCOLS.md §3.2). The credentials are
// those of model.UserCredentials; the protocol settings are decoded once instead of once per user.
func SogaUserList(p *model.Node, users []usersvc.NodeUser) []SogaUser {
	shape, cipher := sogaCredentials(p)
	out := make([]SogaUser, len(users))
	for i, nu := range users {
		su := SogaUser{ID: nu.ID, SpeedLimit: nu.SpeedLimit, DeviceLimit: nu.DeviceLimit, TCPLimit: nu.ConnLimit}
		switch {
		case shape == "uuid":
			su.UUID = nu.UUID
		case shape == "username":
			su.Username, su.Password = nu.UUID, nu.UUID
		case cipher != "":
			su.Password = model.SS2022UserKey(nu.UUID, cipher)
		default:
			su.Password = nu.UUID
		}
		out[i] = su
	}
	return out
}

// SogaUsers returns the encoded soga /users body for r.P.
func (s *Service) SogaUsers(ctx context.Context, r *Resolved) (*Body, error) {
	users, err := s.AvailableUsers(ctx, r)
	if err != nil {
		return nil, err
	}
	shape, cipher := sogaCredentials(r.P)
	return s.usersBody(r, "soga:"+shape+":"+cipher, users, func() any { return SogaUserList(r.P, users) })
}

// AliveList returns uid → alive device count for users eligible on P with device_limit > 0 and count > 0
// (UniProxy /alivelist, docs/NODE_PROTOCOLS.md §2.5). Counting follows the device_limit_mode setting.
func (s *Service) AliveList(ctx context.Context, r *Resolved) (map[string]int, error) {
	users, err := s.AvailableUsers(ctx, r)
	if err != nil {
		return nil, err
	}
	counts := s.a.Online.AliveCountsMode(s.a.Settings.Int("device_limit_mode"))
	out := map[string]int{}
	for _, u := range users {
		if u.DeviceLimit <= 0 {
			continue
		}
		if n := counts[u.ID]; n > 0 {
			out[u64(u.ID)] = n
		}
	}
	return out, nil
}
