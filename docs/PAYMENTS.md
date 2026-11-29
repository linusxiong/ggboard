# Payments (pluggable gateways)

Package `internal/payment`. Order money flow lives in `internal/service/order` (package `ordersvc`); gateways only
create a payment and verify callbacks. Wire protocols, signatures and test vectors: [`PAYMENTS_GATEWAYS.md`](PAYMENTS_GATEWAYS.md).

## Interface

```go
package payment // internal/payment/gateway.go

type Field struct {
    Key         string   `json:"key"`
    Label       string   `json:"label"`
    Description string   `json:"description,omitempty"`
    Type        string   `json:"type"`              // text | password | number | select | textarea
    Options     []string `json:"options,omitempty"` // suggestions (free text is still accepted)
    Default     string   `json:"default,omitempty"`
    Required    bool     `json:"required"`
}

type PayRequest struct {
    TradeNo     string
    TotalAmount int64     // cents actually charged = order.total_amount + handling_amount
    Currency    string    // settings.currency, e.g. CNY/USD
    Subject     string    // "<app_name> - <plan name>"
    ExpiresAt   time.Time // order.created_at + order_timeout_minutes
    UserID      uint64
    UserEmail   string
    NotifyURL   string // <base>/api/v1/guest/payment/notify/<gateway>/<uuid>
    ReturnURL   string // <base>/api/v1/guest/payment/return/<trade_no> (302 → /orders/<trade_no>)
    ClientIP    string
    UserAgent   string // the buyer's browser (EPay API mode picks the device type from it)
}

type PayResult struct {
    Type string `json:"type"` // "url" (redirect) | "qrcode" (render a QR of Data) | "html" (auto-submitting form)
    Data string `json:"data"`
}

type NotifyResult struct {
    TradeNo    string // our order no
    CallbackNo string // gateway transaction id
    Amount     int64  // required and > 0; site cents, or provider minor units when ValidateAmount is implemented
    Currency   string // provider currency when ValidateAmount is implemented
}

type NotifyResponse struct {
    Status      int
    Body        string
    ContentType string
}

type Gateway interface {
    Name() string    // registry id, e.g. "epay"
    Label() string   // human name
    Fields() []Field // admin form schema
    Pay(ctx context.Context, cfg map[string]string, req PayRequest) (*PayResult, error)
    // Notify verifies the callback:
    //   (res, resp, nil)  verified payment: the caller marks the order paid (idempotent) and then writes resp.
    //   (nil, resp, nil)  verified but not a payment (expired/pending/partial events): the caller only writes resp.
    //   (nil, nil, err)   verification failed: the caller writes 400 text/plain "fail" and logs at WARN.
    Notify(ctx context.Context, cfg map[string]string, r *http.Request) (*NotifyResult, *NotifyResponse, error)
}
```

`payment.Register(gw)` from `init()` (panics on duplicates), `payment.Get(name)`, `payment.List()` / `payment.Names()`
(sorted by name), `payment.FailResponse()` (the 400 `fail` answer). The built-ins live in
`internal/payment/gateways/<name>` and are linked by `internal/payment/gateways/all.go`, which
`cmd/ggboard/plugins_payment.go` blank-imports; shared helpers (HTTP client, signing, amounts) are in
`internal/payment/gateways/gwutil`. `payment.FormatAmount` / `ParseAmount` convert cents ⇄ `"12.34"`.

Optional extensions (duck-typed, no change to the interface):

- `ValidateConfig(cfg map[string]string, siteCurrency string) error` — called by `POST`/`PATCH /admin/payments` after the
  required `Fields()` are checked; its error becomes a 400 on `config` (base-URL checks, key parsing, CNY-only Alipay,
  Stripe currency/rate/method, Coinbase rate for non-USD sites).
- `ValidateAmount(cfg map[string]string, siteCurrency string, expected int64, res *NotifyResult) error` — for
  gateways with currency conversion, recompute the charge from the order's site cents with the same rules as `Pay`
  and require both the reported currency and provider amount to match. Stripe uses its currency's minor units;
  Coinbase uses USDC cents. Other gateways report site cents directly.
- Errors implementing `UserMessage() string` (e.g. `gwutil.UserError`, Stripe `amount_too_small`) are shown to the user
  as the 402 message; every other `Pay` error becomes 402 "payment gateway error" (cause logged at WARN).
- The payment uuid is the last path segment of `PayRequest.NotifyURL` and of the notify request path
  (`gwutil.PaymentUUID`): Stripe and Coinbase put it in the checkout metadata and ack (without paying) events whose
  `payment_uuid` differs, so one provider account can serve several sites/payments.

Admin API: `GET /admin/payments/gateways` returns `{name, label, fields}` per registered gateway (the admin form is
generated from it and pre-fills `Field.Default`); every admin payment response carries `gateway_label` and the
`notify_url` to register with the provider. The admin UI shows built-in gateways in its own language: their name and
each field's label and description come from `web/src/i18n/<locale>/admin-payments.json` (`gateways.<name>`,
`fields.<name>.<key>.label|description`), falling back to the backend text; a new or changed field of a built-in
gateway needs both locales (`internal/payment/gateways` `TestFieldsTranslated` fails otherwise).

## Order lifecycle (`internal/service/order`)

1. `POST /user/orders {plan_id, period, coupon_code?}` → **201** `{trade_no, status}`, all inside one transaction with
   the user row locked and the authenticated account UUID/email/security version rechecked before consuming balance or coupon
   (`POST /user/orders`, `/checkout` and `/coupons/check` share a per-user rate limit → 429):
   - one open order per user (status 0/1) → 409 `conflict` with `errors.trade_no = [<pending trade_no>]`;
   - shop rules: the period must be known and the plan must have `prices[period]` (400 `period`); a plan with invalid GB traffic outside 0..8,589,934,591 is rejected before charging (400 `plan_id`); a hidden plan
     (`show=false`) is 404 unless the buyer holds it; non-holders need `show && sell` (400 `plan_id`) and free
     capacity (`capacity_limit` vs taken seats → 409 "sold out": active holders plus reserved seats, i.e. users with
     an open order (status 0/1) of the plan who are not active holders of it, the buyer excluded on both sides; the
     check runs after a no-op UPDATE locks a capacity-limited plan's row, so concurrent purchases of the last seat
     serialize and one gets 409; a cancelled or timed-out order frees its seat, an active holder's renewal or reset
     takes none); holders need `renew`, and
     hidden/legacy (`sell=false`) plans only while the subscription is active; `reset_traffic` only for an active
     holder;
   - type: 4 reset_traffic; 3 upgrade (another plan while active; needs `plan_change_enable`, else 403); 2 renew (same
     plan, active or one-time); 1 new;
   - pricing (`ComputeQuote`): user `discount` % and coupon (fixed cents or %) both on the plan price, summed and capped
     at the price → `discount_amount`; upgrade credit `surplus_amount` when `surplus_enable` (`ComputeSurplus`: one-time
     plans by unused traffic share of the last one-time order; periodic plans by remaining time share of the current
     plan's orders since its last new/upgrade order, capped at the user's `expired_at`; with no new/upgrade order in
     the panel, i.e. imported from Xboard or set by an administrator, renewals cover the last months before
     `expired_at`), surplus above the price → `refund_amount` (credited on fulfilment). Remaining time or traffic no
     order in the panel paid for is then credited at the current plan's list price: the recurring period with the
     cheapest price per month, pro rata (one-time plans: the one-time price × unused traffic share), less the user's
     `discount`. That estimate only lowers the price, at most to 0, and is never refunded; time an administrator
     added after a purchase in the panel earns nothing. Then the balance pays as much as possible → `balance_amount` (deducted
     now); the rest is `total_amount`. Percentages round half up without integer overflow; a negative stored total is never treated as a free checkout.
   - coupons: `limit_use` is the *remaining* count (Xboard): one use is taken at creation and given back on cancel
     (Xboard never gives it back; changed so that timed-out orders do not burn uses; an imported counter already at the integer maximum stays saturated); `limit_use_with_user` counts the
     user's paid orders with the coupon; dates, plans and periods are enforced.
   - `invite_user_id` = the user's inviter when `total_amount > 0`.
   - `trade_no` = `YYYYMMDDHHMMSS` (server time) + 6 random digits. `total_amount == 0` → paid and fulfilled immediately
     with `callback_no` `free` (nothing to pay) or `balance`; fulfilment rechecks the same account snapshot.
2. `POST /user/orders/:trade_no/checkout {payment_id}` → paid/free orders answer `{type:"paid", data:<trade_no>}`, a
   cancelled order 409; a stale authenticated account snapshot is 401 before starting or claiming a checkout; otherwise `payment_id` is required and the payment must be enabled with a registered gateway
   (400 `payment_id`). `handling_amount = round(total × percent / 100 + fixed)` and `payment_id` are stored
   (409 if the order stopped being pending); an unrepresentable total plus fee is rejected before payment. `gateway.Pay` (30 s timeout) gets `TotalAmount = total + handling`,
   `Subject = "<app_name> - <plan name>"`, `UserEmail` from the account row checked in the checkout transaction, `ExpiresAt = created_at + order_timeout_minutes`,
   `NotifyURL = <notify_domain | app_url | request origin>/api/v1/guest/payment/notify/<gateway>/<uuid>`,
   `ReturnURL = <app_url | request origin>/api/v1/guest/payment/return/<trade_no>`. Set `app_url`: the request-origin
   fallback uses the `Host` header. Response `{type, data}`; the SPA redirects (`url`), renders a QR (`qrcode`) or the
   form (`html`), and polls `GET /user/orders/:trade_no/status`.
3. The gateway calls `ANY /guest/payment/notify/:gateway/:uuid` → look up the payment by uuid, check the gateway match
   (Xboard class names are accepted as `:gateway` aliases, case-insensitive: `EPay`, `EpusdtPay`, `AlipayF2F`,
   `StripeALLInOne` (and the older `StripeAlipay`/`StripeWepay`/`StripeCredit`/`StripeCheckout`), `Coinbase`, `BTCPay`),
   that it is enabled and its gateway registered → `Notify` → `ordersvc.HandleNotify`:
   - unknown/disabled payment, gateway mismatch, unregistered gateway, verification failure → 400 `fail` (WARN/ERROR),
     charged to the caller's per-IP miss bucket (60/min, burst 120; once it is empty the address gets 429 before the
     payment lookup). Verified callbacks are never charged, so gateway retries are not limited;
   - unknown order → acknowledged, ERROR + admin alert (once per payment, `trade_no` and `CallbackNo` within
     `PaymentAlertWindow` = 24 h, per process: after an Xboard import, whose payment uuids and keys are kept but not
     its orders, a replayed genuine notification such as an EPay return URL would otherwise mail on every request);
   - every successful result must report `Amount > 0`; missing/zero/negative amounts fail verification (400);
   - the charge is `total_amount + handling_amount`. When the order's `payment_id` is another method (the buyer paid
     the page of an earlier checkout after switching methods, or two checkouts raced), the payment is charged at the
     resolved payment's own fee (`HandlingAmount(p, total)`): only a checkout can open a page for the order at p's
     merchant account. The reported amount must match the charge, using `ValidateAmount` when implemented; otherwise
     the order is NOT paid, ERROR + admin alert (once per transaction, as for an unknown order), acknowledged;
   - an already-paid order with a different `CallbackNo` (the buyer paid a second checkout page of the order, or the
     order was confirmed by hand) is logged WARN, the admin is alerted "Possible double payment" (once per
     transaction, as above), and the notification is acknowledged; the same applies when such a callback loses the
     claiming update to the one that completed the order. A retry of the completing callback (same `CallbackNo`) is
     acknowledged silently;
   - a verified payment for a cancelled order is NOT dropped: `callback_no` stored, ERROR, admin alerted (once per
     gateway transaction: replays of the same notification are acknowledged without a new alert);
   - otherwise `Paid(tradeNo, callbackNo)` (conditional `status 0 → 3` update + fulfilment in one transaction, idempotent);
     callback fulfilment also compares the `payment_id`, `total_amount` and `handling_amount` read before verification
     in that update and stores the paying method and its fee (`paidVia`), so a concurrent checkout cannot change the
     charge after verification (a change returns 500; the gateway's retry is checked again);
     database errors answer 500 so the gateway retries. The gateway's `NotifyResponse` is written verbatim.
   Admin alerts use the `notify` mail template and go to the first administrator (lowest id).
   `GET /guest/payment/return/:trade_no` drops the gateway's query string and 302s to `<app_url>/orders/<trade_no>`.
4. `fulfil` (same transaction): onetime → plan/group/traffic, `u=d=0`, `expired_at=NULL`; reset_traffic → `u=d=0`;
   periods → plan/group/traffic and `expired_at` = max(now, expired_at) + 1/3/6/12/24/36 calendar months (server time
   zone; upgrades start from now); usage resets for new purchases, upgrades and one-time → periodic switches, renewals
   keep it; speed/device/connection limits (`speed_limit`, `device_limit`, `conn_limit`) from the plan; `next_reset_at` (`usersvc.ComputeNextResetAt`); surplus orders → status 4;
   `refund_amount` → balance; commission computed (`commission_status = 0`). Balance and commission credits that would overflow `int64` roll back instead of wrapping. After commit: `auth.InvalidateUser`,
   `usersvc.InvalidateNodeUsers()`, email `order_paid`.
5. `order_timeout` job (every minute) cancels pending orders older than `order_timeout_minutes`, except orders checked
   out (payment_id set) within the last `ordersvc.CheckoutGrace` (31 min: Stripe sessions live ≥ 30 min, so a payment
   page opened just before the deadline would otherwise turn into "paid after cancel"); checkout refuses (409) orders
   past `created_at + order_timeout_minutes`. User cancellation matches only the user's own order (`user_id` in the
   update) and rechecks the authenticated account snapshot before the balance is touched. Cancel (user, admin or job) returns `balance_amount` to the balance and
   the coupon use; only pending orders can be cancelled (409). Admin `POST /admin/orders/:id/paid` fulfils a pending
   order with `callback_no = "manual"`; `POST /admin/orders` assigns a pending order without discounts, coupon, surplus or balance.
   Administrator order writes recheck the JWT account snapshot and administrator role in their write transaction; a demoted or replaced in-flight session gets 401.

## Commissions

- Computed when an order is paid, on `total_amount` (gateway money; balance and handling fees excluded) when the order
  has `invite_user_id`. Eligibility by the inviter's `commission_type`: 0 system → `commission_first_time_enable` decides
  between "the invitee's first paid order only" and "every order"; 1 period → every order; 2 one-time → first only.
  Rate = inviter `commission_rate`, or `invite_commission` when NULL or 0 (Xboard treats 0 as unset), capped at 100.
- `commission_settle` job (hourly, `ordersvc.SettleCommissions`; tests use `a.Scheduler.RunNow`): with
  `commission_auto_check_enable`, completed orders whose commission has been pending for 72 h (Xboard's refund window,
  `ordersvc.CommissionHold`) are approved (0 → 1); every approved order (1, automatic or admin
  `PATCH /admin/orders/:id {commission_status:1}`) is paid out: with `commission_distribution_enable` the commission is
  split l1/l2/l3 % up the invite chain, otherwise the direct inviter gets 100 %; shares go to `commission_balance` (or
  `balance` when `withdraw_close_enable`), one `commission_logs` row each, order → 2. Admins may set 0, 1 or 3
  (invalid); 2 is only set by settlement and a settled commission cannot change (409).

## Built-in gateways

| name | label | config fields | pay | notify |
| --- | --- | --- | --- | --- |
| `epay` | 易支付 (EPay); also GM Pay v2's EPay endpoint | url, pid, sign_type (`MD5` default / `RSA`), mode (`submit` default / `api`), key (MD5), merchant_private_key + platform_public_key (RSA), type (free text; suggestions alipay/wxpay/qqpay) | MD5: GET `<url>/submit.php?…&sign=md5(sorted k=v + key)&sign_type=MD5`; RSA (Caihong V2): GET `<url>/api/pay/submit?…&timestamp=…&sign=base64(SHA256withRSA)&sign_type=RSA` → `url`; mode `api`: POST `<url>/mapi.php` / `<url>/api/pay/create` with `clientip` and `device` → `url` / `qrcode` / `html` | GET or form POST; refuse a signed string that contains `notify_url=` or `return_url=` (a checkout request, not a callback); verify MD5 (excluding sign/sign_type) or RSA with the platform public key plus `timestamp` within 300 s, `pid`; `trade_status=TRADE_SUCCESS`; respond `success` |
| `epusdt` | Epusdt / BEpusdt (legacy protocol) | api_url, api_token, currency_type (free text, default `usdt.trc20`) | POST `/api/v1/order/create-transaction` JSON `{amount, order_id, notify_url, redirect_url, trade_type, fiat?, signature}` (MD5 of sorted `k=v` + token) → `payment_url` | POST JSON; refuse a signed string that contains `notify_url=` or `redirect_url=`; verify signature, `status==2`; respond `ok` |
| `alipay_f2f` | 支付宝当面付 (Alipay F2F) | app_id, private_key, alipay_public_key, sandbox (`0`/`1`) | `alipay.trade.precreate` (RSA2) → `qrcode` | form POST; verify RSA2 sign, `app_id`; `trade_status` in (TRADE_SUCCESS, TRADE_FINISHED); respond `success` |
| `stripe` | Stripe Checkout | secret_key, webhook_secret, currency, exchange_rate (needed when currency ≠ site currency), payment_methods (`auto`/`card`/`alipay`/`wechat_pay`) | `stripe-go/v87` Checkout Session (`mode=payment`, `client_reference_id=trade_no`, `expires_at`) → `url` | `checkout.session.completed` (paid) + `checkout.session.async_payment_succeeded`, `Stripe-Signature` verified with `WithIgnoreAPIVersionMismatch()`; respond `200 {"received":true}` |
| `coinbase` | Coinbase Business (USDC); Commerce closed 2026-03-31 | api_key_name, api_key_secret, webhook_secret, exchange_rate | Checkouts API `POST /api/v1/checkouts` (CDP ES256 JWT) → hosted `url` | `X-Webhook-Signature` HMAC-SHA256; `checkout.payment.success` + `COMPLETED`; respond `200 ok` |
| `btcpay` | BTCPay Server | server_url, store_id, api_key, webhook_secret | Greenfield `POST /api/v1/stores/{store}/invoices` (`metadata.orderId=trade_no`, `ggboardPayment`/`ggboardBinding`, `expirationMinutes`) → `checkoutLink` | `BTCPay-Sig` HMAC-SHA256; `InvoiceSettled`/`Processing`/`ReceivedPayment`/`PaymentSettled` → GET the invoice, paid only when `status=="Settled"` and its `ggboardBinding` (HMAC over payment uuid, trade_no, amount, currency) matches; respond `200 ok` |

All gateway HTTP calls use one shared `net/http` client (15 s timeout, TLS verification on); Stripe goes through
`stripe-go/v87`. Alipay F2F is CNY-only (config rejected for other site currencies). EPay/Epusdt accept `http://` base
URLs with a WARN; BTCPay requires `https://`. Each gateway has unit tests with `httptest` fixtures and the signature
vectors of `PAYMENTS_GATEWAYS.md`.

## Display icons

A payment's `icon` is display-only and gateway-independent: `""`, `preset:<id>` (16 original marks in
`web/src/components/icons/payments`, e.g. `preset:alipay`, `preset:wechat`, `preset:usdt`), an image URL or one emoji.
The admin console preselects the gateway's default when a payment is created (EPay by its `type`, Epusdt by
`currency_type`, Stripe by `payment_methods`). The accepted values and the default mapping are in
[API.md › Payment icons](API.md#payment-icons); a new gateway needs no icon code (unknown presets render a neutral card glyph).
