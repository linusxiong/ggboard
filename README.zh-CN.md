<p align="center">
  <img src="web/public/favicon.svg" width="88" alt="GG Bond" />
</p>
<h1 align="center">GG Bond · ggboard</h1>
<p align="center">简洁、美观、高性能的代理面板。单个 Go 二进制，内嵌 React 前端。</p>

<p align="center">
  <a href="https://github.com/linusxiong/ggboard/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/linusxiong/ggboard"></a>
  <a href="LICENSE"><img alt="GPL-3.0" src="https://img.shields.io/badge/license-GPL--3.0-blue.svg"></a>
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="React" src="https://img.shields.io/badge/React-19-149ECA?logo=react&logoColor=white">
  <img alt="Lighthouse" src="https://img.shields.io/badge/Lighthouse-100%20%C2%B7%20100%20%C2%B7%20100%20%C2%B7%20100-brightgreen">
</p>

<p align="center"><a href="README.md">English</a> · <b>简体中文</b></p>

> **1.0 起为正式版。** 每个版本改了什么见 [CHANGELOG.zh-CN.md](CHANGELOG.zh-CN.md)，下载在
> [Releases](https://github.com/linusxiong/ggboard/releases)。升级前先备份 `data/`。

---

## 这是什么？

你有代理服务器，也有想用它们的人。GG Bond 就是夹在中间的那个网站。

- **用户** 注册、买套餐，拿到 **一条链接**。把它粘贴进代理软件（Clash、sing-box、Shadowrocket……），软件就自动配好了。
- **服务器** 向面板询问谁可以连接，并告诉面板每个人用了多少流量。
- **你** 在一个管理后台里管所有事：用户、套餐、订单、服务器、工单和设置。

它只是一个程序。默认把数据存在一个文件里（SQLite），不用再装别的东西：不需要 Redis，也不需要队列进程。也可以用
PostgreSQL 或 MySQL。

## 它能做什么？

- **接你的服务器。** XrayR、V2bX 和 soga 都能接，常见协议全支持：vmess、vless（REALITY、XHTTP）、
  shadowsocks（含 2022）、shadowsocksr、trojan、hysteria 1 和 2、anytls、mieru、tuic。
- **一条链接，所有软件通用。** 同一条链接会按 mihomo / Clash、Stash、sing-box、Surge、Surfboard、Quantumult X、
  Shadowrocket、Loon、v2rayN 各自能读懂的格式输出。
- **分流规则用户自己选。** 哪些网站走代理、哪些直连（OpenAI、Netflix、Telegram……），从知名的开源规则里挑。每个用户
  最多存 10 套配置，各有自己的链接，还能筛选、改名、排序、精简节点列表，边改边看实时预览。
- **接真实支付。** 易支付（EPay）、Epusdt / BEpusdt、支付宝当面付、Stripe、Coinbase Business、BTCPay Server。新增
  一种支付方式只要写一个小小的 Go 插件。
- **发现链接被分享。** 面板记录每条链接在哪里被使用。同一条链接出现在太多地方时，会提醒用户和你（邮件和 Telegram），
  或者直接换一条新链接。mihomo 用户还可以开启 **age 加密**：链接给出的是一个上了锁的盒子，只有用户自己的软件能打开，
  而且用的是抗量子加密。
- **登录安全。** 两步验证码、通行密钥（用指纹或面容登录），密码管理器能自动填好表单。设备支持时，通行密钥用抗量子签名。
  注册可以要求邮箱验证码、限定邮箱后缀或邀请码。
- **Telegram 机器人。** 新订单、付款、工单，以及每次管理员或客服登录，都会发消息给管理员。用户绑定 Telegram 后能收到
  自己的提醒。
- **从 Xboard 搬过来。** 一条命令复制用户、套餐、服务器、优惠券、工单和设置。旧的订阅链接和密码照常可用。
- **用起来像苹果的 App。** 浅色和深色，中文和英文。公开页面的 Lighthouse 四项都是 100 分。

## 性能

单个进程、默认 SQLite、10,000 个用户、50 个节点，压测工具与面板在同一台机器上走回环网络（无 TLS、无反向代理），
每个场景 64 个连接（登录 16 个）。数字来自一次真实运行，`make bench` 可以复现。

<p align="center"><img src="docs/perf/benchmark.svg" width="860" alt="每个场景的每秒请求数与 p99 延迟"></p>

| 场景 | 吞吐（req/s） | p99 |
| --- | ---: | ---: |
| 订阅 · v2ray（base64） | 12,802 | 13 ms |
| 订阅 · mihomo + standard 分流规则（18 个规则集） | 12,415 | 14 ms |
| 节点拉用户列表，ETag 命中 → 304 | 174,601 | 2.0 ms |
| 节点拉完整用户列表（10,000 人，gzip） | 81,504 | 4.5 ms |
| 节点上报流量（每次 1,000 人，即每秒约 1,909 万条） | 19,088 | 10 ms |
| 密码登录（argon2id，64 MiB，有意为之的慢） | 84.1 | 226 ms |

测试机：Intel Core i5-13600KF（20 线程）· 47 GB · WSL2 下的 Linux 6.18 · Go 1.27.5 · 2026-12-22 · commit `8badfb1`。
与 2026 年 10 月的版本在同一台机器上对比，流量上报的吞吐约为原来的 5 倍，生成订阅少用 18–27 % 的 CPU。
方法、全部场景（含静态文件）、注意事项和发现见 [docs/perf/README.zh-CN.md](docs/perf/README.zh-CN.md)。

## 截图

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/landing-light.png" alt="首页"></td>
    <td width="50%"><img src="docs/screenshots/landing-dark.png" alt="首页（深色）"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/dashboard-light.png" alt="用户仪表盘"></td>
    <td><img src="docs/screenshots/subscription-profiles-light.png" alt="订阅链接与一键导入"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/subscription-rules-light.png" alt="选择分流规则"></td>
    <td><img src="docs/screenshots/subscription-nodeops-light.png" alt="节点处理与实时预览"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/subscription-age-light.png" alt="访问日志与 age 加密"></td>
    <td><img src="docs/screenshots/shop-light.png" alt="购买套餐"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/admin-dashboard-light.png" alt="管理后台概览"></td>
    <td><img src="docs/screenshots/admin-node-editor-light.png" alt="编辑节点（VLESS REALITY）"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/admin-payments-icons-light.png" alt="支付方式"></td>
    <td><img src="docs/screenshots/admin-dashboard-dark.png" alt="管理后台概览（深色）"></td>
  </tr>
</table>

更多截图（浅色和深色）在 [`docs/screenshots/`](docs/screenshots/)。它们由 `node web/scripts/screenshots.mjs` 对
`scripts/e2e-full.sh` 生成的演示实例截取，只出现 `example.com` 账号。

## 跑起来

用 Docker，不用克隆，也不用编译：

```bash
mkdir ggboard && cd ggboard
curl -fsSLO https://raw.githubusercontent.com/linusxiong/ggboard/main/deploy/docker-compose.prebuilt.yml
curl -fsSL https://raw.githubusercontent.com/linusxiong/ggboard/main/.env.example -o .env
echo 'GGBOARD_VERSION=1.3.0' >> .env       # 镜像 tag：固定到一个发布版本；main 是 main 分支的滚动构建
docker compose -f docker-compose.prebuilt.yml up -d
docker compose -f docker-compose.prebuilt.yml exec ggboard ggboard admin create --email admin@example.com
```

最后一行创建管理员账号，并把密码打印一次。现在面板在 `127.0.0.1:8080` 上，只有这台机器能访问：在前面加一层带 HTTPS
的 nginx 或 Caddy。以后升级时，改 `.env` 里的 `GGBOARD_VERSION`，再 `pull`、`up -d`。

其他安装方式（从源码构建、二进制加 systemd、PostgreSQL 或 MySQL、备份）见 [docs/DEPLOY.zh-CN.md](docs/DEPLOY.zh-CN.md)。

## 接入服务器

1. 在管理后台的 **节点** 里添加服务器，记下它的节点 ID。
2. 在 **系统设置 → 节点通讯** 复制通讯密钥（`server_token`）。也可以给某个节点单独设一个密钥。
3. 把这两样填进服务器上的程序：

**XrayR**（面板类型 `NewV2board`）：

```yaml
Nodes:
  - PanelType: "NewV2board"
    ApiConfig:
      ApiHost: "https://panel.example.com"
      ApiKey: "<server_token>"
      NodeID: 1
      NodeType: Vless        # V2ray | Vless | Trojan | Shadowsocks
      EnableVless: true      # 仅 vless 节点
```

**V2bX**（另外支持 hysteria、hysteria2、tuic、anytls）：

```json
{ "Core": "sing", "ApiHost": "https://panel.example.com", "ApiKey": "<server_token>", "NodeID": 1, "NodeType": "vless" }
```

**soga**（`soga-v1`）：

```bash
soga config type=soga-v1 server_type=vless node_id=1 webapi_url=https://panel.example.com/soga/ webapi_key=<server_token>
```

各自支持哪些协议、完整示例见 [docs/ADMIN_GUIDE.zh-CN.md](docs/ADMIN_GUIDE.zh-CN.md)。

## 从 Xboard 迁移

```bash
ggboard import xboard --dsn "mysql://user:pass@127.0.0.1:3306/xboard" --dry-run   # 演练：所有写入都会回滚
ggboard import xboard --dsn "mysql://user:pass@127.0.0.1:3306/xboard" --with-stats
```

用户、套餐、服务器、优惠券、工单和设置都会搬过来，历史订单不搬。用户的密码和订阅链接不变，服务器的密钥也不变（除非它
短于 16 个字符：这时导入报告会提示你把面板的密钥填到各个服务器上）。详细步骤和迁移后的检查清单见
[docs/IMPORT_XBOARD.md](docs/IMPORT_XBOARD.md)（英文）。

## 文档

| 给谁看 | 看什么 |
| --- | --- |
| 用户 | [用户指南](docs/USER_GUIDE.zh-CN.md)：在各个软件里添加链接、分流规则、age 加密、Telegram、通行密钥 |
| 管理员 | [管理员指南](docs/ADMIN_GUIDE.zh-CN.md)、[部署](docs/DEPLOY.zh-CN.md) |
| 所有人 | [更新日志](CHANGELOG.zh-CN.md)、[安全策略](SECURITY.zh-CN.md) |
| 开发者 | [贡献指南](CONTRIBUTING.zh-CN.md)、[AGENTS.md](AGENTS.md)（开发约定）、[错题本](MISTAKES.md)；英文的[架构](docs/ARCHITECTURE.md)、[API](docs/API.md)、[数据模型](docs/DATA_MODEL.md)、[订阅](docs/SUBSCRIPTION.md)、[节点协议](docs/NODE_PROTOCOLS.md)、[支付](docs/PAYMENTS.md) |

## 开发

```bash
make test                                   # Go 测试
pnpm -C web install && pnpm -C web dev      # 前端开发服务器，/api 转到 :8080
pnpm -C web lint && pnpm -C web typecheck && pnpm -C web test
make e2e                                    # 启动服务并跑端到端检查
make bench                                  # 压测，结果写到 docs/perf/
```

更多见 [CONTRIBUTING.zh-CN.md](CONTRIBUTING.zh-CN.md)。

## 致谢

IP 归属地来自[纯真（CZ88）](https://www.cz88.net/)社区版 IP 库，由 [metowolf/qqwry.dat](https://github.com/metowolf/qqwry.dat)
以 `qqwry.dat` 发布。面板运行时下载到数据目录；本仓库和镜像里都不包含这个文件。

## 许可证

[GPL-3.0](LICENSE)。全部代码都是原创，包括 `web/src/components/effects/` 里的动效。
