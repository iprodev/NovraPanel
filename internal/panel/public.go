// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"rsc.io/qr"
)

// A customer's page is at /SUB_PATH/TOKEN: what they used, what is left,
// until when, and their link with its QR code. Asked for by an app rather
// than a browser (no text/html in Accept), the same address gives the
// link alone, with what is used and left in the headers subscription
// clients read: the address is the customer's subscription.

// publicHandler serves the customers' pages under the secret path sub.
func (p *Panel) publicHandler(w http.ResponseWriter, r *http.Request, token string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	cu, err := p.customers.ByToken(token)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	p.fresh(r.Context())
	v := p.customerView(cu, p.serverNames())
	link, linkErr := p.customerLink(r.Context(), cu)
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	expire := int64(0)
	if !v.ExpiresAt.IsZero() {
		expire = v.ExpiresAt.Unix()
	}
	h.Set("Subscription-Userinfo", fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d", v.Up, v.Down, cu.Quota, expire))
	h.Set("Profile-Update-Interval", "6")
	h.Set("Profile-Title", "base64:"+base64.StdEncoding.EncodeToString([]byte(cu.Name)))
	if !strings.Contains(r.Header.Get("Accept"), "text/html") {
		if linkErr != nil {
			http.Error(w, "the link cannot be made now: "+linkErr.Error(), http.StatusServiceUnavailable)
			return
		}
		h.Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, link)
		return
	}
	fa := !strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "en")
	words := pageWords(fa)
	data := pageData{W: words, Name: cu.Name, State: words.states[v.State], Bad: v.State != "active", Link: link, Open: template.URL(link), Dir: "ltr", Lang: "en"}
	if fa {
		data.Dir, data.Lang = "rtl", "fa"
	}
	data.Used = amount(v.Used, fa)
	if cu.Quota > 0 {
		data.Quota = amount(cu.Quota, fa)
		data.Left = amount(max(cu.Quota-v.Used, 0), fa)
		data.Share = min(100, int(float64(v.Used)/float64(cu.Quota)*100))
	}
	if !v.ExpiresAt.IsZero() {
		days := int(time.Until(v.ExpiresAt).Hours() / 24)
		data.Ends = v.ExpiresAt.UTC().Format("2006-01-02")
		if days >= 0 {
			data.DaysLeft = digits(fmt.Sprint(days), fa)
		}
	}
	if cu.Devices > 0 {
		data.Devices = digits(fmt.Sprintf("%d / %d", len(v.Online), cu.Devices), fa)
	} else {
		data.Devices = digits(fmt.Sprint(len(v.Online)), fa)
	}
	if link != "" {
		if code, err := qr.Encode(link, qr.L); err == nil {
			data.QR = template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(qrSVG(code)))
		}
	}
	data.Sub = "https://" + r.Host + r.URL.Path
	if r.TLS == nil && r.Header.Get("X-Forwarded-Proto") != "https" {
		data.Sub = "http://" + r.Host + r.URL.Path
	}
	if pin := p.pin(); pin != "" {
		data.Sub += "#pin=" + pin
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	pageTemplate.Execute(w, data)
}

// qrSVG draws a QR code, with a quiet zone of four modules.
func qrSVG(c *qr.Code) []byte {
	var b bytes.Buffer
	n := c.Size + 8
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="%d" height="%d" fill="#fff"/><path fill="#141b3d" d="`, n, n, n, n)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if c.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+4, y+4)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.Bytes()
}

// amount says bytes as quotas are given, in powers of 1000.
func amount(n int64, fa bool) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, i := float64(n), 0
	for v >= 1000 && i < len(units)-1 {
		v /= 1000
		i++
	}
	s := fmt.Sprintf("%.1f", v)
	if i == 0 || v >= 100 {
		s = fmt.Sprintf("%.0f", v)
	}
	return digits(s, fa) + " " + units[i]
}

// digits writes a number in Persian digits for a Persian page.
func digits(s string, fa bool) string {
	if !fa {
		return s
	}
	return strings.NewReplacer("0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴", "5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹", ".", "٫").Replace(s)
}

type words struct {
	Title, Used, Of, Left, NoLimit, Ends, Never, DaysLeft, Devices, Link, Open, Scan, Sub, SubHelp string
	states                                                                                         map[string]string
}

func pageWords(fa bool) words {
	if fa {
		return words{
			Title: "حساب نورا", Used: "مصرف شده", Of: "از", Left: "باقی‌مانده", NoLimit: "بی‌محدودیت",
			Ends: "پایان", Never: "بی‌پایان", DaysLeft: "روز مانده", Devices: "دستگاه‌های وصل", Link: "لینک اتصال",
			Open: "باز کردن در اپ نورا", Scan: "این کد را با اپ نورا اسکن کنید.", Sub: "لینک اشتراک",
			SubHelp: "اگر این نشانی را در اپ بگذارید، تغییرهای سرور خودکار به اپ می‌رسد.",
			states:  map[string]string{"active": "فعال", "expired": "پایان یافته", "used up": "حجم تمام شده", "disabled": "خاموش"},
		}
	}
	return words{
		Title: "Novra account", Used: "Used", Of: "of", Left: "Left", NoLimit: "No limit",
		Ends: "Ends", Never: "Never", DaysLeft: "days left", Devices: "Devices connected", Link: "Your link",
		Open: "Open in the Novra app", Scan: "Scan this code with the Novra app.", Sub: "Subscription",
		SubHelp: "Put this address in the app, and changes on the server reach it by themselves.",
		states:  map[string]string{"active": "Active", "expired": "Ended", "used up": "Used up", "disabled": "Off"},
	}
}

type pageData struct {
	W                                          words
	Lang, Dir, Name, State                     string
	Bad                                        bool
	Used, Quota, Left, Ends, DaysLeft, Devices string
	Share                                      int
	Link, Sub                                  string
	QR                                         template.URL
	// Open is the link, for the app to open: a scheme of Novra's own.
	Open template.URL
}

var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="{{.Lang}}" dir="{{.Dir}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{.W.Title}} · {{.Name}}</title>
<style>
:root { color-scheme: light dark; --page: #f6f7fb; --card: #fff; --ink: #141b3d; --quiet: #5f6788; --line: #dde1ee; --lajvard: #1e2f7a; --live: #12a5a0; --over: #b5312c; }
@media (prefers-color-scheme: dark) { :root { --page: #0e1433; --card: #161e48; --ink: #e8ebf7; --quiet: #9aa2c4; --line: #2a3466; --lajvard: #aebbff; --live: #4fd1cb; --over: #e2645f; } }
* { box-sizing: border-box; }
body { margin: 0; background: var(--page); color: var(--ink); font: 16px/1.6 system-ui, "Vazirmatn", sans-serif; }
main { max-width: 460px; margin: 0 auto; padding: 24px 16px 48px; display: grid; gap: 16px; }
header { display: flex; align-items: center; gap: 12px; }
header svg { width: 44px; height: 44px; flex: none; }
h1 { font-size: 1.3rem; margin: 0; }
.state { font-weight: 700; color: var(--live); }
.state.bad { color: var(--over); }
.card { background: var(--card); border: 1.5px solid var(--line); border-radius: 14px; padding: 16px; display: grid; gap: 10px; }
.row { display: flex; justify-content: space-between; gap: 12px; }
.quiet { color: var(--quiet); }
.big { font-size: 1.5rem; font-weight: 700; }
.bar { height: 10px; border-radius: 5px; background: var(--line); overflow: hidden; }
.bar span { display: block; height: 100%; background: var(--live); }
.qr { width: 100%; max-width: 300px; margin: 0 auto; display: block; border-radius: 8px; }
textarea { width: 100%; font: 12px/1.4 ui-monospace, monospace; padding: 8px; border-radius: 8px; border: 1.5px solid var(--line); background: var(--page); color: var(--ink); resize: none; direction: ltr; }
a.button { display: block; text-align: center; padding: 12px; border-radius: 10px; background: var(--lajvard); color: var(--page); font-weight: 700; text-decoration: none; }
</style>
</head>
<body>
<main>
<header>
<svg viewBox="0 0 108 108" aria-hidden="true"><rect width="108" height="108" rx="24" fill="#1E2F7A"/><path d="M40,71 L40,38 L68,70 L68,37" fill="none" stroke="#fff" stroke-width="6" stroke-linecap="round" stroke-linejoin="round"/><circle cx="40" cy="71" r="6" fill="#fff"/><circle cx="68" cy="37" r="7.5" fill="#fff"/><circle cx="68" cy="37" r="5" fill="#12A5A0"/></svg>
<div><h1 dir="auto">{{.Name}}</h1><div class="state{{if .Bad}} bad{{end}}">{{.State}}</div></div>
</header>
<section class="card">
<div class="row"><span class="quiet">{{.W.Used}}</span><span class="big">{{.Used}}</span></div>
{{if .Quota}}<div class="bar"><span style="width: {{.Share}}%"></span></div>
<div class="row"><span class="quiet">{{.W.Left}}</span><span>{{.Left}} {{.W.Of}} {{.Quota}}</span></div>{{else}}<div class="row"><span class="quiet">{{.W.Left}}</span><span>{{.W.NoLimit}}</span></div>{{end}}
<div class="row"><span class="quiet">{{.W.Ends}}</span><span>{{if .Ends}}<bdi>{{.Ends}}</bdi>{{if .DaysLeft}} ({{.DaysLeft}} {{.W.DaysLeft}}){{end}}{{else}}{{.W.Never}}{{end}}</span></div>
<div class="row"><span class="quiet">{{.W.Devices}}</span><span><bdi>{{.Devices}}</bdi></span></div>
</section>
{{if .Link}}<section class="card">
<strong>{{.W.Link}}</strong>
{{if .QR}}<img class="qr" src="{{.QR}}" alt="QR">{{end}}
<p class="quiet">{{.W.Scan}}</p>
<a class="button" href="{{.Open}}">{{.W.Open}}</a>
<textarea readonly rows="5">{{.Link}}</textarea>
</section>{{end}}
<section class="card">
<strong>{{.W.Sub}}</strong>
<p class="quiet">{{.W.SubHelp}}</p>
<textarea readonly rows="2">{{.Sub}}</textarea>
</section>
</main>
</body>
</html>
`))
