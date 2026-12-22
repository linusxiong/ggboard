package formats_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/subscription"
	"github.com/linusxiong/ggboard/internal/subscription/engine"
	"github.com/linusxiong/ggboard/internal/subscription/fixture"
	"github.com/linusxiong/ggboard/internal/subscription/rulesets"
)

var update = flag.Bool("update", false, "rewrite testdata/*.golden")

type goldenCase struct {
	file    string
	format  string
	profile func(c *subscription.Catalog) subscription.RuleProfile
	mutate  func(in *engine.Input)
}

func standard(c *subscription.Catalog) subscription.RuleProfile {
	return rulesets.DefaultProfile(c, rulesets.Defaults{Template: "standard", Source: "blackmatrix7"})
}

func withTemplate(id, source, mirror, dns string) func(c *subscription.Catalog) subscription.RuleProfile {
	return func(c *subscription.Catalog) subscription.RuleProfile {
		p := rulesets.DefaultProfile(c, rulesets.Defaults{Template: id, Source: source})
		p.Mirror, p.DNS = mirror, dns
		return p
	}
}

func userAgent(ua string) func(in *engine.Input) {
	return func(in *engine.Input) { in.UserAgent = ua }
}

// input builds the render input of the fixture user and nodes (info nodes first, like Generate).
func input(t testing.TB, profile subscription.RuleProfile, c *subscription.Catalog) engine.Input {
	t.Helper()
	u := fixture.User()
	proxies := subscription.InfoProxies(u, "zh-CN", fixture.Now, time.UTC)
	nodes := map[uint64]*model.Node{}
	for _, n := range fixture.Nodes() {
		eff := n
		if n.Parent != nil {
			eff = n.Parent
		}
		p, err := subscription.BuildProxy(n, eff, u)
		if err != nil {
			t.Fatalf("node %d: %v", n.ID, err)
		}
		p.Name = subscription.DisplayName(p.Name, false)
		proxies = append(proxies, p)
		nodes[n.ID] = n
	}
	return engine.Input{
		User: u, Proxies: proxies, Nodes: nodes, Profile: profile, Catalog: c,
		Defaults: rulesets.Defaults{Template: "standard", Source: "blackmatrix7"},
		AppName:  "GG Bond", Locale: "zh-CN", SelfURL: "https://panel.example.com/api/v1/client/subscribe?token=" + fixture.UserToken,
		Host: "panel.example.com", UpdateHours: 24, Now: fixture.Now, Location: time.UTC,
	}
}

func TestGolden(t *testing.T) {
	c := rulesets.Builtin()
	cases := []goldenCase{
		{file: "clash-meta.yaml", format: subscription.FormatClashMeta, profile: standard},
		{file: "clash-meta-full-mirror-fakeip.yaml", format: subscription.FormatClashMeta, profile: withTemplate("full", "loyalsoldier", "ghfast", subscription.DNSFakeIP)},
		{file: "clash-meta-none.yaml", format: subscription.FormatClashMeta, profile: withTemplate("none", "blackmatrix7", "", subscription.DNSNone)},
		{file: "stash.yaml", format: subscription.FormatStash, profile: standard},
		{file: "clash.yaml", format: subscription.FormatClash, profile: standard},
		{file: "singbox.json", format: subscription.FormatSingbox, profile: standard},
		{file: "singbox-full-mirror-fakeip.json", format: subscription.FormatSingbox, profile: withTemplate("full", "sagernet", "ghfast", subscription.DNSFakeIP)},
		{file: "singbox-1.14.json", format: subscription.FormatSingbox, profile: standard, mutate: userAgent("SFA (sing-box 1.14.4; language zh_CN)")},
		{file: "singbox-1.14-full-mirror-fakeip.json", format: subscription.FormatSingbox, profile: withTemplate("full", "sagernet", "ghfast", subscription.DNSFakeIP),
			mutate: userAgent("SFI (sing-box 1.14.4; language en_US)")},
		{file: "surge.conf", format: subscription.FormatSurge, profile: standard},
		{file: "surge-list.conf", format: subscription.FormatSurge, profile: standard, mutate: func(in *engine.Input) { in.ListOnly = true }},
		{file: "surfboard.conf", format: subscription.FormatSurfboard, profile: withTemplate("minimal", "acl4ssr", "", subscription.DNSDefault)},
		{file: "quantumultx.conf", format: subscription.FormatQuantumultX, profile: standard},
		{file: "quantumultx-list.conf", format: subscription.FormatQuantumultX, profile: standard, mutate: func(in *engine.Input) { in.ListOnly = true }},
		{file: "loon.conf", format: subscription.FormatLoon, profile: standard},
		{file: "shadowrocket.txt", format: subscription.FormatShadowrocket, profile: standard},
		{file: "v2ray.txt", format: subscription.FormatV2ray, profile: standard},
		{file: "ssr.txt", format: subscription.FormatSSR, profile: standard},
		{file: "v2ray-nodeops.txt", format: subscription.FormatV2ray, profile: standard, mutate: func(in *engine.Input) {
			in.Proxies = subscription.ApplyNodeOps(in.Proxies, subscription.NodeOps{
				Regions: []string{"HK", "JP", "US"}, Exclude: []string{"Relay"}, Emoji: subscription.EmojiAdd,
				Rename: []subscription.RenameRule{{Match: "(?i)hysteria2?", Replace: "HY"}, {Match: `^(\S+) (\S+) `, Replace: "${1} ${2} · "}},
				Sort:   subscription.SortRegion, Dedupe: true, Suffix: " ✈",
			}.Normalized())
		}},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			f, ok := subscription.GetFormat(tc.format)
			if !ok {
				t.Fatalf("format %s not registered", tc.format)
			}
			in := input(t, tc.profile(c), c)
			if tc.mutate != nil {
				tc.mutate(&in)
			}
			res, err := engine.Render(f, in)
			if err != nil {
				t.Fatal(err)
			}
			validate(t, tc.format, res.Body)
			readable := res.Body
			if isBase64Format(tc.format) {
				readable = decodeB64(t, res.Body)
			}
			path := filepath.Join("testdata", tc.file+".golden")
			if *update {
				if err := os.WriteFile(path, readable, 0o600); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run go test ./internal/subscription/formats -update)", err)
			}
			if !bytes.Equal(readable, want) {
				t.Errorf("%s differs from golden file; diff:\n%s", tc.file, diff(string(want), string(readable)))
			}
		})
	}
}

func isBase64Format(f string) bool {
	return f == subscription.FormatV2ray || f == subscription.FormatShadowrocket || f == subscription.FormatSSR
}

func decodeB64(t *testing.T, b []byte) []byte {
	t.Helper()
	out, err := base64.StdEncoding.DecodeString(string(b))
	if err != nil {
		t.Fatalf("body is not base64: %v", err)
	}
	return out
}

// validate parses the body with a real parser for its format.
func validate(t *testing.T, format string, body []byte) {
	t.Helper()
	switch format {
	case subscription.FormatClashMeta, subscription.FormatStash, subscription.FormatClash:
		var doc struct {
			Proxies []map[string]any `yaml:"proxies"`
			Groups  []struct {
				Name    string   `yaml:"name"`
				Proxies []string `yaml:"proxies"`
			} `yaml:"proxy-groups"`
			Providers map[string]map[string]any `yaml:"rule-providers"`
			Rules     []string                  `yaml:"rules"`
		}
		if err := yaml.Unmarshal(body, &doc); err != nil {
			t.Fatalf("invalid YAML: %v\n%s", err, body)
		}
		names := map[string]bool{"DIRECT": true, "REJECT": true}
		for _, p := range doc.Proxies {
			n, _ := p["name"].(string)
			if names[n] {
				t.Fatalf("duplicate proxy name %q", n)
			}
			names[n] = true
			if p["type"] == "ss" {
				cipher, _ := p["cipher"].(string)
				password, _ := p["password"].(string)
				checkSS2022Password(t, n, cipher, password)
			}
		}
		for _, g := range doc.Groups {
			names[g.Name] = true
		}
		for _, g := range doc.Groups {
			if len(g.Proxies) == 0 {
				t.Fatalf("group %s is empty", g.Name)
			}
			for _, m := range g.Proxies {
				if !names[m] {
					t.Fatalf("group %s references unknown %q", g.Name, m)
				}
			}
		}
		for _, r := range doc.Rules {
			parts := strings.Split(r, ",")
			if parts[0] == "RULE-SET" && doc.Providers[parts[1]] == nil {
				t.Fatalf("rule %q references a missing provider", r)
			}
			target := parts[len(parts)-1]
			if target == "no-resolve" {
				target = parts[len(parts)-2]
			}
			if !names[target] {
				t.Fatalf("rule %q targets unknown policy", r)
			}
		}
		if len(doc.Rules) == 0 || !strings.HasPrefix(doc.Rules[len(doc.Rules)-1], "MATCH,") {
			t.Fatal("rules must end with MATCH")
		}
	case subscription.FormatSingbox:
		var doc struct {
			Outbounds []struct {
				Type      string   `json:"type"`
				Tag       string   `json:"tag"`
				Outbounds []string `json:"outbounds"`
				Method    string   `json:"method"`
				Password  string   `json:"password"`
			} `json:"outbounds"`
			Route struct {
				Rules []struct {
					RuleSet  []string `json:"rule_set"`
					Outbound string   `json:"outbound"`
				} `json:"rules"`
				RuleSet []struct {
					Tag            string `json:"tag"`
					DownloadDetour string `json:"download_detour"`
				} `json:"rule_set"`
				Final             string `json:"final"`
				DefaultHTTPClient string `json:"default_http_client"`
			} `json:"route"`
			HTTPClients []struct {
				Tag    string `json:"tag"`
				Detour string `json:"detour"`
			} `json:"http_clients"`
		}
		dec := json.NewDecoder(bytes.NewReader(body))
		if err := dec.Decode(&doc); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		tags, direct := map[string]bool{}, map[string]bool{}
		for _, o := range doc.Outbounds {
			if tags[o.Tag] {
				t.Fatalf("duplicate outbound tag %q", o.Tag)
			}
			tags[o.Tag] = true
			direct[o.Tag] = o.Type == "direct"
			if o.Type == "shadowsocks" {
				checkSS2022Password(t, o.Tag, o.Method, o.Password)
			}
		}
		// sing-box >= 1.14 form: explicit clients (no implicit default), no download_detour; older form: download_detour only.
		clients := map[string]bool{}
		for _, c := range doc.HTTPClients {
			if c.Tag == "" || clients[c.Tag] {
				t.Fatalf("http client tag %q empty or duplicate", c.Tag)
			}
			clients[c.Tag] = true
			if c.Detour != "" && (!tags[c.Detour] || direct[c.Detour]) { // sing-box: "detour to an empty direct outbound makes no sense"
				t.Fatalf("http client %s detours to %q", c.Tag, c.Detour)
			}
		}
		if (len(clients) > 0) != (doc.Route.DefaultHTTPClient != "") || doc.Route.DefaultHTTPClient != "" && !clients[doc.Route.DefaultHTTPClient] {
			t.Fatalf("default_http_client %q with %d http clients", doc.Route.DefaultHTTPClient, len(clients))
		}
		for _, s := range doc.Route.RuleSet {
			if len(clients) > 0 && s.DownloadDetour != "" || len(clients) == 0 && !tags[s.DownloadDetour] {
				t.Fatalf("rule set %s: download_detour %q with %d http clients", s.Tag, s.DownloadDetour, len(clients))
			}
		}
		for _, o := range doc.Outbounds {
			for _, m := range o.Outbounds {
				if !tags[m] {
					t.Fatalf("%s references unknown outbound %q", o.Tag, m)
				}
			}
		}
		sets := map[string]bool{}
		for _, s := range doc.Route.RuleSet {
			sets[s.Tag] = true
		}
		for _, r := range doc.Route.Rules {
			for _, s := range r.RuleSet {
				if !sets[s] {
					t.Fatalf("rule references missing rule_set %q", s)
				}
			}
			if r.Outbound != "" && !tags[r.Outbound] {
				t.Fatalf("rule targets unknown outbound %q", r.Outbound)
			}
		}
		if !tags[doc.Route.Final] {
			t.Fatalf("final %q is not an outbound", doc.Route.Final)
		}
	case subscription.FormatQuantumultX:
		policies := map[string]bool{"direct": true, "reject": true}
		var targets []string
		for _, line := range strings.Split(string(body), "\n") {
			kv := map[string]string{}
			for _, field := range strings.Split(line, ", ") {
				k, v, _ := strings.Cut(field, "=")
				kv[k] = v
			}
			if strings.HasPrefix(line, "shadowsocks=") {
				checkSS2022Password(t, line, kv["method"], kv["password"])
			}
			for _, kind := range []string{"static", "available", "round-robin", "url-latency-benchmark"} {
				name := kv[kind]
				if name == "" {
					continue
				}
				if strings.EqualFold(name, "proxy") {
					t.Fatalf("group %q collides with the built-in proxy policy", name)
				}
				if members := strings.Count(line, ", ") - strings.Count(line, "check-interval=") - strings.Count(line, "tolerance="); kind != "static" && members < 2 {
					t.Fatalf("%s needs two candidates: %s", kind, line)
				}
				policies[name] = true
			}
			if v := kv["force-policy"]; v != "" {
				targets = append(targets, v)
			}
			if rest, ok := strings.CutPrefix(line, "final, "); ok {
				targets = append(targets, rest)
			}
		}
		for _, target := range targets {
			if !policies[target] {
				t.Fatalf("policy %q is not defined", target)
			}
		}
	case subscription.FormatV2ray, subscription.FormatShadowrocket, subscription.FormatSSR:
		for _, line := range strings.Split(strings.TrimSpace(string(decodeB64(t, body))), "\n") {
			if strings.HasPrefix(line, "vmess://") {
				var v map[string]string
				raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "vmess://"))
				if err != nil || json.Unmarshal(raw, &v) != nil || v["id"] != fixture.UserUUID {
					t.Fatalf("bad vmess link %q", line)
				}
			}
			if rest, ok := strings.CutPrefix(line, "ss://"); ok {
				userinfo, _, _ := strings.Cut(rest, "@")
				raw, err := base64.RawURLEncoding.DecodeString(userinfo)
				method, password, found := strings.Cut(string(raw), ":")
				if err != nil || !found {
					t.Fatalf("bad ss link %q", line)
				}
				checkSS2022Password(t, line, method, password)
			}
		}
	}
}

// checkSS2022Password applies the shadowsocks-2022 key rules of sing-shadowsocks, which sing-box, mihomo and Xray
// enforce when they load a config: every ":"-separated PSK is base64 of the cipher's key size, and only the AES
// ciphers take more than one (EIH, SIP022). One ChaCha outbound with two keys makes sing-box and mihomo reject the
// whole config (docs/SUBSCRIPTION.md "Shadowsocks 2022 passwords").
func checkSS2022Password(t *testing.T, name, cipher, password string) {
	t.Helper()
	size := map[string]int{"2022-blake3-aes-128-gcm": 16, "2022-blake3-aes-256-gcm": 32, "2022-blake3-chacha20-poly1305": 32}[cipher]
	if size == 0 {
		return
	}
	keys := strings.Split(password, ":")
	if len(keys) > 1 && !strings.Contains(cipher, "-aes-") {
		t.Fatalf("%s: %s has no EIH, password %q has %d keys", name, cipher, password, len(keys))
	}
	for _, k := range keys {
		if b, err := base64.StdEncoding.DecodeString(k); err != nil || len(b) != size {
			t.Fatalf("%s: %s key %q is not base64 of %d bytes", name, cipher, k, size)
		}
	}
}

// A health-checked group needs two candidates in Quantumult X, so one server makes it static (as subconverter does).
func TestQuantumultXOneServerGroup(t *testing.T) {
	c := rulesets.Builtin()
	f, _ := subscription.GetFormat(subscription.FormatQuantumultX)
	in := input(t, standard(c), c)
	var one []subscription.Proxy
	for _, p := range in.Proxies {
		if !p.Info && p.NodeID == 1 {
			one = append(one, p)
		}
	}
	in.Proxies = one
	res, err := engine.Render(f, in)
	if err != nil {
		t.Fatal(err)
	}
	body := string(res.Body)
	if !strings.Contains(body, "static=auto, ") || strings.Contains(body, "url-latency-benchmark=") || strings.Contains(body, "check-interval=") {
		t.Fatalf("auto group:\n%s", body)
	}
}

// Surfboard reads the AES 2022 ciphers from 2.26.0 and the two-key password subscriptions use from 2.28.1
// (official changelog), so only a User-Agent that proves 2.28.1 gets those nodes.
func TestSurfboardSS2022ByVersion(t *testing.T) {
	c := rulesets.Builtin()
	f, _ := subscription.GetFormat(subscription.FormatSurfboard)
	cases := []struct {
		ua   string
		want bool
	}{
		{"Surfboard Profile Fetcher/2.28.1 (Build 300) Dalvik/2.1.0 (Linux; U; Android 14)", true},
		{"Surfboard Profile Fetcher/2.34.4 (Build 310) Dalvik/2.1.0 (Linux; U; Android 14)", true},
		{"Surfboard/3.0", true},
		{"Surfboard Profile Fetcher/2.28.0 (Build 299) Dalvik/2.1.0", false}, // no two-key password yet
		{"Surfboard Profile Fetcher/2.26.0 (Build 280) Dalvik/2.1.0", false},
		{"Surfboard Profile Fetcher/2.23.4 (Build 245) Dalvik/2.1.0 (Linux; U; Android 12;", false},
		{"Mozilla/5.0", false}, // flag=surfboard without a version
		{"", false},
	}
	for _, tc := range cases {
		in := input(t, standard(c), c)
		in.UserAgent = tc.ua
		res, err := engine.Render(f, in)
		if err != nil {
			t.Fatalf("%q: %v", tc.ua, err)
		}
		body := string(res.Body)
		if got := strings.Contains(body, "encrypt-method=2022-blake3-aes-128-gcm"); got != tc.want {
			t.Errorf("%q: AES 2022 node rendered = %v, want %v", tc.ua, got, tc.want)
		}
		if strings.Contains(body, "2022-blake3-chacha20-poly1305") {
			t.Errorf("%q: Surfboard has no ChaCha 2022", tc.ua)
		}
	}
}

// diff returns the first differing lines (enough to locate a regression).
func diff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if a != b {
			return "line " + strconv.Itoa(i+1) + ":\n- " + a + "\n+ " + b
		}
	}
	return ""
}

// TestSupportMatrix pins which fixture nodes each format renders (see docs/SUBSCRIPTION.md for the reasons:
// classic Clash has no 2022 ciphers, sing-box no xhttp/ssr/mieru, Surge no VLESS, mihomo no AnyTLS+REALITY, ...).
func TestSupportMatrix(t *testing.T) {
	want := map[string]string{
		subscription.FormatClash:        "1 2 7 10 11 12 13 22 23",
		subscription.FormatClashMeta:    "1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 20 21 22 23 24 25",
		subscription.FormatLoon:         "1 2 3 5 7 8 10 11 12 15 16 18 19 21 22 23",
		subscription.FormatQuantumultX:  "1 2 3 5 7 8 10 11 12 18 19 21 22 23",
		subscription.FormatShadowrocket: "1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 21 22 23 24 25",
		subscription.FormatSingbox:      "1 2 3 5 6 7 8 9 11 12 13 14 15 16 17 18 19 21 22 24 25",
		subscription.FormatSSR:          "10 22",
		subscription.FormatStash:        "1 2 3 4 5 6 7 8 10 11 12 13 14 15 16 17 21 22 23 25",
		subscription.FormatSurfboard:    "1 2 7 11 12 22",
		subscription.FormatSurge:        "1 2 7 8 11 12 15 16 17 18 22",
		subscription.FormatV2ray:        "1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25",
	}
	c := rulesets.Builtin()
	in := input(t, standard(c), c)
	for name, ids := range want {
		f, ok := subscription.GetFormat(name)
		if !ok {
			t.Fatalf("%s not registered", name)
		}
		pf, _ := f.(subscription.ProxyFilter)
		var got []string
		for i := range in.Proxies {
			p := &in.Proxies[i]
			if !p.Info && f.Supports(p.Type) && (pf == nil || pf.SupportsProxy(p)) {
				got = append(got, strconv.FormatUint(p.NodeID, 10))
			}
		}
		if strings.Join(got, " ") != ids {
			t.Errorf("%s renders %v, want %s", name, got, ids)
		}
	}
	for _, name := range subscription.FormatNames() {
		if _, ok := want[name]; !ok && !strings.HasPrefix(name, "zzz") {
			t.Errorf("format %s has no support matrix entry", name)
		}
	}
}

// TestFinalPolicies covers REJECT as the final policy (sing-box has no reject outbound: a reject action is
// appended) and DIRECT finals.
func TestFinalPolicies(t *testing.T) {
	c := rulesets.Builtin()
	for _, final := range []string{"REJECT", "DIRECT"} {
		p := standard(c)
		p.Final = final
		in := input(t, p, c)
		sb, _ := subscription.GetFormat(subscription.FormatSingbox)
		res, err := engine.Render(sb, in)
		if err != nil {
			t.Fatal(err)
		}
		validate(t, subscription.FormatSingbox, res.Body)
		if final == "REJECT" && !strings.Contains(string(res.Body), `"action": "reject"`+"\n      }\n    ],\n    \"rule_set\"") {
			t.Fatalf("missing trailing reject action:\n%s", res.Body)
		}
		cm, _ := subscription.GetFormat(subscription.FormatClashMeta)
		if res, err = engine.Render(cm, in); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(res.Body), "  - MATCH,"+final+"\n") {
			t.Fatal("clash final")
		}
	}
}

// TestInfoOnly renders info nodes only (what Generate does for expired users) in every format.
func TestInfoOnly(t *testing.T) {
	c := rulesets.Builtin()
	in := input(t, standard(c), c)
	var info []subscription.Proxy
	for _, p := range in.Proxies {
		if p.Info {
			info = append(info, p)
		}
	}
	in.Proxies = info
	for _, name := range subscription.FormatNames() {
		f, _ := subscription.GetFormat(name)
		if strings.HasPrefix(name, "zzz") {
			continue
		}
		res, err := engine.Render(f, in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		validate(t, name, res.Body)
		if len(res.Body) == 0 {
			t.Fatalf("%s: empty body", name)
		}
	}
	in.Proxies = nil
	for _, name := range []string{subscription.FormatClashMeta, subscription.FormatSingbox} {
		f, _ := subscription.GetFormat(name)
		res, err := engine.Render(f, in)
		if err != nil {
			t.Fatal(err)
		}
		validate(t, name, res.Body)
	}
}

func BenchmarkRender(b *testing.B) {
	c := rulesets.Builtin()
	in := input(b, standard(c), c)
	for _, name := range []string{subscription.FormatClashMeta, subscription.FormatSingbox, subscription.FormatSurge, subscription.FormatV2ray} {
		f, _ := subscription.GetFormat(name)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := engine.Render(f, in); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// A REALITY node marked support_x25519mlkem768 tells mihomo to offer the post-quantum key share (reality-opts and
// the share link); Stash has no such option, and nodes without the mark are unchanged.
func TestRealityX25519MLKEM768(t *testing.T) {
	c := rulesets.Builtin()
	render := func(format string, pq bool) string {
		t.Helper()
		in := input(t, standard(c), c)
		for i := range in.Proxies {
			if p := &in.Proxies[i]; p.NodeID == 3 {
				p.Vless.TLSSettings.SupportX25519MLKEM768 = pq
			}
		}
		f, _ := subscription.GetFormat(format)
		res, err := engine.Render(f, in)
		if err != nil {
			t.Fatal(err)
		}
		validate(t, format, res.Body)
		if isBase64Format(format) {
			return string(decodeB64(t, res.Body))
		}
		return string(res.Body)
	}
	const key = "support-x25519mlkem768"
	for _, format := range []string{subscription.FormatClashMeta, subscription.FormatV2ray} {
		if strings.Contains(render(format, false), key) {
			t.Errorf("%s: %s without the node option", format, key)
		}
	}
	meta := render(subscription.FormatClashMeta, true)
	if !strings.Contains(meta, "reality-opts: {public-key: PUBLIC_KEY_BASE64URL, short-id: 0123abcd, "+key+": true}") &&
		!strings.Contains(meta, key+": true") {
		t.Errorf("clash-meta lacks %s:\n%s", key, meta)
	}
	if strings.Count(meta, key) != 1 {
		t.Errorf("clash-meta: %s on %d proxies, want only node 3", key, strings.Count(meta, key))
	}
	if strings.Contains(render(subscription.FormatStash, true), key) {
		t.Error("stash got " + key)
	}
	var link string
	for line := range strings.SplitSeq(render(subscription.FormatV2ray, true), "\n") {
		if strings.HasPrefix(line, "vless://") && strings.HasSuffix(line, "US%20VLESS%20Reality") { // node 3, not its relay
			link = line
		}
	}
	if !strings.Contains(link, key+"=true") {
		t.Errorf("vless link = %q", link)
	}
}
