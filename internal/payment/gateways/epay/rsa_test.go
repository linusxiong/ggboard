package epay

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/payment"
	"github.com/linusxiong/ggboard/internal/payment/gateways/gwutil"
)

var (
	keysOnce           sync.Once
	merchant, platform *rsa.PrivateKey
)

// rsaKeys returns the merchant and platform key pairs (generated once; 2048 bits is the minimum accepted).
func rsaKeys(t *testing.T) (*rsa.PrivateKey, *rsa.PrivateKey) {
	t.Helper()
	keysOnce.Do(func() {
		var err error
		if merchant, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			panic(err)
		}
		if platform, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			panic(err)
		}
	})
	return merchant, platform
}

// bare is the key form the Caihong merchant console shows: base64 DER without PEM armour.
func barePrivate(t *testing.T, k *rsa.PrivateKey) string {
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

func barePublic(t *testing.T, k *rsa.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

func rsaCfg(t *testing.T) map[string]string {
	m, p := rsaKeys(t)
	return map[string]string{
		"url": "https://pay.example.com/", "pid": "1001", "sign_type": "RSA", "type": "wxpay",
		"merchant_private_key": barePrivate(t, m), "platform_public_key": barePublic(t, &p.PublicKey),
	}
}

func fixClock(t *testing.T, at time.Time) {
	t.Helper()
	old := now
	now = func() time.Time { return at }
	t.Cleanup(func() { now = old })
}

func TestRSAPay(t *testing.T) {
	at := time.Unix(1721206072, 0)
	fixClock(t, at)
	m, _ := rsaKeys(t)
	res, err := (&Gateway{}).Pay(context.Background(), rsaCfg(t), payment.PayRequest{
		TradeNo: tradeNo, TotalAmount: 1234, Subject: "Site - Pro & Max", NotifyURL: notifyURL, ReturnURL: returnURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Type != payment.PayTypeURL || !strings.HasPrefix(res.Data, "https://pay.example.com/api/pay/submit?") {
		t.Fatalf("result = %+v", res)
	}
	u, err := url.Parse(res.Data)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	params := map[string]string{}
	for k := range q {
		params[k] = q.Get(k)
	}
	if params["sign_type"] != "RSA" || params["timestamp"] != "1721206072" || params["type"] != "wxpay" ||
		params["money"] != "12.34" || params["pid"] != "1001" || params["name"] != "Site - Pro ＆ Max" {
		t.Fatalf("query = %v", params)
	}
	want := "money=12.34&name=Site - Pro ＆ Max&notify_url=" + notifyURL + "&out_trade_no=" + tradeNo +
		"&pid=1001&return_url=" + returnURL + "&timestamp=1721206072&type=wxpay"
	if got := SignContent(params); got != want {
		t.Fatalf("sign string\n got %s\nwant %s", got, want)
	}
	if err := gwutil.VerifySHA256RSA(&m.PublicKey, want, params["sign"]); err != nil {
		t.Fatalf("merchant signature: %v", err)
	}

	// An empty type is left out, so the provider's cashier asks.
	c := rsaCfg(t)
	c["type"] = ""
	res, err = (&Gateway{}).Pay(context.Background(), c, payment.PayRequest{TradeNo: tradeNo, TotalAmount: 1, NotifyURL: notifyURL, ReturnURL: returnURL})
	if err != nil {
		t.Fatal(err)
	}
	if u, err := url.Parse(res.Data); err != nil || u.Query().Has("type") {
		t.Fatalf("empty type sent: %s (%v)", res.Data, err)
	}
	c["merchant_private_key"] = "not a key"
	if _, err := (&Gateway{}).Pay(context.Background(), c, payment.PayRequest{TradeNo: tradeNo, TotalAmount: 1, NotifyURL: notifyURL, ReturnURL: returnURL}); err == nil {
		t.Fatal("bad private key must fail")
	}
}

// rsaNotify builds a V2 notify signed with key (the platform's, unless a test forges it).
func rsaNotify(t *testing.T, key *rsa.PrivateKey, ts time.Time, edit func(map[string]string)) *http.Request {
	t.Helper()
	p := map[string]string{
		"pid": "1001", "trade_no": "2026112913251493077", "out_trade_no": tradeNo, "api_trade_no": "4200001234567890",
		"type": "wxpay", "trade_status": "TRADE_SUCCESS", "addtime": "2026-11-29 13:25:14", "endtime": "2026-11-29 13:26:00",
		"name": "Site - Pro", "money": "12.34", "buyer": "o1234567890", "timestamp": strconv.FormatInt(ts.Unix(), 10),
	}
	if edit != nil {
		edit(p)
	}
	sig, err := gwutil.SignSHA256RSA(key, SignContent(p))
	if err != nil {
		t.Fatal(err)
	}
	q := url.Values{}
	for k, v := range p {
		q.Set(k, v)
	}
	q.Set("sign", sig)
	q.Set("sign_type", "RSA")
	return httptest.NewRequest(http.MethodGet, "/notify?"+q.Encode(), nil)
}

func TestRSANotify(t *testing.T) {
	at := time.Unix(1764393960, 0)
	fixClock(t, at)
	m, p := rsaKeys(t)
	gw, cfg := &Gateway{}, rsaCfg(t)

	res, resp, err := gw.Notify(context.Background(), cfg, rsaNotify(t, p, at.Add(-time.Minute), nil))
	if err != nil || res == nil || resp.Body != "success" || resp.Status != http.StatusOK {
		t.Fatalf("notify = %+v %+v %v", res, resp, err)
	}
	if res.TradeNo != tradeNo || res.CallbackNo != "2026112913251493077" || res.Amount != 1234 {
		t.Fatalf("result = %+v", res)
	}

	// Verified but not a success: acknowledged without a payment.
	res, resp, err = gw.Notify(context.Background(), cfg, rsaNotify(t, p, at, func(m map[string]string) { m["trade_status"] = "WAIT_BUYER_PAY" }))
	if err != nil || res != nil || resp.Body != "success" {
		t.Fatalf("pending = %+v %+v %v", res, resp, err)
	}

	for name, r := range map[string]*http.Request{
		// Signed with the merchant key, e.g. a checkout URL's own signature.
		"merchant key": rsaNotify(t, m, at, nil),
		"stale":        rsaNotify(t, p, at.Add(-NotifyMaxSkew-time.Second), nil),
		"future":       rsaNotify(t, p, at.Add(NotifyMaxSkew+time.Second), nil),
		"no timestamp": rsaNotify(t, p, at, func(m map[string]string) { delete(m, "timestamp") }),
		"other pid":    rsaNotify(t, p, at, func(m map[string]string) { m["pid"] = "1002" }),
		"merchant req": rsaNotify(t, p, at, func(m map[string]string) { m["type"] = "x&notify_url=" + notifyURL }),
	} {
		if res, _, err := gw.Notify(context.Background(), cfg, r); err == nil || res != nil {
			t.Fatalf("%s accepted: %+v", name, res)
		}
	}

	// A tampered amount breaks the signature.
	r := rsaNotify(t, p, at, nil)
	q := r.URL.Query()
	q.Set("money", "0.01")
	r = httptest.NewRequest(http.MethodGet, "/notify?"+q.Encode(), nil)
	if _, _, err := gw.Notify(context.Background(), cfg, r); err == nil {
		t.Fatal("tampered money accepted")
	}

	// An MD5 callback does not pass an RSA payment, and an RSA callback does not pass an MD5 one.
	md5Req := httptest.NewRequest(http.MethodGet, "/notify?"+notifyParams().Encode(), nil)
	if _, _, err := gw.Notify(context.Background(), cfg, md5Req); err == nil {
		t.Fatal("MD5 callback accepted by an RSA payment")
	}
	md5Cfg := map[string]string{"url": "https://pay.example.com", "pid": "1001", "key": key}
	if _, _, err := gw.Notify(context.Background(), md5Cfg, rsaNotify(t, p, at, nil)); err == nil {
		t.Fatal("RSA callback accepted by an MD5 payment")
	}
}

func TestRSAValidateConfig(t *testing.T) {
	gw := &Gateway{}
	cfg := rsaCfg(t)
	if err := gw.ValidateConfig(cfg, "CNY"); err != nil {
		t.Fatalf("valid: %v", err)
	}
	// PEM armour (PKCS#1 private key) is accepted too.
	m, _ := rsaKeys(t)
	pemCfg := rsaCfg(t)
	pemCfg["sign_type"] = "rsa"
	pemCfg["merchant_private_key"] = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(m)}))
	if err := gw.ValidateConfig(pemCfg, "CNY"); err != nil {
		t.Fatalf("PEM: %v", err)
	}
	for name, edit := range map[string]func(map[string]string){
		"no private key": func(c map[string]string) { delete(c, "merchant_private_key") },
		"no public key":  func(c map[string]string) { delete(c, "platform_public_key") },
		"swapped keys": func(c map[string]string) {
			c["merchant_private_key"], c["platform_public_key"] = c["platform_public_key"], c["merchant_private_key"]
		},
		"unknown sign":     func(c map[string]string) { c["sign_type"] = "SHA1" },
		"md5 without key":  func(c map[string]string) { c["sign_type"] = "MD5" },
		"empty is md5 too": func(c map[string]string) { c["sign_type"] = "" },
	} {
		c := rsaCfg(t)
		edit(c)
		if err := gw.ValidateConfig(c, "CNY"); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}
