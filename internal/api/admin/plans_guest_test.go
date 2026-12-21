package admin_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/linusxiong/ggboard/internal/api/admin"
	"github.com/linusxiong/ggboard/internal/api/guest"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// Every admin write to a plan is on the public list (kept in memory, plansvc.GuestCache) with the next request.
func TestPlanWritesReachThePublicList(t *testing.T) {
	a := testutil.NewTestApp(t)
	r := testutil.NewRouterWith(t, a, admin.Register, guest.Register)
	token := testutil.Login(t, a, testutil.CreateAdmin(t, a, "root@example.com"))
	g := &model.ServerGroup{Name: "Default"}
	if err := a.DB.Create(g).Error; err != nil {
		t.Fatal(err)
	}
	etag := ""
	public := func() string { // "name:monthly price" of every public plan in order
		t.Helper()
		rec := testutil.DoWithHeaders(t, r, http.MethodGet, "/api/v1/guest/plans", nil, "", map[string]string{"If-None-Match": etag})
		if rec.Code == http.StatusNotModified {
			return "not modified"
		}
		etag = rec.Header().Get("ETag")
		list, total := testutil.DecodeList[struct {
			Name   string           `json:"name"`
			Prices map[string]int64 `json:"prices"`
		}](t, rec)
		if int(total) != len(list) {
			t.Fatalf("total = %d for %d plans", total, len(list))
		}
		var names []string
		for _, p := range list {
			names = append(names, p.Name+":"+testutil.MustJSON(t, p.Prices["monthly"]))
		}
		return strings.Join(names, " ")
	}
	do := func(method, path string, body any) uint64 {
		t.Helper()
		rec := testutil.Do(t, r, method, "/api/v1/admin"+path, body, token)
		if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		if method != http.MethodPost || strings.HasSuffix(path, "/sort") {
			return 0
		}
		return testutil.Decode[commercePlan](t, rec).ID
	}
	expect := func(step, want string) {
		t.Helper()
		if got := public(); got != want {
			t.Fatalf("%s: %q, want %q", step, got, want)
		}
	}
	plan := func(name string) map[string]any {
		return map[string]any{"name": name, "group_id": g.ID, "transfer_enable": 1, "prices": map[string]int64{"monthly": 100}, "show": true, "sell": true, "renew": true}
	}

	expect("at first", "")
	expect("again", "not modified")
	one := do(http.MethodPost, "/plans", plan("one"))
	expect("create", "one:100")
	two := do(http.MethodPost, "/plans", plan("two"))
	expect("create", "one:100 two:100")
	do(http.MethodPost, "/plans/sort", map[string]any{"ids": []uint64{two, one}})
	expect("sort", "two:100 one:100")
	do(http.MethodPatch, commercePath("/plans", one), map[string]any{"prices": map[string]int64{"monthly": 250}})
	expect("price", "two:100 one:250")
	do(http.MethodPatch, commercePath("/plans", two), map[string]any{"show": false})
	expect("hide", "one:250")
	do(http.MethodPatch, commercePath("/plans", two), map[string]any{"show": true, "sell": false})
	expect("not for sale", "not modified")
	do(http.MethodPatch, commercePath("/plans", two), map[string]any{"sell": true})
	expect("for sale", "two:100 one:250")
	do(http.MethodDelete, commercePath("/plans", two), nil)
	expect("delete", "one:250")
}
