package client

import (
	"bytes"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/linusxiong/ggboard/internal/model"
	usersvc "github.com/linusxiong/ggboard/internal/service/user"
	"github.com/linusxiong/ggboard/internal/subscription"
	"github.com/linusxiong/ggboard/internal/subscription/engine"
	"github.com/linusxiong/ggboard/internal/subscription/fixture"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// A subscription is rendered from usersvc.SubscriberColumns: every format and header must come out exactly as from
// the whole row. When this fails for a new format, add the column it reads.
func TestSubscriberColumns(t *testing.T) {
	a := testutil.NewTestApp(t, testutil.WithSettings(map[string]any{"show_info_to_server_enable": true}))
	if _, err := fixture.SeedNodes(a.DB); err != nil {
		t.Fatal(err)
	}
	plan, limit := uint64(3), 5
	u := fixture.User()
	u.PlanID, u.PasswordVersion, u.SpeedLimit, u.DeviceLimit, u.ConnLimit = &plan, 4, &limit, &limit, &limit
	u.Remarks, u.Balance, u.LastLoginIP = "remark", 100, "192.0.2.1"
	if err := a.DB.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	svc, ctx := usersvc.New(a), t.Context()
	whole, err := svc.FindByToken(ctx, u.Token)
	if err != nil {
		t.Fatal(err)
	}
	byToken, err := svc.SubscriberByToken(ctx, u.Token)
	if err != nil {
		t.Fatal(err)
	}
	byID, err := svc.SubscriberByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	render := func(u *model.User, format string) (*engine.Result, http.Header) {
		t.Helper()
		res, err := engine.Generate(ctx, a, u, engine.Request{Format: format, Host: "panel.example.com",
			SelfURL: "https://panel.example.com/s/x", Now: fixture.Now})
		if err != nil {
			t.Fatal(err)
		}
		h := http.Header{}
		SetHeaders(h, a, u, res)
		return res, h
	}
	for _, format := range subscription.FormatNames() {
		want, wantH := render(whole, format)
		for name, narrow := range map[string]*model.User{"by token": byToken, "by id": byID} {
			got, gotH := render(narrow, format)
			if !bytes.Equal(got.Body, want.Body) {
				t.Errorf("%s: the body rendered from the user %s differs", format, name)
			}
			if !maps.EqualFunc(gotH, wantH, slices.Equal) {
				t.Errorf("%s: headers %v, want %v", format, gotH, wantH)
			}
		}
	}
	// The check before the answer is sent compares two narrow reads: it still notices everything it looks at.
	if !subscriptionSnapshotCurrent(byToken, byID, u.Token, true, fixture.Now) || !subscriptionSnapshotCurrent(whole, byID, u.Token, true, fixture.Now) {
		t.Error("an unchanged user is not current")
	}
	if _, err := svc.SubscriberByToken(ctx, "missing"); err != usersvc.ErrNotFound { //nolint:errorlint // sentinel, unwrapped
		t.Errorf("unknown token: %v", err)
	}
	if _, err := svc.SubscriberByToken(ctx, ""); err != usersvc.ErrNotFound { //nolint:errorlint // sentinel, unwrapped
		t.Errorf("empty token: %v", err)
	}
}
