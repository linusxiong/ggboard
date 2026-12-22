<p align="center">
  <img src="web/public/favicon.svg" width="88" alt="GG Bond" />
</p>
<h1 align="center">GG Bond · ggboard</h1>
<p align="center">A simple, good-looking, fast proxy panel: one Go binary with an embedded React frontend.</p>

<p align="center">
  <a href="https://github.com/linusxiong/ggboard/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/linusxiong/ggboard"></a>
  <a href="LICENSE"><img alt="GPL-3.0" src="https://img.shields.io/badge/license-GPL--3.0-blue.svg"></a>
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="React" src="https://img.shields.io/badge/React-19-149ECA?logo=react&logoColor=white">
  <img alt="Lighthouse" src="https://img.shields.io/badge/Lighthouse-100%20%C2%B7%20100%20%C2%B7%20100%20%C2%B7%20100-brightgreen">
</p>

<p align="center"><b>English</b> · <a href="README.zh-CN.md">简体中文</a></p>

> **Stable since 1.0.** What changed in each version is in [CHANGELOG.md](CHANGELOG.md); downloads are on
> [Releases](https://github.com/linusxiong/ggboard/releases). Back up `data/` before you upgrade.

---

## What is it?

You have proxy servers, and people who want to use them. GG Bond is the website in between.

- **Your users** sign up, buy a plan and get **one link**. They paste it into their proxy app (Clash, sing-box,
  Shadowrocket…) and the app sets itself up.
- **Your servers** ask the panel who may connect, and tell it how much data each person used.
- **You** run everything from one admin page: users, plans, orders, servers, tickets and settings.

It is a single program. Out of the box it keeps its data in one file (SQLite), so there is nothing else to install: no
Redis, no queue workers. PostgreSQL and MySQL work too.

## What can it do?

- **Works with your servers.** XrayR, V2bX and soga connect to it, with every common protocol: vmess, vless (REALITY,
  XHTTP), shadowsocks (2022 too), shadowsocksr, trojan, hysteria 1 and 2, anytls, mieru and tuic.
- **One link for every app.** The same link gives mihomo / Clash, Stash, sing-box, Surge, Surfboard, Quantumult X,
  Shadowrocket, Loon and v2rayN each the format it understands.
- **Users pick their own rules.** They choose which sites go through the proxy and which go direct (OpenAI, Netflix,
  Telegram…) from well-known open rule lists. Each user can keep up to 10 setups, each with its own link, and filter,
  rename, sort or trim the server list while watching a live preview.
- **Takes real money.** EPay, Epusdt / BEpusdt, Alipay Face-to-Face, Stripe, Coinbase Business and BTCPay Server. A new
  payment method is one small Go plugin.
- **Notices shared links.** The panel logs where each link is used from. When one link shows up in too many places, it
  warns the user and you (email and Telegram) or swaps the link for a new one. mihomo users can also turn on **age
  encryption**: the link then hands out a locked box that only their own app can open, with post-quantum encryption.
- **Safe sign-in.** Two-factor codes, passkeys (sign in with a fingerprint or your face) and password managers that fill
  in the forms for you. Passkeys use post-quantum signatures when the device supports them. Sign-up can require an email
  code, an allowed email domain or an invite code.
- **Telegram bot.** Admins get a message for new orders, payments and tickets, and whenever an admin or staff member
  signs in. Users can link their Telegram to get their own reminders.
- **Moves you off Xboard.** One command copies users, plans, servers, coupons, tickets and settings. Old subscription
  links and passwords keep working.
- **Feels like an Apple app.** Light and dark, Chinese and English. Public pages score 100 in all four Lighthouse
  categories.

## Performance

One process, the default SQLite, 10,000 users and 50 nodes. The load generator runs on the same machine as the panel,
over loopback (no TLS, no reverse proxy), with 64 connections per scenario (16 for sign-in). The numbers come from one
real run, and `make bench` reproduces them.

<p align="center"><img src="docs/perf/benchmark.svg" width="860" alt="Requests per second and p99 latency per scenario"></p>

| Scenario | req/s | p99 |
| --- | ---: | ---: |
| Subscription · v2ray (base64) | 12,802 | 13 ms |
| Subscription · mihomo + standard routing rules (18 rule sets) | 12,415 | 14 ms |
| Node fetches the user list, ETag hit → 304 | 174,601 | 2.0 ms |
| Node fetches the full user list (10,000 users, gzip) | 81,504 | 4.5 ms |
| Node reports traffic (1,000 users per report, about 19.1 million rows/s) | 19,088 | 10 ms |
| Password sign-in (argon2id, 64 MiB, deliberately slow) | 84.1 | 226 ms |

Machine: Intel Core i5-13600KF (20 threads) · 47 GB · Linux 6.18 under WSL2 · Go 1.27.5 · 2026-12-22 · commit `8badfb1`.
Compared with the version of October 2026 on the same machine, traffic reports run about 5 times as fast and generating
a subscription takes 18–27 % less CPU.
Method, every scenario (static files included), caveats and findings: [docs/perf/README.md](docs/perf/README.md).

## Screenshots

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/landing-light.png" alt="Home page"></td>
    <td width="50%"><img src="docs/screenshots/landing-dark.png" alt="Home page, dark"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/dashboard-light.png" alt="User dashboard"></td>
    <td><img src="docs/screenshots/subscription-profiles-light.png" alt="Subscription link and one-click import"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/subscription-rules-light.png" alt="Picking routing rules"></td>
    <td><img src="docs/screenshots/subscription-nodeops-light.png" alt="Server list tools with a live preview"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/subscription-age-light.png" alt="Access log and age encryption"></td>
    <td><img src="docs/screenshots/shop-light.png" alt="Shop"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/admin-dashboard-light.png" alt="Admin dashboard"></td>
    <td><img src="docs/screenshots/admin-node-editor-light.png" alt="Editing a server (VLESS REALITY)"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/admin-payments-icons-light.png" alt="Payment methods"></td>
    <td><img src="docs/screenshots/admin-dashboard-dark.png" alt="Admin dashboard, dark"></td>
  </tr>
</table>

More, in light and dark, are in [`docs/screenshots/`](docs/screenshots/). They come from
`node web/scripts/screenshots.mjs` run against a demo made by `scripts/e2e-full.sh`, and show only `example.com`
accounts.

## Get it running

With Docker, no clone and no build:

```bash
mkdir ggboard && cd ggboard
curl -fsSLO https://raw.githubusercontent.com/linusxiong/ggboard/main/deploy/docker-compose.prebuilt.yml
curl -fsSL https://raw.githubusercontent.com/linusxiong/ggboard/main/.env.example -o .env
echo 'GGBOARD_VERSION=1.3.0' >> .env       # image tag: pin a release; main is a rolling build of the main branch
docker compose -f docker-compose.prebuilt.yml up -d
docker compose -f docker-compose.prebuilt.yml exec ggboard ggboard admin create --email admin@example.com
```

The last line makes your admin account and prints its password once. The panel now answers on `127.0.0.1:8080`, which
only this machine can reach: put nginx or Caddy in front of it with HTTPS. To upgrade later, change `GGBOARD_VERSION`
in `.env`, then run `pull` and `up -d`.

Other ways to install (build from source, a plain binary with systemd, PostgreSQL or MySQL, backups) are in
[docs/DEPLOY.md](docs/DEPLOY.md).

## Connect a server

1. In the admin page, add the server under **Nodes**. Note its node ID.
2. Copy the key from **Settings → Node connection** (`server_token`). A node can also have its own key.
3. Give both to the program on your server:

**XrayR** (panel type `NewV2board`):

```yaml
Nodes:
  - PanelType: "NewV2board"
    ApiConfig:
      ApiHost: "https://panel.example.com"
      ApiKey: "<server_token>"
      NodeID: 1
      NodeType: Vless        # V2ray | Vless | Trojan | Shadowsocks
      EnableVless: true      # vless nodes only
```

**V2bX** (also hysteria, hysteria2, tuic and anytls):

```json
{ "Core": "sing", "ApiHost": "https://panel.example.com", "ApiKey": "<server_token>", "NodeID": 1, "NodeType": "vless" }
```

**soga** (`soga-v1`):

```bash
soga config type=soga-v1 server_type=vless node_id=1 webapi_url=https://panel.example.com/soga/ webapi_key=<server_token>
```

Which protocols each one supports, with full examples: [docs/ADMIN_GUIDE.md](docs/ADMIN_GUIDE.md).

## Coming from Xboard

```bash
ggboard import xboard --dsn "mysql://user:pass@127.0.0.1:3306/xboard" --dry-run   # a rehearsal: everything is rolled back
ggboard import xboard --dsn "mysql://user:pass@127.0.0.1:3306/xboard" --with-stats
```

Users, plans, servers, coupons, tickets and settings come across; past orders do not. Users keep their passwords and
subscription links, and your servers keep their key (unless it is shorter than 16 characters: the import report then
says to copy the panel's key to them). Step by step, with a checklist for afterwards:
[docs/IMPORT_XBOARD.md](docs/IMPORT_XBOARD.md).

## Docs

| For | Read |
| --- | --- |
| Users | [User guide](docs/USER_GUIDE.md): adding the link to each app, rules, age encryption, Telegram, passkeys |
| Admins | [Admin guide](docs/ADMIN_GUIDE.md) and [deployment](docs/DEPLOY.md) |
| Everyone | [Changelog](CHANGELOG.md), [security policy](SECURITY.md) |
| Developers | [Contributing](CONTRIBUTING.md), [AGENTS.md](AGENTS.md) (conventions, in Chinese), [architecture](docs/ARCHITECTURE.md), [API](docs/API.md), [data model](docs/DATA_MODEL.md), [subscriptions](docs/SUBSCRIPTION.md), [node protocols](docs/NODE_PROTOCOLS.md), [payments](docs/PAYMENTS.md), [mistakes we made](MISTAKES.md) (in Chinese) |

The user, admin and deployment guides, the changelog, the contributing guide and the security policy also come in
Simplified Chinese (`*.zh-CN.md`).

## Development

```bash
make test                                   # Go tests
pnpm -C web install && pnpm -C web dev      # frontend dev server, /api goes to :8080
pnpm -C web lint && pnpm -C web typecheck && pnpm -C web test
make e2e                                    # start a server and run the end-to-end checks
make bench                                  # load test, writes docs/perf/
```

More in [CONTRIBUTING.md](CONTRIBUTING.md).

## Credits

IP locations come from the [CZ88 (纯真)](https://www.cz88.net/) community IP database, published as `qqwry.dat` by
[metowolf/qqwry.dat](https://github.com/metowolf/qqwry.dat). The panel downloads it when it runs; this repository and
the images do not contain it.

## License

[GPL-3.0](LICENSE). All the code is original, including the animations in `web/src/components/effects/`.
