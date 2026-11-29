// Package epay implements the 易支付 (Caihong EPay) protocol, also served by GM Pay v2's EPay-compatible
// endpoint (docs/PAYMENTS_GATEWAYS.md §2): MD5-signed submit.php redirect and GET/POST notify, or with
// sign_type RSA the Caihong V2 API (§2.6): SHA256WithRSA-signed api/pay/submit redirect and notify. With mode api
// the order is created server side (mapi.php, or api/pay/create for RSA) and the provider's QR code, page or link
// is shown in the panel (§2.4).
package epay

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/linusxiong/ggboard/internal/payment"
	"github.com/linusxiong/ggboard/internal/payment/gateways/gwutil"
)

// Name is the registry id.
const Name = "epay"

// Sign types (config sign_type).
const (
	SignMD5 = "MD5" // V1: submit.php, MD5 with the merchant key
	SignRSA = "RSA" // V2: api/pay/submit, SHA256WithRSA with the merchant private key / platform public key
)

// Checkout modes (config mode).
const (
	ModeSubmit = "submit" // redirect the buyer to submit.php / api/pay/submit (the provider's cashier)
	ModeAPI    = "api"    // create the order server side (mapi.php / api/pay/create) and show its result in the panel
)

// NotifyMaxSkew is how far a V2 notify timestamp may be from our clock (the Caihong V2 SDK's verify window).
const NotifyMaxSkew = 300 * time.Second

// now is the clock for V2 timestamps (tests replace it).
var now = time.Now

func init() { payment.Register(&Gateway{}) }

// Gateway is the EPay plugin. Client overrides the shared HTTP client of API mode (tests). The zero value is ready
// to use.
type Gateway struct {
	Client *http.Client
}

// Name implements payment.Gateway.
func (*Gateway) Name() string { return Name }

// Label implements payment.Gateway.
func (*Gateway) Label() string { return "易支付 (EPay)" }

// Fields implements payment.Gateway.
func (*Gateway) Fields() []payment.Field {
	return []payment.Field{
		{Key: "url", Label: "网关地址", Type: payment.FieldText, Required: true,
			Description: "Base URL, e.g. https://pay.example.com (no /submit.php or /api/pay/submit, no trailing slash). GM Pay v2: https://<host>/payments/epay/v1/order/create-transaction"},
		{Key: "pid", Label: "商户 ID", Type: payment.FieldText, Required: true, Description: "Merchant id"},
		{Key: "sign_type", Label: "签名方式", Type: payment.FieldSelect, Options: []string{SignMD5, SignRSA}, Default: SignMD5,
			Description: "MD5 = classic EPay (V1, submit.php) with the merchant key; RSA = Caihong EPay V2 API (api/pay/submit, SHA256WithRSA) with the merchant private key and the platform public key"},
		{Key: "key", Label: "商户密钥", Type: payment.FieldPassword, Description: "MD5 key (sign type MD5)"},
		{Key: "merchant_private_key", Label: "商户私钥", Type: payment.FieldTextarea,
			Description: "Sign type RSA: the merchant RSA private key generated in the provider's merchant console (API info), bare base64 or PEM"},
		{Key: "platform_public_key", Label: "平台公钥", Type: payment.FieldTextarea,
			Description: "Sign type RSA: the platform public key shown in the provider's merchant console (API info), bare base64 or PEM"},
		{Key: "mode", Label: "下单方式", Type: payment.FieldSelect, Options: []string{ModeSubmit, ModeAPI}, Default: ModeSubmit,
			Description: "submit = redirect the buyer to the provider's cashier; api = create the order server side (mapi.php, or api/pay/create with RSA) and show the provider's QR code or payment page in the panel. api needs a payment type"},
		{Key: "type", Label: "支付方式", Type: payment.FieldText, Options: []string{"alipay", "wxpay", "qqpay"},
			Description: "alipay / wxpay / qqpay or a provider value such as usdt.tron; empty lets the cashier ask. EPay settles in CNY."},
	}
}

// ValidateConfig checks the base URL and the credentials of the sign type (called by the admin API when a
// payment is saved).
func (*Gateway) ValidateConfig(cfg map[string]string, _ string) error {
	if _, err := gwutil.BaseURL(cfg["url"], Name, true); err != nil {
		return err
	}
	st, err := signType(cfg)
	if err != nil {
		return err
	}
	m, err := mode(cfg)
	if err != nil {
		return err
	}
	if m == ModeAPI && strings.TrimSpace(cfg["type"]) == "" {
		return errors.New("epay: api mode needs a payment type (alipay, wxpay, ...)")
	}
	if st == SignMD5 {
		return gwutil.Required(cfg, Name, "key")
	}
	if _, err := privateKey(cfg); err != nil {
		return err
	}
	_, err = publicKey(cfg)
	return err
}

// signType is the configured sign type: empty (configs saved before V2 support) means MD5.
func signType(cfg map[string]string) (string, error) {
	switch st := strings.ToUpper(strings.TrimSpace(cfg["sign_type"])); st {
	case "", SignMD5:
		return SignMD5, nil
	case SignRSA:
		return SignRSA, nil
	default:
		return "", fmt.Errorf("epay: sign_type must be %s or %s", SignMD5, SignRSA)
	}
}

// mode is the configured checkout mode: empty means submit.
func mode(cfg map[string]string) (string, error) {
	switch m := strings.ToLower(strings.TrimSpace(cfg["mode"])); m {
	case "", ModeSubmit:
		return ModeSubmit, nil
	case ModeAPI:
		return ModeAPI, nil
	default:
		return "", fmt.Errorf("epay: mode must be %s or %s", ModeSubmit, ModeAPI)
	}
}

// Device is the Caihong device type of a buyer's User-Agent (API mode): the provider picks a QR code for pc and
// an H5 or in-app payment for the others.
func Device(ua string) string {
	switch {
	case strings.Contains(ua, "MicroMessenger"):
		return "wechat"
	case strings.Contains(ua, "AlipayClient"):
		return "alipay"
	case strings.Contains(ua, "QQ/"):
		return "qq"
	case strings.Contains(ua, "Mobile"), strings.Contains(ua, "Android"), strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPad"):
		return "mobile"
	default:
		return "pc"
	}
}

func privateKey(cfg map[string]string) (*rsa.PrivateKey, error) {
	k, err := gwutil.ParseRSAPrivateKey(cfg["merchant_private_key"])
	if err != nil {
		return nil, fmt.Errorf("epay: merchant %w", err)
	}
	return k, nil
}

func publicKey(cfg map[string]string) (*rsa.PublicKey, error) {
	k, err := gwutil.ParseRSAPublicKey(cfg["platform_public_key"])
	if err != nil {
		return nil, fmt.Errorf("epay: platform %w", err)
	}
	return k, nil
}

// SignContent is the string both sign types sign: params except sign/sign_type, empty values dropped, sorted,
// raw values.
func SignContent(params map[string]string) string {
	return gwutil.SignString(params, "sign", "sign_type")
}

// Sign returns md5(signString + key) over params except sign/sign_type with empty values dropped.
func Sign(params map[string]string, key string) string {
	return gwutil.MD5Hex(SignContent(params) + key)
}

// Pay implements payment.Gateway: in submit mode it returns the signed submit.php (MD5) or api/pay/submit (RSA) URL,
// in api mode the result of mapi.php (MD5) or api/pay/create (RSA).
func (g *Gateway) Pay(ctx context.Context, cfg map[string]string, req payment.PayRequest) (*payment.PayResult, error) {
	if err := gwutil.Required(cfg, Name, "url", "pid"); err != nil {
		return nil, err
	}
	st, err := signType(cfg)
	if err != nil {
		return nil, err
	}
	m, err := mode(cfg)
	if err != nil {
		return nil, err
	}
	if m == ModeAPI {
		if err := gwutil.Required(cfg, Name, "type"); err != nil {
			return nil, err
		}
	}
	var priv *rsa.PrivateKey
	if st == SignMD5 {
		if err := gwutil.Required(cfg, Name, "key"); err != nil {
			return nil, err
		}
	} else if priv, err = privateKey(cfg); err != nil {
		return nil, err
	}
	if err := gwutil.RequireAmount(Name, req.TotalAmount); err != nil {
		return nil, err
	}
	// A request-derived Host must never inject fields into the raw k=v signature.
	if !gwutil.ValidCallbackURL(req.NotifyURL) || !gwutil.ValidCallbackURL(req.ReturnURL) {
		return nil, errors.New("epay: invalid callback URL")
	}
	base, err := gwutil.BaseURL(cfg["url"], Name, true)
	if err != nil {
		return nil, err
	}
	name := req.Subject
	if name == "" {
		name = req.TradeNo
	}
	params := map[string]string{
		"pid":          strings.TrimSpace(cfg["pid"]),
		"type":         strings.TrimSpace(cfg["type"]),
		"out_trade_no": req.TradeNo,
		"notify_url":   req.NotifyURL,
		"return_url":   req.ReturnURL,
		// The name is "<app_name> - <plan name>"; a raw '&' in it would add a field to the signed string.
		"name":  strings.ReplaceAll(name, "&", "＆"),
		"money": payment.FormatAmount(req.TotalAmount),
	}
	path := "/submit.php"
	if st == SignRSA {
		path = "/api/pay/submit"
		params["timestamp"] = strconv.FormatInt(now().Unix(), 10)
	}
	if m == ModeAPI {
		params["clientip"] = req.ClientIP
		params["device"] = Device(req.UserAgent)
		path = "/mapi.php"
		if st == SignRSA {
			params["method"] = "web"
			path = "/api/pay/create"
		}
	}
	if k := gwutil.SignedSeparator(params); k != "" {
		return nil, fmt.Errorf("epay: %s must not contain '&'", k)
	}
	if st == SignRSA {
		if params["sign"], err = gwutil.SignSHA256RSA(priv, SignContent(params)); err != nil {
			return nil, fmt.Errorf("epay: sign: %w", err)
		}
	} else {
		params["sign"] = Sign(params, cfg["key"])
	}
	params["sign_type"] = st
	q := url.Values{}
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	if m == ModeAPI {
		return g.create(ctx, cfg, st, base+path, q)
	}
	return &payment.PayResult{Type: payment.PayTypeURL, Data: base + path + "?" + q.Encode()}, nil
}

// create posts an API-mode order (§2.4) and maps the provider's answer to a PayResult.
func (g *Gateway) create(ctx context.Context, cfg map[string]string, st, endpoint string, form url.Values) (*payment.PayResult, error) {
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	hreq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	hreq.Header.Set("Accept", "application/json")
	status, raw, err := gwutil.Do(ctx, g.Client, hreq, Name)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))))
	dec.UseNumber()
	var body map[string]any
	if err := dec.Decode(&body); err != nil {
		return nil, fmt.Errorf("epay: invalid response (HTTP %d): %s", status, gwutil.Truncate(string(raw), 200))
	}
	fields := map[string]string{}
	for k, v := range body {
		if s, ok := phpString(v); ok {
			fields[k] = s
		}
	}
	success := "1" // mapi.php
	if st == SignRSA {
		success = "0" // api/pay/create
	}
	if fields["code"] != success {
		msg := strings.TrimSpace(fields["msg"])
		if msg == "" {
			return nil, fmt.Errorf("epay: create order failed (HTTP %d, code %q)", status, fields["code"])
		}
		return nil, &gwutil.UserError{Msg: "payment provider: " + gwutil.Truncate(msg, 200),
			Err: fmt.Errorf("epay: create order failed (code %q)", fields["code"])}
	}
	if st == SignRSA {
		if err := verifyRSA(cfg, fields); err != nil {
			return nil, fmt.Errorf("epay: create order response: %w", err)
		}
		return payResult(fields["pay_type"], fields["pay_info"])
	}
	switch {
	case fields["payurl"] != "":
		return payResult("jump", fields["payurl"])
	case fields["qrcode"] != "":
		return payResult("qrcode", fields["qrcode"])
	case fields["urlscheme"] != "":
		return payResult("urlscheme", fields["urlscheme"])
	}
	return nil, errors.New("epay: create order response has no payurl, qrcode or urlscheme")
}

// payResult maps a Caihong pay_type to what the panel can show. jsapi/app/scan/wxplugin/wxapp need a WeChat or
// app SDK; urlscheme opens a mini program, and the panel only follows http(s) links.
func payResult(payType, info string) (*payment.PayResult, error) {
	info = strings.TrimSpace(info)
	if info == "" {
		return nil, fmt.Errorf("epay: create order response has an empty %s", payType)
	}
	switch payType {
	case "jump":
		if u, err := url.Parse(info); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return nil, errors.New("epay: create order returned a payment link that is not http(s)")
		}
		return &payment.PayResult{Type: payment.PayTypeURL, Data: info}, nil
	case "qrcode":
		return &payment.PayResult{Type: payment.PayTypeQRCode, Data: info}, nil
	case "html":
		return &payment.PayResult{Type: payment.PayTypeHTML, Data: info}, nil
	}
	return nil, &gwutil.UserError{Msg: "this payment method cannot be shown in the panel; ask the administrator to use the redirect checkout mode",
		Err: fmt.Errorf("epay: unsupported pay_type %q", payType)}
}

// phpString renders a decoded JSON value the way PHP's string conversion does for the sign string; ok=false for
// null, arrays and objects, which the Caihong SDK leaves out.
func phpString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case bool:
		if x {
			return "1", true
		}
		return "", true
	default:
		return "", false
	}
}

// verifyRSA checks a V2 signature with the platform public key and the timestamp window (the SDK's verify).
func verifyRSA(cfg map[string]string, params map[string]string) error {
	pub, err := publicKey(cfg)
	if err != nil {
		return err
	}
	if params["sign"] == "" {
		return errors.New("epay: missing sign")
	}
	if err := gwutil.VerifySHA256RSA(pub, SignContent(params), params["sign"]); err != nil {
		return fmt.Errorf("epay: %w", err)
	}
	ts, err := strconv.ParseInt(params["timestamp"], 10, 64)
	if err != nil {
		return errors.New("epay: missing or invalid timestamp")
	}
	if d := now().Sub(time.Unix(ts, 0)); d > NotifyMaxSkew || d < -NotifyMaxSkew {
		return fmt.Errorf("epay: timestamp %d is %s from now", ts, d.Round(time.Second))
	}
	return nil
}

// Notify implements payment.Gateway.
func (*Gateway) Notify(_ context.Context, cfg map[string]string, r *http.Request) (*payment.NotifyResult, *payment.NotifyResponse, error) {
	if err := gwutil.Required(cfg, Name, "pid"); err != nil {
		return nil, nil, err
	}
	st, err := signType(cfg)
	if err != nil {
		return nil, nil, err
	}
	if st == SignMD5 {
		if err := gwutil.Required(cfg, Name, "key"); err != nil {
			return nil, nil, err
		}
	} else if _, err := publicKey(cfg); err != nil {
		return nil, nil, err
	}
	params, err := gwutil.Values(r)
	if err != nil {
		return nil, nil, fmt.Errorf("epay: parse callback: %w", err)
	}
	for key := range params {
		if key == "notify_url" || key == "return_url" || key == "" {
			return nil, nil, errors.New("epay: merchant request is not a payment notification")
		}
		for _, c := range key {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
				return nil, nil, errors.New("epay: invalid callback parameter name")
			}
		}
	}
	if params["sign"] == "" {
		return nil, nil, errors.New("epay: missing sign")
	}
	// The names alone are not enough: a field can hide inside another value of the raw string.
	signed := SignContent(params)
	if gwutil.HasSignedField(signed, "notify_url", "return_url") {
		return nil, nil, errors.New("epay: merchant request is not a payment notification")
	}
	if st == SignRSA {
		// The timestamp is signed, so a stale one is a replay (the buyer gets the same signed query on the return
		// redirect).
		if err := verifyRSA(cfg, params); err != nil {
			return nil, nil, err
		}
	} else if !gwutil.EqualHex(params["sign"], gwutil.MD5Hex(signed+cfg["key"])) {
		return nil, nil, errors.New("epay: signature mismatch")
	}
	if params["pid"] != strings.TrimSpace(cfg["pid"]) {
		return nil, nil, errors.New("epay: pid mismatch")
	}
	ok := gwutil.TextResponse(http.StatusOK, "success")
	if params["trade_status"] != "TRADE_SUCCESS" {
		return nil, ok, nil
	}
	if params["out_trade_no"] == "" || params["trade_no"] == "" {
		return nil, nil, errors.New("epay: missing out_trade_no or trade_no")
	}
	amount, err := gwutil.ParsePaidCents(params["money"])
	if err != nil {
		return nil, nil, err
	}
	return &payment.NotifyResult{TradeNo: params["out_trade_no"], CallbackNo: params["trade_no"], Amount: amount}, ok, nil
}
