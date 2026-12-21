package settings

// Type is the value type of a setting.
type Type string

// Setting value types.
const (
	TypeString  Type = "string"
	TypeInt     Type = "int"
	TypeBool    Type = "bool"
	TypeStrings Type = "strings" // []string
	TypeJSON    Type = "json"    // arbitrary JSON document
)

// Def describes one setting key.
type Def struct {
	Key     string   `json:"key"`
	Group   string   `json:"group"`
	Type    Type     `json:"type"`
	Default any      `json:"default"`
	Secret  bool     `json:"secret,omitempty"`  // returned to admins only, masked in logs
	Hidden  bool     `json:"hidden,omitempty"`  // managed by a dedicated endpoint; not in AllGrouped
	Options []string `json:"options,omitempty"` // allowed values for strings
	Min     *int     `json:"min,omitempty"`     // inclusive bounds for ints
	Max     *int     `json:"max,omitempty"`
	MinLen  *int     `json:"min_len,omitempty"` // minimum length of a non-empty string
	URL     bool     `json:"url,omitempty"`     // a non-empty string must be an http(s) URL
	Email   bool     `json:"email,omitempty"`   // a non-empty string must be a bare e-mail address

	Image      bool `json:"image,omitempty"`       // a non-empty string must be an http(s) URL or the path of an uploaded image
	MaxLen     *int `json:"max_len,omitempty"`     // maximum length of a string in characters
	SingleLine bool `json:"single_line,omitempty"` // a string without line breaks
	Unique     bool `json:"unique,omitempty"`      // repeated elements of a strings setting are dropped

	// check validates a JSON setting that has a schema and returns its typed value (appearance.go).
	check func(any) (any, error)
}

// Group is the admin-UI metadata of a settings group.
type Group struct {
	Name string `json:"name"`
	Keys []Def  `json:"keys"`
}

func ip(v int) *int { return &v }

func s(group, key, def string, opts ...string) Def {
	return Def{Key: key, Group: group, Type: TypeString, Default: def, Options: opts}
}
func secret(group, key string) Def {
	return Def{Key: key, Group: group, Type: TypeString, Default: "", Secret: true}
}
func withMinLen(d Def, n int) Def { d.MinLen = ip(n); return d }

// withURL requires a non-empty string to be an absolute http(s) URL without credentials.
func withURL(d Def) Def { d.URL = true; return d }

// withEmail requires a non-empty string to be a bare e-mail address (no display name).
func withEmail(d Def) Def { d.Email = true; return d }

// withImage requires a non-empty string to be an image value: an http(s) URL or the path of an uploaded image.
func withImage(d Def) Def { d.Image = true; return d }

// withLine requires a string of one line with at most n characters; it is trimmed.
func withLine(d Def, n int) Def { d.MaxLen, d.SingleLine = ip(n), true; return d }

// withOptions restricts every element of a strings setting to opts.
func withOptions(d Def, opts ...string) Def { d.Options = opts; return d }

func i(group, key string, def, min, max int) Def {
	return Def{Key: key, Group: group, Type: TypeInt, Default: def, Min: ip(min), Max: ip(max)}
}
func b(group, key string, def bool) Def {
	return Def{Key: key, Group: group, Type: TypeBool, Default: def}
}
func ss(group, key string, def ...string) Def {
	if def == nil {
		def = []string{}
	}
	return Def{Key: key, Group: group, Type: TypeStrings, Default: def}
}

const maxInt = 1<<31 - 1

// Group names in display order.
const (
	GroupSite       = "site"
	GroupAppearance = "appearance"
	GroupRegister   = "register"
	GroupSubscribe  = "subscribe"
	GroupOrder      = "order"
	GroupInvite     = "invite"
	GroupServer     = "server"
	GroupEmail      = "email"
	GroupApp        = "app"
	GroupSecurity   = "security"
	GroupTelegram   = "telegram"
)

// defs is the authoritative list of settings keys (docs/API.md "Settings keys").
var defs = []Def{
	s(GroupSite, "app_name", "GG Bond"),
	s(GroupSite, "app_description", ""),
	withURL(s(GroupSite, "app_url", "")),
	withURL(s(GroupSite, "tos_url", "")),
	s(GroupSite, "currency", "CNY"),
	s(GroupSite, "currency_symbol", "¥"),
	s(GroupSite, "default_locale", "zh-CN", "zh-CN", "en"),
	b(GroupSite, "show_info_to_user", true),
	// Panel updates (internal/service/update): a daily anonymous request for the latest release on GitHub; the
	// result (and the last version announced with panel_update) is kept in the hidden update_state.
	b(GroupSite, "update_check", true),
	{Key: "update_state", Group: GroupSite, Type: TypeJSON, Default: map[string]any{}, Hidden: true},

	// Look of the site and content of the landing page (docs/BRANDING.md; appearance.go).
	withImage(s(GroupAppearance, "logo", "")),
	withImage(s(GroupAppearance, "logo_dark", "")),
	s(GroupAppearance, "logo_display", LogoIconText, LogoIconText, LogoImage),
	withImage(s(GroupAppearance, "favicon", "")),
	s(GroupAppearance, "brand_accent", DefaultAccent, "blue", "indigo", "purple", "pink", "red", "orange", "green", "teal", "graphite"),
	s(GroupAppearance, "landing_hero_effect", "network", "network", "particles", "aurora", "none"),
	{Key: "landing_sections", Group: GroupAppearance, Type: TypeStrings, Default: landingSections, Options: landingSections, Unique: true},
	{Key: "landing_content", Group: GroupAppearance, Type: TypeJSON, Default: LandingContent{}, check: checkLandingContent},
	withLine(s(GroupAppearance, "footer_text", ""), 300),
	{Key: "footer_links", Group: GroupAppearance, Type: TypeJSON, Default: []FooterLink{}, check: checkFooterLinks},
	b(GroupAppearance, "show_powered_by", true),

	b(GroupRegister, "stop_register", false),
	b(GroupRegister, "email_verify", false),
	b(GroupRegister, "email_whitelist_enable", false),
	ss(GroupRegister, "email_whitelist_suffix"),
	b(GroupRegister, "invite_force", false),
	b(GroupRegister, "register_limit_by_ip_enable", false),
	i(GroupRegister, "register_limit_count", 3, 1, maxInt),
	i(GroupRegister, "register_limit_expire", 60, 1, maxInt),
	b(GroupRegister, "password_limit_enable", true),
	i(GroupRegister, "password_limit_count", 5, 1, maxInt),
	i(GroupRegister, "password_limit_expire", 60, 1, maxInt),
	i(GroupRegister, "try_out_plan_id", 0, 0, maxInt),
	i(GroupRegister, "try_out_hour", 0, 0, maxInt),
	s(GroupRegister, "captcha_provider", "none", "none", "turnstile", "recaptcha", "hcaptcha"),
	s(GroupRegister, "captcha_site_key", ""),
	secret(GroupRegister, "captcha_secret"),

	ss(GroupSubscribe, "subscribe_url"),
	b(GroupSubscribe, "plan_change_enable", true),
	i(GroupSubscribe, "reset_traffic_method", 0, 0, 4),
	b(GroupSubscribe, "surplus_enable", true),
	b(GroupSubscribe, "show_info_to_server_enable", true),
	b(GroupSubscribe, "show_protocol_to_server_enable", false),
	b(GroupSubscribe, "default_remind_expire", true),
	b(GroupSubscribe, "default_remind_traffic", true),
	s(GroupSubscribe, "ruleset_default_template", "standard"),
	s(GroupSubscribe, "ruleset_default_source", "blackmatrix7"),
	s(GroupSubscribe, "ruleset_mirror", ""),
	i(GroupSubscribe, "subscribe_update_interval", 24, 1, 720),
	b(GroupSubscribe, "allow_user_rule_profile", true),
	// Subscription leak protection (internal/subscription/guard): age-encrypted subscriptions, and alerts (or
	// a token rotation) when one token is fetched from more than subscribe_leak_max_ips distinct IPs
	// (IPv6 /64) within 24 hours (0 = off).
	b(GroupSubscribe, "subscribe_age_optional", true),
	b(GroupSubscribe, "subscribe_age_strict", false),
	i(GroupSubscribe, "subscribe_leak_max_ips", 0, 0, 1000),
	s(GroupSubscribe, "subscribe_leak_action", "notify", "notify", "rotate"),
	{Key: "rulesets_custom", Group: GroupSubscribe, Type: TypeJSON, Default: map[string]any{}, Hidden: true},

	i(GroupOrder, "order_timeout_minutes", 30, 1, 10080),

	i(GroupInvite, "invite_commission", 10, 0, 100),
	i(GroupInvite, "invite_gen_limit", 5, 0, maxInt),
	b(GroupInvite, "invite_never_expire", true),
	b(GroupInvite, "commission_first_time_enable", true),
	b(GroupInvite, "commission_auto_check_enable", true),
	i(GroupInvite, "commission_withdraw_limit", 100, 0, maxInt),
	ss(GroupInvite, "commission_withdraw_method", "USDT", "Alipay"),
	b(GroupInvite, "withdraw_close_enable", false),
	b(GroupInvite, "commission_distribution_enable", false),
	i(GroupInvite, "commission_distribution_l1", 0, 0, 100),
	i(GroupInvite, "commission_distribution_l2", 0, 0, 100),
	i(GroupInvite, "commission_distribution_l3", 0, 0, 100),

	// Shared by every node backend; Xboard also requires 16 characters (nodes are not rate limited).
	withMinLen(secret(GroupServer, "server_token"), 16),
	i(GroupServer, "server_pull_interval", 60, 10, 86400),
	i(GroupServer, "server_push_interval", 60, 10, 86400),
	ss(GroupServer, "server_white_list"),
	i(GroupServer, "device_limit_mode", 0, 0, 1),

	s(GroupEmail, "email_driver", "log", "log", "smtp", "resend"),
	s(GroupEmail, "email_host", ""),
	i(GroupEmail, "email_port", 465, 1, 65535),
	s(GroupEmail, "email_encryption", "ssl", "ssl", "tls", "none"),
	s(GroupEmail, "email_username", ""),
	secret(GroupEmail, "email_password"),
	s(GroupEmail, "email_from_address", ""),
	s(GroupEmail, "email_from_name", ""),
	s(GroupEmail, "email_template", "default"),
	b(GroupEmail, "remind_mail_enable", true),
	// Resend (internal/mail/resend): the API key sends mail with email_driver "resend" and reads received mail.
	// Tickets by e-mail: mail to email_ticket_address (an address on a Resend receiving domain) opens a ticket, and
	// ticket mail carries a signed reply address (local+t<id>-<sig>@domain) whose replies join the ticket. Resend
	// delivers received mail to POST /guest/mail/resend/webhook, signed with resend_webhook_secret (whsec_...).
	secret(GroupEmail, "resend_api_key"),
	b(GroupEmail, "email_ticket_enable", false),
	withEmail(s(GroupEmail, "email_ticket_address", "")),
	secret(GroupEmail, "resend_webhook_secret"),

	withURL(s(GroupApp, "windows_download_url", "")),
	s(GroupApp, "windows_version", ""),
	withURL(s(GroupApp, "macos_download_url", "")),
	s(GroupApp, "macos_version", ""),
	withURL(s(GroupApp, "android_download_url", "")),
	s(GroupApp, "android_version", ""),
	withURL(s(GroupApp, "ios_download_url", "")),
	s(GroupApp, "ios_version", ""),

	// Two-factor authentication and passkeys (internal/service/mfa). Empty passkey_rp_id = host of app_url;
	// the app_url origin is always allowed in addition to passkey_origins; empty mfa_issuer = app_name.
	s(GroupSecurity, "passkey_rp_id", ""),
	ss(GroupSecurity, "passkey_origins"),
	b(GroupSecurity, "admin_mfa_required", false),
	s(GroupSecurity, "mfa_issuer", ""),

	// Telegram bot notifications (internal/notify/telegram). The driver is active only with a token; admin chats
	// receive the events listed in telegram_events; telegram_webhook_secret is generated on first boot.
	secret(GroupTelegram, "telegram_bot_token"),
	ss(GroupTelegram, "telegram_admin_chat_ids"),
	withOptions(ss(GroupTelegram, "telegram_events", "order_paid", "admin_login", "ticket_new", "ticket_user_reply", "withdraw", "subscription_leak", "panel_update"),
		"order_new", "order_paid", "order_cancel", "admin_login", "ticket_new", "ticket_user_reply", "ticket_reply", "withdraw", "subscription_leak", "panel_update"),
	b(GroupTelegram, "telegram_user_notify", true),
	withURL(s(GroupTelegram, "telegram_discuss_link", "")),
	withMinLen(secret(GroupTelegram, "telegram_webhook_secret"), 16),

	// IP locations in the subscription access log (internal/geoip): the 纯真 qqwry.dat from metowolf/qqwry.dat,
	// refreshed daily. An empty download URL keeps a file placed by hand; an empty version URL downloads the file
	// on every check and compares checksums (for mirrors without version.json).
	b(GroupSubscribe, "geoip_enable", true),
	withURL(s(GroupSubscribe, "geoip_download_url", "https://github.com/metowolf/qqwry.dat/releases/latest/download/qqwry.dat")),
	withURL(s(GroupSubscribe, "geoip_version_url", "https://raw.githubusercontent.com/metowolf/qqwry.dat/main/version.json")),
}

var groupOrder = []string{GroupSite, GroupAppearance, GroupRegister, GroupSubscribe, GroupOrder, GroupInvite, GroupServer, GroupEmail, GroupApp, GroupSecurity, GroupTelegram}

var defIndex = func() map[string]Def {
	m := make(map[string]Def, len(defs))
	for _, d := range defs {
		if _, dup := m[d.Key]; dup {
			panic("settings: duplicate key " + d.Key)
		}
		m[d.Key] = d
	}
	return m
}()

// Defaults maps every known key to its default value (string, int, bool, []string, or the value of a JSON setting).
var Defaults = func() map[string]any {
	m := make(map[string]any, len(defs))
	for _, d := range defs {
		m[d.Key] = d.Default
	}
	return m
}()

// Lookup returns the definition of key.
func Lookup(key string) (Def, bool) {
	d, ok := defIndex[key]
	return d, ok
}

// IsSecret reports whether key holds a secret (captcha_secret, email_password, resend_api_key,
// resend_webhook_secret, server_token, telegram_bot_token, telegram_webhook_secret).
func IsSecret(key string) bool { return defIndex[key].Secret }

// Groups returns the admin-UI metadata for every visible key, grouped and ordered.
func Groups() []Group {
	out := make([]Group, 0, len(groupOrder))
	for _, g := range groupOrder {
		grp := Group{Name: g}
		for _, d := range defs {
			if d.Group == g && !d.Hidden {
				grp.Keys = append(grp.Keys, d)
			}
		}
		out = append(out, grp)
	}
	return out
}
