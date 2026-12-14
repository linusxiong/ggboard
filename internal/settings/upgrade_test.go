package settings

import (
	"slices"
	"testing"

	"github.com/linusxiong/ggboard/internal/model"
)

// A site that saved telegram_events before ticket_user_reply and panel_update existed gets the events once, since a
// saved list replaces the default. A list with no events is left alone, and turning an event off later sticks.
func TestAddEvents(t *testing.T) {
	cases := []struct {
		name, saved, want string
		markers           []string // upgrades already done
	}{
		{"saved list", `["order_paid","ticket_new"]`, `["order_paid","ticket_new","ticket_user_reply","panel_update"]`, nil},
		{"already there", `["panel_update","ticket_user_reply"]`, `["panel_update","ticket_user_reply"]`, nil},
		{"no alerts chosen", `[]`, `[]`, nil},
		{"corrupt row", `not json`, `not json`, nil},
		// A site upgraded for ticket_user_reply earlier, which then turned it off: only panel_update is added.
		{"earlier upgrade done", `["order_paid"]`, `["order_paid","panel_update"]`, []string{"upgrade_ticket_user_reply_event"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := newDB(t)
			if err := db.Create(&model.Setting{Key: "telegram_events", Value: tc.saved}).Error; err != nil {
				t.Fatal(err)
			}
			for _, m := range tc.markers {
				if err := db.Create(&model.Setting{Key: m, Value: "true"}).Error; err != nil {
					t.Fatal(err)
				}
			}
			if _, err := New(db); err != nil {
				t.Fatal(err)
			}
			var row model.Setting
			if err := db.Where(&model.Setting{Key: "telegram_events"}).First(&row).Error; err != nil {
				t.Fatal(err)
			}
			if row.Value != tc.want {
				t.Fatalf("telegram_events = %q, want %q", row.Value, tc.want)
			}

			row.Value = `["order_paid"]`
			if err := db.Save(&row).Error; err != nil {
				t.Fatal(err)
			}
			s, err := New(db)
			if err != nil {
				t.Fatal(err)
			}
			if got := s.Strings("telegram_events"); !slices.Equal(got, []string{"order_paid"}) {
				t.Fatalf("second start changed telegram_events to %v", got)
			}
		})
	}
}

// A new site uses the default, which has the events; the administrator's later choice is not overridden.
func TestAddedEventsOnNewSite(t *testing.T) {
	db := newDB(t)
	s, err := New(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range addedEvents {
		if !slices.Contains(s.Strings("telegram_events"), e.event) {
			t.Fatalf("default %v lacks %s", s.Strings("telegram_events"), e.event)
		}
	}
	if err := s.Set(map[string]any{"telegram_events": []string{"order_paid"}}); err != nil {
		t.Fatal(err)
	}
	if s, err = New(db); err != nil {
		t.Fatal(err)
	}
	if got := s.Strings("telegram_events"); !slices.Equal(got, []string{"order_paid"}) {
		t.Fatalf("restart changed telegram_events to %v", got)
	}
}
