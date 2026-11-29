package gateways

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/linusxiong/ggboard/internal/payment"
)

func TestAllRegistered(t *testing.T) {
	names := payment.Names()
	for _, want := range []string{"alipay_f2f", "btcpay", "coinbase", "epay", "epusdt", "stripe"} {
		if !slices.Contains(names, want) {
			t.Fatalf("gateway %s not registered (have %v)", want, names)
		}
		gw, _ := payment.Get(want)
		for _, f := range gw.Fields() {
			switch f.Type {
			case payment.FieldText, payment.FieldPassword, payment.FieldNumber, payment.FieldSelect, payment.FieldTextarea:
			default:
				t.Fatalf("%s.%s: bad field type %q", want, f.Key, f.Type)
			}
		}
	}
}

// The admin UI shows built-in gateways in its own language (web/src/features/admin/payments/gateways.ts
// localizeGateways): every gateway name and field needs a label and a description in each locale.
func TestFieldsTranslated(t *testing.T) {
	type text struct{ Label, Description string }
	for _, locale := range []string{"en", "zh-CN"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "i18n", locale, "admin-payments.json"))
		if err != nil {
			t.Fatal(err)
		}
		var dict struct {
			Gateways map[string]string
			Fields   map[string]map[string]text
		}
		if err := json.Unmarshal(raw, &dict); err != nil {
			t.Fatal(err)
		}
		for _, name := range payment.Names() {
			gw, _ := payment.Get(name)
			if dict.Gateways[name] == "" {
				t.Errorf("%s: no gateways.%s", locale, name)
			}
			keys := map[string]bool{}
			for _, f := range gw.Fields() {
				keys[f.Key] = true
				if tr := dict.Fields[name][f.Key]; tr.Label == "" || (f.Description != "" && tr.Description == "") {
					t.Errorf("%s: fields.%s.%s needs a label and a description", locale, name, f.Key)
				}
			}
			for k := range dict.Fields[name] {
				if !keys[k] {
					t.Errorf("%s: fields.%s.%s is not a field of the gateway", locale, name, k)
				}
			}
		}
	}
}
