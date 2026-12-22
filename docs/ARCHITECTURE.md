# Architecture

One Go binary (`ggboard`) serves:

- the JSON API
- the node-facing APIs (UniProxy for XrayR/V2bX, soga-v1)
- subscriptions and payment callbacks
- a cron scheduler, an in-process mail queue and an in-process notification queue (Telegram bot)
- the embedded React SPA

There is no Redis and no separate worker. A panel needs nothing more than an in-process cache (ristretto), a TTL map and
batched DB writes.

```text
┌──────────────┐   HTTPS    ┌──────────────────────────────────────────────────────────┐
│  React SPA   │ ─────────▶ │ gin engine (internal/router)                             │
│  (embedded)  │            │  /api/v1/guest  /passport  /user  /admin                 │
└──────────────┘            │  /api/v1/client/subscribe · /s/:token   (token)          │
┌──────────────┐            │  /api/v1/server/UniProxy/*              (XrayR / V2bX)   │
│ XrayR / V2bX │ ─────────▶ │  /api/v1/{node,users,…} · /soga/api/v1/* (soga-v1)       │
│ soga         │            │  /api/v1/guest/payment/notify/:gateway/:uuid             │
└──────────────┘            │  /.well-known/{change-password,passkey-endpoints}        │
                            │  /healthz · SPA fallback (internal/static)               │
                            └───────────────┬──────────────────────────────────────────┘
                                            │ internal/service/* · subscription · payment
                                            ▼
              ┌───────────┐  ┌──────────────┐  ┌───────────────┐  ┌──────────────┐  ┌──────────────┐
              │ GORM DB   │  │ ristretto    │  │ app.KV        │  │ scheduler    │  │ mail queue   │
              │ sqlite/pg/│  │ cache + ETag │  │ app.Online    │  │ (robfig/cron)│  │              │
              │ mysql     │  │              │  │ app.Traffic   │  │              │  │ notify queue │
              │           │  │              │  │               │  │              │  │ (Telegram)   │
              └───────────┘  └──────────────┘  └───────────────┘  └──────────────┘  └──────────────┘
```

## Boot sequence (`ggboard serve`)

1. `cli.Execute` builds the cobra tree (`internal/cli`). Its `PersistentPreRunE` runs `config.Load` and `app.Init`
   for every command except `version`, `help` and `completion`.
2. `config.Load` reads values with precedence flags > env `GGBOARD_*` > config file > defaults. The config file is
   `--config`/`-c`, else `$GGBOARD_CONFIG`, else `./config.yaml` when present.
   - Keys: `server.addr`, `server.trusted_proxies[]`, `server.cors_origins[]`, `database.driver`
     (sqlite\|postgres\|mysql), `database.dsn`, `jwt.secret`, `jwt.ttl` (default 168h), `auth.argon2_concurrency`
     (default 0 = min(GOMAXPROCS, 4); applied by `cli` with `auth.SetConcurrency` before `app.Init`), `log.level`,
     `log.format`, `log.color`, `frontend.dir`, `data_dir` (default `./data`, created with mode 0700).
   - The SQLite DSN defaults to `<data_dir>/ggboard.db`.
   - An empty `jwt.secret` is generated once into `<data_dir>/jwt.secret` (0600). A configured or persisted secret that
     is a known placeholder, shorter than 32 bytes or made of fewer than 8 distinct characters fails `config.Load`.
3. `app.Init` builds the dependency container `*app.App{Cfg, DB, Settings, Cache, KV, Mailer, Log, Logs, Version,
   StartedAt, Online, Traffic, Scheduler}` in this order:
   1. logger (`logx`, with a ring buffer for `/admin/system/logs`). Text logs use tint on a terminal and slog's logfmt
      elsewhere; `console.Detect(log.color, os.Stderr)` decides once (`NO_COLOR`, `TERM=dumb`, `--color`). JSON is unchanged.
      Records that `config.Load` logs before this logger exists are held in a `logx.Buffer` and replayed into it, and the
      CLI makes it `slog.Default`.
   2. `db.Open`:
      - SQLite: WAL, `busy_timeout(5000)`, `foreign_keys(1)`, `synchronous(NORMAL)`, `_txlock=immediate`, 8 connections,
        UTC time parameters
      - PostgreSQL/MySQL: 32 open / 8 idle connections, 30 min lifetime. MySQL DSNs get `parseTime`, `loc=UTC` and `utf8mb4`
   3. `db.Migrate` (auto-migrate `model.All()`; idempotent, runs on every start)
   4. `settings.New` (generates `server_token` and `telegram_webhook_secret` on first boot)
   5. ristretto cache, `KV` (`cache.TTLMap`), `Online` store, `Traffic` accumulator, mail queue
   6. scheduler (`time.Local`) with every job (see below)

   Feature packages keep further per-App singletons with `a.Component(name, build)`: the notification queue
   (`internal/notify`) is created on the first `notify.Emit` while a channel is configured; the IP location service
   (`internal/geoip`: the parsed 纯真 database behind an `atomic.Pointer`, lookups cached in `app.Cache` until the next
   swap) on the first lookup, status request or start hook; `router.New` creates the
   uploaded images (`internal/service/siteasset`) and the public plan list (`plansvc.GuestCache`), which read the database on
   first use.
4. `router.New(app)` (`internal/router`):
   - `httpx.NewEngine` sets the middleware chain below and `server.trusted_proxies` (an invalid list falls back to
     trusting none).
   - `GET /healthz` (and `HEAD`) returns `{"data":{"status":"ok","version","uptime"}}`.
   - The `Register` of `guest`, `passport`, `user`, `admin`, `client` and `node` runs in that order. Each mounts its own
     paths under `/api/v1`; `client` also mounts `/s/:token`, `node` mounts `/soga/api/v1`, and `passport` mounts `/.well-known/*`.
   - `static.Mount` serves the SPA as the NoRoute handler.

   The router lives outside `httpx` because every API package imports `httpx`.
5. `app.Start()` starts the mail worker and the scheduler, then runs the start hooks (`app.RegisterStartHook(name, fn)`
   from a feature package's `init()`, in name order, once). A hook must return at once and leave slow work to a goroutine
   of a Stopper component: `geoip` loads `<data_dir>/geoip/qqwry.dat` in the background and, when there is none and
   `geoip_enable` is on, downloads it 30 s after start. The HTTP server timeouts are: read header 10 s, read 60 s,
   write 120 s, idle 120 s.
6. SIGINT/SIGTERM drains HTTP for 10 s. `app.Close` then stops the scheduler, stops the App components (newest first:
   the notification queue drains, 10 s budget), flushes traffic, drains the mail queue (10 s budget), closes the cache and
   the DB.

## CLI

| command | what |
| --- | --- |
| `ggboard serve [--addr :8080]` | HTTP server, scheduler and mail queue |
| `ggboard migrate` | create or update the schema (the App migrates on init), then exit |
| `ggboard admin create --email E [--password P] [--staff]` | create an administrator (or staff). A password is generated and printed when omitted |
| `ggboard admin reset-password --email E [--password P]` | set a password (signs out existing sessions) |
| `ggboard admin promote --email E` | grant `is_admin` to an existing user |
| `ggboard import xboard --dsn … [--driver] [--dry-run] [--force] [--skip-banned] [--with-stats] [--stats-days N] [--source-tz TZ]` | Xboard import, see docs/IMPORT_XBOARD.md |
| `ggboard db copy --to-driver D --to-dsn DSN [--overwrite] [--dry-run] [--batch-size N]` | copy the configured database into another one (SQLite ↔ PostgreSQL, MySQL) and verify it: `db.Copy` migrates the target, copies every `model.All()` table as raw column values in one transaction, compares row counts and per-row SHA-256 of both sides, resets PostgreSQL sequences. Guide: docs/DEPLOY.md §5 |
| `ggboard version` | print the version (no config or DB needed) |

Global flags: `-c/--config`, `--data-dir`, `--log-level`, `--log-format`, `--color`, `--db-driver`, `--db-dsn`.

Commands print through `cli.Output(cmd, a)` (a `console.Printer`): plain lines for pipes and files, symbols, colours and
tables (lipgloss) on a terminal. `serve` prints a startup summary unless `log.format` is `json` (docs/DEPLOY.md §9).

## HTTP conventions (`internal/httpx`)

- Success is `200 {"data": …}` and creates are `201 {"data": …}`. Lists are `{"data": [...], "total": N}`.
  An empty success is `{"data": true}`.
- Errors are status + `{"code", "message", "errors": {"field": ["msg"]}}`. Messages are written in English;
  `httpx.Fail` translates `message` and the field messages into the request's language (`Accept-Language`, zh-CN or
  en) from the catalog in `internal/httpx/messages_zh.go`, whose keys may be patterns (`{}` any text, `{n}` a number).
  `TestEveryErrorMessageIsTranslated` scans `internal/` and fails for a message without a translation, so a new
  error message needs its Chinese text in the same change.
  - Standard codes: `validation_failed` (400), `unauthorized` (401), `payment_failed` (402), `forbidden` (403),
    `not_found` (404), `conflict` (409), `payload_too_large` (413), `unsupported_media_type` (415), `rate_limited` (429),
    `internal` (500).
  - MFA adds `mfa_invalid` (401), `mfa_expired` (401), `mfa_setup_required` (403) and `mfa_reauth_required` (403).
  - A 429 carries `Retry-After`.
- Body limit: 1 MiB. Node push routes raise it to 8 MiB (`httpx.LargeBody(httpx.NodeBodyLimit)`).
- Request bodies are JSON: `httpx.Bind` decodes `application/json`, `application/*+json` or a body without
  `Content-Type`, and answers any other type with 415 before reading it.
- Every response defaults to `Cache-Control: no-store` (`httpx.SecurityHeaders`); a handler that may be cached sets its
  own value, which replaces it (static files, `GET /guest/rulesets/catalog`, `/.well-known/passkey-endpoints` while
  `app_url` is set).
- Auth: `Authorization: Bearer <JWT>` (HS256). Claims are `{sub: user id, email, uuid, ver: password_version, amr: sign-in method, iat, exp, iss: "ggboard"}`.
  - A `ver` mismatch → 401 (password change / security reset signs every session out). An `email` or random account `uuid`
    that differs from the row now owning `sub` → 401: ids and emails are reusable after deletion, import or restore, so the
    token is bound to the exact account instance. Tokens without `email` or `uuid` are refused. A banned user → 403.
  - The user row is cached for 30 s.
- Roles: `/admin` is mounted with `RequireStaff` + the MFA admin gate. Every area except tickets, notices, knowledge and
  reading users adds `RequireAdmin`.
- Pagination query: `page` (1-based), `page_size` (default 20, max 200), `sort` (`field` or `-field`); filters are
  query params.
- Node APIs authenticate with the `server_token` setting or a node's own `nodes.token`, compared in constant time; a node
  with its own token accepts only that one, and an own token works for no other node (docs/NODE_PROTOCOLS.md §1.1).
  Reports (traffic, alive, audit) only count for users the node serves. UniProxy sends the `token` query parameter;
  soga sends the `API-KEY` header.

Middleware chain: request id (`X-Request-ID`, reused when sane) → access log → security headers → CORS (only when
`server.cors_origins` is set) → gzip → recovery → body limit.

- The **access log** records the route pattern (`httpx.LogPath`: `c.FullPath()`, e.g. `/s/:token`) and never the query
  string, so tokens in paths or queries never reach the logs. The `rate limited` (429), `request failed` (5xx) and
  `panic recovered` lines use the same pattern. Unmatched requests log a fixed placeholder, since a malformed
  subscription or webhook URL may still contain a secret in its path.
- **gzip** compresses compressible responses of at least 1 KiB. It skips HEAD requests, upgrades and responses that
  already set `Content-Encoding`. A handler that caches a body can cache its encoding too (`httpx.GzipBytes`) and send it
  with `httpx.DataPrecompressed`, which sets the same headers (plus `Content-Length`) without compressing again: the node
  API does this for every cached body (`nodesvc.Body.Gzip`), so a full 10,000-user list is a copy instead of a fresh
  deflate (about 6.9 ms of CPU per response in docs/perf/README.md).
- `httpx.NewEngine` sets `RemoveExtraSlash`, so soga's `/soga//api/v1/node` still matches, and turns
  `RedirectTrailingSlash`/`RedirectFixedPath` off (gin built those redirects from the raw `//host/...` path: an open redirect).

## Caching

| what | where | TTL / invalidation |
| --- | --- | --- |
| settings | `settings.Service` snapshot | swapped after every successful `Set`; reads never hit the DB |
| session user | `auth.LoadUser` | 30 s; `auth.InvalidateUser` after password/ban/role/uuid changes |
| available users per group set | `usersvc.AvailableUsersForGroups` | 60 s; `InvalidateNodeUsers()` |
| node config / user list / audit rules bodies (each with its gzip encoding, `Body.Gzip`, made on the first gzip response), resolved nodes | `nodesvc` namespace | 60 s; `nodesvc.Invalidate()` after node, route or group writes; a user body (and its encoding) is shared by the nodes that serve the same groups in the same shape, and rebuilt when the per-group-set list changes |
| subscription node list | `subscription.AvailableNodes` | 5 s per group; `subscription.InvalidateNodes(a)` |
| a user's rule profiles | `engine.LoadProfiles` (`LoadStoredProfile` reads the default one) | 1 min (`engine.ProfileTTL`); per-user namespace dropped on every profile write |
| age key | `guard.LoadKey` | 1 min; dropped on every key write |
| Telegram bot username (`getMe`) | `telegram.BotUsername` (keyed by a hash of the token) | 1 h; after a failed `getMe`, `/user/telegram` stops asking for 1 min |
| MFA "has a second factor" | `mfasvc` (admin gate) | 30 s |

Node responses (`config`, `user`, soga `node`/`users`/`audit_rules`) carry `ETag: "<sha1 hex of the body>"`.
Subscriptions are generated per request and carry `ETag: "<sha1 of the plaintext>"` (`-age-<key tag>` appended when the body is
age-encrypted, because the ciphertext changes on every request). For both, a request gets 304 when its `If-None-Match` names
that exact tag (`httpx.ETagMatches`: quoted, bare or `W/`, in a list, or `*`); a substring is not enough, so a plaintext tag
never matches an encrypted response.

## Runtime node state

`app.Online` keeps, per effective node, `last_check_at` (any authenticated node request), `last_push_at` (push/traffic),
the users of the latest traffic report, alive IPs, load and the backend's User-Agent as `version`. Online users are the
latest traffic report's users plus users reported alive within W; one definition serves the node count, the node's
online-users list and the totals (docs/NODE_PROTOCOLS.md §5.1). Status uses the window `W = 2 × max(push, pull interval)`
and has three states (docs/NODE_PROTOCOLS.md §5.1):

- **2 online**: push within W
- **1 online, no push** (`StateIdle`): only a check within W
- **0 offline**

`is_online` means status ≥ 1. Alive IPs per user expire after `max(300 s, 2 × server_push_interval)` and are counted by
`device_limit_mode`. Everything is in memory, so after a restart nodes show offline until their next poll.

Traffic reports go to `app.Traffic`, aggregated per (node, user). They are flushed every 10 s and on shutdown:
`users.u/d += bytes × rate`, plus daily upserts of `stat_users` (× rate) and `stat_nodes` (raw). A flush writes the window
ordered by user, in transactions of about 10 000 (node, user) pairs that never split a user, so a large window does not hold
SQLite's write lock for its whole duration. Each transaction is complete in itself; when one fails, its pairs and the ones
after it go back into the buffer, and the committed ones do not.

## Scheduler jobs

Jobs run only in `ggboard serve`. Specs use the 5-field cron format in the server's local time zone. The scheduler
recovers panics, skips a run while the previous one is still running, and reports status in `/admin/system/status`.

| job | spec | registered in | what |
| --- | --- | --- | --- |
| `online_cleanup` | `*/5 * * * *` | `internal/app` | purge expired alive IPs / node entries and `app.KV` |
| `traffic_flush` | `@every 10s` | `internal/app` | flush the traffic accumulator |
| `order_timeout` | `*/1 * * * *` | `service/order` | cancel pending orders older than `order_timeout_minutes` (default 30). Balance and coupon use are given back. At most 500 per run |
| `commission_settle` | `0 */1 * * *` | `service/order` | see below |
| `traffic_reset` | `0 0 * * *` | `service/maintenance` | see below |
| `expire_remind` | `0 10 * * *` | `service/maintenance` | remind users (not banned, `remind_expire`) whose `expired_at` is in (now, now + 24 h]: a mail with `remind_mail_enable`, a Telegram message when bound (`telegram_user_notify`). At most once per 24 h per user |
| `traffic_remind` | `0 10 * * *` | `service/maintenance` | remind users (not banned, not expired, `remind_traffic`) who used 80 % ≤ x < 100 %, by mail and Telegram as above. At most once per 24 h per user |
| `stats_daily` | `5 0 * * *` | `service/maintenance` | upsert yesterday's `stats` row (docs/DATA_MODEL.md) |
| `subscription_access_flush` | `@every 10s` | `subscription/guard` | write buffered subscription access rows, then run leak detection (docs/SUBSCRIPTION.md) |
| `subscription_access_prune` | `37 4 * * *` | `subscription/guard` | delete access rows older than 30 days; keep the newest 100 per user |
| `geoip_update` | `23 5 * * *` | `geoip` | with `geoip_enable`: check `geoip_version_url` and, for a new release, download, validate and swap in `<data_dir>/geoip/qqwry.dat` (docs/API.md "GeoIP"); skipped while a manual update runs; a failure keeps the old file |
| `update_check` | `37 5 * * *` | `service/update` | with `update_check`: ask GitHub for the newest stable release (docs/API.md "Panel updates"), keep it in `update_state` and send `panel_update` once per newer version; also once about two minutes after start when the last check is more than 12 hours old |

`commission_settle`:

1. With `commission_auto_check_enable`, completed orders whose commission has been pending for 72 h become 1 (approved).
2. Every approved order is paid out to the invite chain (l1/l2/l3 shares when `commission_distribution_enable` is on).
   The money goes to `commission_balance`, or to `balance` with `withdraw_close_enable`.
3. Each payout is logged in `commission_logs` and the order becomes 2 (valid).

`traffic_reset` handles users with `next_reset_at <= now`, 500 per transaction:

- If the plan still resets (plan present, effective method ≠ never, `expired_at` set), it sets u = d = 0 and computes
  the next `next_reset_at`.
- Otherwise it only clears `next_reset_at`.
- It then invalidates the node user lists.

The mail queue is not a cron job. It is a worker goroutine with a bounded channel (1024) and 3 retries
(1 s, 2 s, 4 s). Requests never send mail inline; every outcome is written to `mail_logs`. Only temporary failures are retried
(SMTP 4yz, timeouts, broken connections); 5yz refusals and unparsable addresses (`mail.IsPermanent`) are recorded after one
attempt. A message waiting for its retry sits on the worker's retry list (at most 1024), so the backoff never delays the
messages behind it. Messages of `mail.ClassAnonymous` (verification codes) are refused once 75 % of the channel is occupied.
With the Resend driver the worker sends every message already waiting (up to 100) in one batch request, so bulk mail and
reminders go out in batches while a lone message goes out at once.

## Notifications (`internal/notify`)

Feature code describes what happened as a `notify.Event{Type, Title, Body, Fields, UserID, Admin, At}` and calls
`notify.Emit(a, ev)`, which never blocks:

```text
order / ticket / invite / passport /
maintenance / subscription leak hook ──Emit──▶ 2 lanes (256+1024) ──worker each─▶ every configured Notifier
                                        │ full → dropped, WARN, failed++        ├─ SendAdmin(ev)        (ev.Admin)
                        EmitWait (bulk) ┘ waits for room                        └─ SendUser(chatRef, ev) (ev.UserID reachable)
```

- **Channels** register a `notify.Factory` from `init()` (`notify.Register`, a `plugin.Registry`). The factory is called per
  event and returns nil while the channel is not configured, so settings changes apply at once. Emit returns immediately
  when no channel is configured (no queue is created).
- **Lanes**: `admin_login`, `subscription_leak` and `withdraw` (`notify.IsPriority`) use a priority lane (256) with its own
  worker; every other event uses the normal lane (1024). A flood of user-triggered events (a ticket open/close loop is not
  rate limited) or a normal delivery stuck in retries therefore neither drops nor delays a security alert. A full normal
  lane drops its events (WARN `notification dropped`, `priority=false`, counted as failed); a priority event that finds its
  lane full falls back to the normal lane. Notifiers must be safe for concurrent use.
- **Events** are localized when built (`default_locale`, zh-CN or en; templates in `internal/notify/i18n.go`). `Title` and `Body`
  are plain text; `Fields` are `{key, value}` pairs whose labels come from `notify.Label`. Builders (`OrderNew`, `OrderPaid`,
  `OrderCancel`, `AdminLogin`, `TicketNew`, `TicketReply`, `Withdraw`, `SubscriptionLeak`, `RemindExpire`, `RemindTraffic`,
  `SubscriptionReset`, `PanelUpdate`, `Test`) and the generic `notify.New(a, type, body, fields...)`. `notify.EmitSubscriptionLeak` matches `subscription.LeakHook`.
- **Delivery**: one attempt plus 3 retries per channel and side (administrators / user), waiting 1 s, 2 s, 4 s, or the
  channel's `retry_after` when longer (429, capped at 60 s). `notify.Permanent` errors (Telegram 4xx such as "chat not found")
  and `notify.ErrSkipped` (event not subscribed, no destination) end at once. A channel that fans out to several chats marks
  each served chat with `notify.MarkDone`, so a retry never sends twice. Failures are logged at WARN and counted.
- **Stats**: `notify.Stats(a)` → `/admin/system/status` `notify:{pending, sent, failed, drivers}` (outcomes count one per
  channel and side; skips count as neither).
- **Lifecycle**: the queue is an App component (`a.Component`), created on first use and stopped by `app.Close`, which drains
  it for up to 10 s; after that pending retries are abandoned and counted as failed.
- **Telegram** (`internal/notify/telegram`): active with `telegram_bot_token`. Administrator chats (`telegram_admin_chat_ids`)
  receive the types listed in `telegram_events`; users who bound their account (`users.telegram_id`) receive their own
  `order_paid`, `ticket_reply`, `subscription_leak`, reminders and `subscription_reset` (an administrator reset their subscription; user only, sent by
  `adminuser.ResetSecret` with the `subscription_reset` mail) while `telegram_user_notify` is on. Binding uses one-time codes in `app.KV`
  (10 min) and the `t.me/<bot>?start=<code>` deep link; the webhook answers bot commands in its HTTP response. `getMe` is
  cached 1 h in `a.Cache`, keyed by a hash of the token. See docs/API.md §Telegram.

## Security

- **Passwords**: argon2id (m = 64 MiB, t = 3, p = 4) for new hashes. Imported users can still sign in with bcrypt
  `$2y$`/`$2a$`/`$2b$` and Xboard `xb$…` hashes, which are upgraded transparently on login without bumping
  `password_version`.
- **Second factor**: TOTP (RFC 6238, ±1 step, replay guard via `totp_last_step`) with single-use backup codes, and
  passkeys (WebAuthn discoverable credentials, usernameless login).
  - With `admin_mfa_required`, admins and staff without a second factor get `403 mfa_setup_required` on `/admin/*`, and
    those whose session signed in with the password alone (`amr` claim) get `403 mfa_reauth_required`.
  - TOTP secrets are encrypted with a key derived from `jwt.secret`.
- **Rate limits**:
  - `/passport/*`: 30 requests/min per IP; `send-code`: 10 requests/h per IP and 60/h per IPv6 /48, plus a global budget
    of 300 code mails/h (burst 60) beyond which the answer stays `true` but nothing is sent.
  - Per email: a code cooldown and the password lockout (`password_limit_*`); registrations per IP (`register_limit_*`).
  - `/user/security/*` and order create / checkout / coupon check: rate limited.
  - Rule-profile writes and preview, age-key writes and `rotate-token`, Telegram bind codes: per user; the Telegram
    webhook: per IP (numbers in docs/API.md §Conventions).
  - Subscriptions: 120 requests/h per token, burst 30; unknown tokens 60/h per IP, burst 30.
  - Payment notifications that fail verification: 60/min per IP, burst 120 (429 before the lookup once used up);
    verified callbacks are never charged.
  - Every bucket, like the online state, buffered traffic and caches, lives in the process: ggboard runs as one
    instance.
  - An optional captcha (turnstile, recaptcha, hcaptcha).
- **Subscriptions**: a malformed or unknown token gets 403 without revealing whether it exists. A banned, expired or
  over-quota user gets a valid document with only the info entries and no nodes.
  - Optional **age encryption** per user (`internal/subscription/guard`): mihomo bodies are encrypted to the user's
    post-quantum (ML-KEM-768 + X25519) recipient, or to the X25519 one of a key generated before; the identity is stored
    AES-256-GCM sealed under a key derived from `jwt.secret`. `subscribe_age_strict` refuses (406) formats that cannot be
    encrypted instead of serving them in plaintext.
  - Every served fetch lands in `subscription_access` (IP, /64 bucket, token tag, client, format). More than
    `subscribe_leak_max_ips` distinct buckets per token within 24 h fires `subscription.LeakHook` (mail to the user,
    Telegram `subscription_leak` to administrators and the bound user) and, with `subscribe_leak_action=rotate`, rotates the token.
- **Post-quantum status** (checked 2026-12-13). Shor's algorithm breaks RSA, ECDSA, Ed25519 and X25519; Grover only
  halves symmetric strength, so 256-bit keys and SHA-256 keep 128 bits.
  - Post-quantum: age subscriptions (ML-KEM-768 + X25519; legacy X25519 keys keep working until regenerated); outbound
    TLS from the panel (Go's default X25519MLKEM768 wherever the server offers it: Telegram and Cloudflare do, Stripe
    still answers P-384); VLESS encryption `mlkem768x25519plus` and REALITY `support_x25519mlkem768` per node.
  - Preferred, with classical fallback: passkeys ask for ML-DSA-44/65/87 before the classical algorithms (Chrome 156's
    built-in authenticator makes ML-DSA-44); inbound TLS is the reverse proxy's (OpenSSL 3.5+ nginx or Caddy 2.10+,
    DEPLOY §3).
  - Symmetric, unaffected: sessions (HS256 JWT), TOTP (HMAC-SHA1), sealed secrets (AES-256-GCM, HKDF-SHA256), password
    hashes (argon2id, bcrypt), webhook HMACs, token hashes (SHA-256).
  - Classical by someone else's protocol: Alipay RSA2 and Caihong EPay V2 RSA signatures, Coinbase CDP ES256 JWTs,
    the REALITY X25519 key pair, WebPKI certificates. They authenticate in real time, so a quantum computer would have to
    exist at the moment of attack; recorded traffic does not expose them later.
- **Admin login alerts**: every sign-in of an administrator or staff member (password, password + TOTP or backup code,
  passkey) emits the `admin_login` notification with email, role, method, IP, User-Agent and time (`telegram_events`).
- **Payment notify**: every gateway verifies its signature; fulfilment is idempotent and compares the amount with the order.
- **Secrets**: `server_token`, `email_password`, `captcha_secret`, `telegram_bot_token`, `telegram_webhook_secret` and payment
  configs are only served by admin-only endpoints. The Telegram client strips the request URL (which embeds the bot token) from
  transport errors and never follows redirects; the webhook secret travels in a path parameter, which logs never record.
- **Proxies & limits**: per-IP rate limits key IPv6 clients by /64. `X-Forwarded-For`/`X-Real-IP`/`X-Forwarded-Proto` are
  honoured only from `server.trusted_proxies` (`httpx.RequestScheme`/`RequestBase` for links built without `app_url`).
- **Hashing budget**: argon2id derivations run at most `auth.argon2_concurrency` at a time (default min(GOMAXPROCS, 4),
  so at most 256 MiB in flight; extra callers queue for a slot, docs/DEPLOY.md §4); unknown emails at login still spend one
  derivation (no timing oracle). Password/MFA/register-by-IP counters reserve an attempt before verifying (no check-then-act races).
- **Logs** carry route patterns (`httpx.LogPath`), never raw paths of matched routes or query strings. With a captcha provider
  enabled, `static.CSPFor` adds exactly that provider's script/frame (hCaptcha also connect/style) origins to the CSP.
- **CORS**: same-origin by default; `server.cors_origins` widens it.
- **Headers**: every response sets `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`,
  `X-Frame-Options: DENY` and `Cross-Origin-Opener-Policy: same-origin`. HTML documents add this CSP:
  `default-src 'self'; img-src 'self' data: https:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'`.

## Pluggability

Every plugin point is a Go interface plus a registry built on `plugin.NewRegistry[T](kind)` (`Register`, `Get`, `Has`,
`Names`, `Each`, `Len`; duplicate names panic). Built-ins register in `init()` and are linked by blank imports:

| plugin point | registry | built-ins | linked by |
| --- | --- | --- | --- |
| payment gateway | `payment.Register` | epay, epusdt, alipay_f2f, stripe, coinbase, btcpay | `cmd/ggboard/plugins_payment.go` → `internal/payment/gateways` |
| subscription format | `subscription.RegisterFormat` (optional `AgeCapable.SupportsAge`: only clash-meta) | clash-meta, stash, clash, singbox, surge, surfboard, quantumultx, shadowrocket, loon, v2ray, ssr | `internal/api/client` → `internal/subscription/formats` |
| captcha | `captcha.Register` | none, turnstile, recaptcha, hcaptcha | `internal/captcha` itself |
| mail driver | `mail.FromSettings` (`email_driver`) | smtp, resend, log (memory in tests) | `internal/mail` |
| notification channel | `notify.Register(name, factory)` | telegram (`notifytest` "record" in tests) | `cmd/ggboard/plugins_notify.go` → `internal/notify/telegram` (also imported by the API packages) |
| jobs | `app.RegisterJob(name, spec, fn)` | see above | `cmd/ggboard/jobs_maintenance.go`; `service/order`, `subscription/guard` and `geoip` through the API packages |
| start hooks | `app.RegisterStartHook(name, fn)` | `geoip` (load / first download), `subscription/guard` (access-log flusher) | `geoip` through `subscription/guard` and the admin API |
| CLI subcommands | `cli.Register(factory)` | `import xboard` | `cmd/ggboard/import.go` |

One hook is wired by assignment instead of a registry: `subscription.LeakHook` (called once per token and 24 h when the leak
threshold is crossed) is set in `cmd/ggboard/wire_leak.go` to `subscription.DefaultLeakHook` (WARN log and a mail to the user;
with `subscribe_leak_action=rotate` the guard has already rotated the token and the mail carries the new link) followed by
`notify.EmitSubscriptionLeak` (event `subscription_leak` for administrators and the bound user).

See `AGENTS.md` §7.

## Frontend delivery (`internal/static`)

- `make web` builds `web/` with Vite and copies `web/dist` into `internal/static/dist`, which is embedded with
  `//go:embed all:dist`. `frontend.dir` serves a directory instead.
- Files under `assets/` (content-hashed) get `Cache-Control: public, max-age=31536000, immutable`. Everything else,
  including `index.html` and `sw.js`, gets `no-cache` with a sha256 ETag.
- `.br`/`.gz` siblings (emitted by `vite-plugin-compression2`) are served when `Accept-Encoding` allows (not for HTML and
  the manifest, which are rewritten and compressed with gzip at run time).
- Build id (`internal/static/build.go`, `web/vite.config.ts`): `pnpm build` writes
  `<meta name="ggboard-build" content="<12 hex>">` (sha256 of the bundle's sorted file names, which carry content hashes)
  into `index.html`, so `spa.html` and the snapshots carry it too. The handler reads it once when it is created and
  `internal/router` sends it as `X-GGBoard-Build` on every response (before any route, so 404s and `/healthz` too).
  A build without the meta (the Vite dev server) sends no header. See "Frontend updates".
- Public routes are prerendered at build time (`web/scripts/prerender.mjs`, run by `pnpm build` when a Chrome/Chromium
  binary is available; the Docker web stage installs Chromium): `/` → `index.html`, `/login` → `login/index.html`,
  `/register`, `/forgot`. A snapshot page paints before the app's JS: it loads only CSS plus a tiny `assets/boot-*.js`,
  which marks a live session (`<html data-session>`) and a forced theme (`<html data-theme>`) before the first paint and
  starts the app after it (the shell loads `assets/theme-*.js` for the theme, with or without prerendering); the app replaces
  the snapshot with an identical tree in one commit (no hydration, see `web/src/main.tsx`). The boot script is a same-origin
  file, not inline, so the CSP stays `script-src 'self'`. Snapshots are taken signed out and carry both variants of
  session-dependent parts. Snapshot forms are inert until the swap and typed values are carried over.
- Site look and boot payload (`site.go`, `html.go`; contract in docs/BRANDING.md §5): the build carries the name `GG Bond`
  (`static.BuildBrand`) in every HTML brand slot (title, `application-name`, `apple-mobile-web-app-title`, og tags,
  `<noscript>`, the snapshots' word marks and footer) and in `manifest.webmanifest`. HTML documents and the manifest are
  served rewritten for the settings: the name in every slot, `app_description`, the logos (`<meta name="gg-logo…">` and an
  `<img>` in place of each `data-brand-mark` svg), the favicon, the accent and hero effect on `<html>`, the hero texts, and
  `<script type="application/json" id="gg-data">` with the public configuration and, in `index.html`, the plan list. The app
  starts from those (`web/src/stores/site.ts`), so the first paint is already the site's and needs no request.
- A rewritten document is kept with its gzip encoding and ETag next to its file and compared per request with
  `settings.Service.Version()` and the plan list's slice; only a change builds it again, one request at a time. The functions
  that supply the payload come from `internal/api/guest` through `Handler.SetBoot` (`internal/router`), so `internal/static`
  does not import an API package.
- `/brand/<hash>.<ext>` serves the images an administrator uploaded (`internal/service/siteasset`), from memory after the
  first request; an unknown path is answered without a query.
- Fallbacks:
  - `<path>/index.html` (prerendered) is served when present; other unknown GET/HEAD paths fall back to `spa.html`
    (the plain shell), else `index.html`.
  - Missing asset-like paths (with an extension, or under `assets/`) return 404.
  - `/api/*` and `/soga/*` return a JSON 404.
  - Without a built frontend, a small "Frontend not built" page is served.

## Frontend updates (`web/src/lib/build.ts`, `web/src/lib/chunkReload.ts`)

After a deploy the server holds only the new build's hashed files, so a tab still running the old build cannot load a
page whose chunk it has not fetched yet.

- **Noticing**: the API client hands every response's `X-GGBoard-Build` to `observeBuild` (no extra request). A tab that
  has seen no id for 30 minutes asks once with `HEAD /healthz` when it becomes visible again, which also covers the
  public pages that make no API call. An id other than the page's own meta makes the tab stale. No meta (dev): off.
- **Next page**: `guardStaleNavigation`, the first history blocker, runs the blockers registered after it (the
  unsaved-changes guards, `useBlocker`) itself and, when none blocks, loads the target from the server
  (`location.assign` for a push, `replace` for a replace, a reload for back/forward). Navigations within the same path
  (search changes such as a settings group) stay in the app, so drafts kept across them survive. It relies on
  `history._getBlockers()` and `_ignoreNextBeforeUnload()` of `@tanstack/history`; `src/test/stale-navigation.test.tsx`
  runs a real router and fails if an upgrade changes them.
- **Notice**: a toast that stays until dismissed ("A new version is available", **Reload**), once per new id. Its text
  is in the `core` dictionary, which every page loads at boot, because the tab's other chunks may be gone.
- **Missing chunk**: `vite:preloadError` while a navigation is pending, and a failed dynamic import in the router's error
  component or the app's error boundary, reload the same URL once. The same URL again within 30 s, offline, or no
  sessionStorage → the normal error page, so an outage cannot loop. Hover preloads that fail are left alone.

## Testing

- Unit tests sit next to the code. `testutil.NewTestApp(t)` gives each test a private SQLite file in `t.TempDir()`.
  - It uses WAL so concurrency behaves like production. A one-connection in-memory DB deadlocks on legitimate
    nested reads.
  - It also provides default settings, cheap argon2 parameters and an in-memory mailbox.
  - `testutil.NewRouterWith(t, app, pkg.Register)` builds an engine; `testutil.Login(t, app, user)` returns a JWT.
    See docs/BACKEND.md §10.
- `make test` runs `go test ./... -race -count=1`.
- `make e2e` runs two scripts. `scripts/e2e.sh` builds the binary, starts it on a random port with a throwaway data dir,
  and checks `/healthz`, `GET /api/v1/guest/config` and the SPA root. `scripts/e2e-full.sh` (bash + curl + python3) then
  walks the main API flows end to end (admin CRUD, register/login, orders and checkout, UniProxy, every subscription
  format with ETag/304, rule profile + preview, tickets, TOTP, admin users/orders/settings/stats); with `BASE=…` it runs
  against (and seeds) a running server. Neither builds the frontend; run `make web` first to test the real SPA.
- Frontend: `vitest` (components, stores, features; `web/src/test`), `pnpm -C web ui:smoke` (puppeteer crawl of every
  page) and Lighthouse via `@lhci/cli` (`web/lighthouserc.cjs`); see `web/README.md`.
