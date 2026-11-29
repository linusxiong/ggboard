package epay

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/payment"
	"github.com/linusxiong/ggboard/internal/payment/gateways/gwutil"
)

const mobileUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148"

// apiServer answers every request with respond(form) and records the last form.
func apiServer(t *testing.T, respond func(path string, form url.Values) any) (*httptest.Server, *url.Values) {
	t.Helper()
	var last url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Errorf("request %s %s", r.Method, r.Header.Get("Content-Type"))
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		last = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(respond(r.URL.Path, r.PostForm)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &last
}

func apiReq() payment.PayRequest {
	return payment.PayRequest{TradeNo: tradeNo, TotalAmount: 1234, Subject: tradeNo, NotifyURL: notifyURL, ReturnURL: returnURL,
		ClientIP: "203.0.113.7", UserAgent: mobileUA}
}

func formMap(f url.Values) map[string]string {
	m := map[string]string{}
	for k := range f {
		m[k] = f.Get(k)
	}
	return m
}

func TestAPIModeMD5(t *testing.T) {
	var answer map[string]any
	srv, last := apiServer(t, func(path string, _ url.Values) any {
		if path != "/mapi.php" {
			t.Errorf("path = %s", path)
		}
		return answer
	})
	c := map[string]string{"url": srv.URL, "pid": "1001", "key": key, "type": "wxpay", "mode": "api"}
	gw := &Gateway{Client: srv.Client()}
	for _, tc := range []struct {
		answer map[string]any
		typ    string
		data   string
	}{
		{map[string]any{"code": 1, "trade_no": "x", "payurl": "https://pay.example.com/pay/wxpay/1/"}, payment.PayTypeURL, "https://pay.example.com/pay/wxpay/1/"},
		{map[string]any{"code": "1", "trade_no": "x", "qrcode": "weixin://wxpay/bizpayurl?pr=04IPMKM"}, payment.PayTypeQRCode, "weixin://wxpay/bizpayurl?pr=04IPMKM"},
	} {
		answer = tc.answer
		res, err := gw.Pay(context.Background(), c, apiReq())
		if err != nil || res.Type != tc.typ || res.Data != tc.data {
			t.Fatalf("%v: %+v %v", tc.answer, res, err)
		}
	}
	f := formMap(*last)
	if f["clientip"] != "203.0.113.7" || f["device"] != "mobile" || f["type"] != "wxpay" || f["sign_type"] != "MD5" || f["money"] != "12.34" {
		t.Fatalf("form = %v", f)
	}
	if f["sign"] != Sign(f, key) {
		t.Fatal("form signature")
	}

	// A provider error is shown to the buyer; an urlscheme (mini program) or a non-http link is refused.
	answer = map[string]any{"code": -1, "msg": "支付参数有变化"}
	_, err := gw.Pay(context.Background(), c, apiReq())
	var ue *gwutil.UserError
	if !errors.As(err, &ue) || ue.UserMessage() != "payment provider: 支付参数有变化" {
		t.Fatalf("provider error = %v", err)
	}
	for _, a := range []map[string]any{
		{"code": 1, "urlscheme": "weixin://dl/business/?ticket=x"},
		{"code": 1, "payurl": "javascript:alert(1)"},
		{"code": 1},
		{"code": 0, "payurl": "https://pay.example.com/"},
	} {
		answer = a
		if res, err := gw.Pay(context.Background(), c, apiReq()); err == nil {
			t.Fatalf("%v accepted: %+v", a, res)
		}
	}
}

func TestAPIModeRSA(t *testing.T) {
	at := time.Unix(1764393960, 0)
	fixClock(t, at)
	m, p := rsaKeys(t)
	var answer map[string]string
	signAnswer := func(a map[string]string, key bool) map[string]any {
		k := p
		if !key {
			k = m
		}
		sig, err := gwutil.SignSHA256RSA(k, SignContent(a))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]any{"sign": sig, "sign_type": "RSA"}
		for kk, v := range a {
			if kk == "code" {
				n, _ := strconv.Atoi(v)
				out[kk] = n
				continue
			}
			out[kk] = v
		}
		return out
	}
	platformKey := true
	srv, last := apiServer(t, func(path string, _ url.Values) any {
		if path != "/api/pay/create" {
			t.Errorf("path = %s", path)
		}
		return signAnswer(answer, platformKey)
	})
	c := rsaCfg(t)
	c["url"], c["mode"] = srv.URL, "API"
	gw := &Gateway{Client: srv.Client()}
	ts := strconv.FormatInt(at.Unix(), 10)

	for _, tc := range []struct{ payType, info, want string }{
		{"jump", "https://pay.example.com/pay/1", payment.PayTypeURL},
		{"qrcode", "weixin://wxpay/bizpayurl?pr=04IPMKM", payment.PayTypeQRCode},
		{"html", "<form action='https://pay.example.com'></form>", payment.PayTypeHTML},
	} {
		answer = map[string]string{"code": "0", "trade_no": "2026112913251493077", "pay_type": tc.payType, "pay_info": tc.info, "timestamp": ts}
		res, err := gw.Pay(context.Background(), c, apiReq())
		if err != nil || res.Type != tc.want || res.Data != tc.info {
			t.Fatalf("%s: %+v %v", tc.payType, res, err)
		}
	}
	f := formMap(*last)
	if f["method"] != "web" || f["device"] != "mobile" || f["clientip"] != "203.0.113.7" || f["timestamp"] != ts || f["sign_type"] != "RSA" {
		t.Fatalf("form = %v", f)
	}
	if err := gwutil.VerifySHA256RSA(&m.PublicKey, SignContent(f), f["sign"]); err != nil {
		t.Fatalf("form signature: %v", err)
	}

	// Unsigned by the platform, stale, or a type the panel cannot show: refused.
	answer = map[string]string{"code": "0", "pay_type": "qrcode", "pay_info": "weixin://x", "timestamp": ts}
	platformKey = false
	if _, err := gw.Pay(context.Background(), c, apiReq()); err == nil {
		t.Fatal("response signed with another key accepted")
	}
	platformKey = true
	answer["timestamp"] = strconv.FormatInt(at.Add(-NotifyMaxSkew-time.Second).Unix(), 10)
	if _, err := gw.Pay(context.Background(), c, apiReq()); err == nil {
		t.Fatal("stale response accepted")
	}
	for _, pt := range []string{"jsapi", "app", "urlscheme", "wxapp"} {
		answer = map[string]string{"code": "0", "pay_type": pt, "pay_info": "x", "timestamp": ts}
		var ue *gwutil.UserError
		if _, err := gw.Pay(context.Background(), c, apiReq()); !errors.As(err, &ue) {
			t.Fatalf("%s: %v", pt, err)
		}
	}
}

func TestAPIModeConfig(t *testing.T) {
	gw := &Gateway{}
	md5 := map[string]string{"url": "https://pay.example.com", "pid": "1001", "key": key, "mode": "api"}
	if err := gw.ValidateConfig(md5, "CNY"); err == nil {
		t.Fatal("api mode without a type accepted")
	}
	if _, err := gw.Pay(context.Background(), md5, apiReq()); err == nil {
		t.Fatal("api mode without a type paid")
	}
	md5["type"] = "alipay"
	if err := gw.ValidateConfig(md5, "CNY"); err != nil {
		t.Fatal(err)
	}
	md5["mode"] = "qr"
	if err := gw.ValidateConfig(md5, "CNY"); err == nil {
		t.Fatal("unknown mode accepted")
	}
}

func TestDevice(t *testing.T) {
	for ua, want := range map[string]string{
		"": "pc",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/131.0": "pc",
		mobileUA: "mobile",
		"Mozilla/5.0 (Linux; Android 15) Mobile Safari/537.36":                 "mobile",
		"Mozilla/5.0 (iPhone) Mobile/15E148 MicroMessenger/8.0.50(0x1800322d)": "wechat",
		"Mozilla/5.0 (Linux; Android 15) AlipayClient/10.6.0":                  "alipay",
		"Mozilla/5.0 (iPhone) Mobile/15E148 QQ/9.0.0.0":                        "qq",
	} {
		if got := Device(ua); got != want {
			t.Errorf("Device(%q) = %s, want %s", ua, got, want)
		}
	}
}
