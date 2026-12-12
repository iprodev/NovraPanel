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
	data := pageData{W: words, Name: cu.Name, State: words.states[v.State], Kind: stateKind(v.State), Link: link, Open: template.URL(link), Dir: "ltr", Lang: "en", Get: appReleases}
	if fa {
		data.Dir, data.Lang = "rtl", "fa"
	}
	data.Used = amount(v.Used, fa)
	if cu.Quota > 0 {
		data.Quota = amount(cu.Quota, fa)
		data.Left = amount(max(cu.Quota-v.Used, 0), fa)
		share := float64(v.Used) / float64(cu.Quota)
		data.Share = min(100, int(share*100))
		switch {
		case share >= 1:
			data.Level = "bad"
		case share >= 0.9:
			data.Level = "warn"
		}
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
	days := p.usage.days("c:"+cu.ID, 30, time.Now())
	data.Chart, data.Moved = usageChart(days, fa), ""
	var moved int64
	for _, d := range days {
		moved += d.Bytes
	}
	if moved > 0 {
		data.Moved = amount(moved, fa)
		data.From, data.To = dayLabel(days[0].Day, fa), dayLabel(days[len(days)-1].Day, fa)
	} else {
		data.Chart = ""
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

// appReleases is where the Novra app is downloaded.
const appReleases = "https://github.com/iprodev/Novra/releases/latest"

// stateKind is how a customer's state is coloured: live, warn or bad.
func stateKind(state string) string {
	switch state {
	case "active":
		return "live"
	case "disabled":
		return "off"
	}
	return "bad"
}

// usageChart draws what was moved each day as bars, the oldest on the
// left, the tallest day the chart's height.
func usageChart(days []dayBytes, fa bool) template.HTML {
	var most int64
	for _, d := range days {
		most = max(most, d.Bytes)
	}
	if most == 0 || len(days) == 0 {
		return ""
	}
	const w, h, gap = 300.0, 88.0, 2.0
	bar := (w - gap*float64(len(days)-1)) / float64(len(days))
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart" viewBox="0 0 %g %g" role="img" preserveAspectRatio="none" dir="ltr">`, w, h)
	for i, d := range days {
		x := float64(i) * (bar + gap)
		bh := float64(d.Bytes) / float64(most) * (h - 2)
		if d.Bytes > 0 {
			bh = max(bh, 2)
		}
		cls := "day"
		if i == len(days)-1 {
			cls = "day today"
		}
		fmt.Fprintf(&b, `<rect class="%s" x="%.2f" y="%.2f" width="%.2f" height="%.2f" rx="1.5"><title>%s: %s</title></rect>`,
			cls, x, h-bh, bar, max(bh, 0.6), template.HTMLEscapeString(dayLabel(d.Day, fa)), template.HTMLEscapeString(amount(d.Bytes, fa)))
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// dayLabel says a day as "12 Dec", in Persian digits for a Persian page.
func dayLabel(day string, fa bool) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	if fa {
		return digits(t.Format("01/02"), true)
	}
	return t.Format("2 Jan")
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
	Last30, Moved, NothingMoved, Start, Step1, Step1Help, Get, Step2, Step2Help, Step3, Step3Help  string
	states                                                                                         map[string]string
}

func pageWords(fa bool) words {
	if fa {
		return words{
			Title: "حساب نورا", Used: "مصرف شده", Of: "از", Left: "باقی‌مانده", NoLimit: "بی‌محدودیت",
			Ends: "پایان", Never: "بی‌پایان", DaysLeft: "روز مانده", Devices: "دستگاه‌های وصل", Link: "لینک اتصال",
			Open: "افزودن به اپ نورا", Scan: "یا این کد را با اپ نورا روی گوشی دیگری اسکن کنید.", Sub: "لینک اشتراک",
			SubHelp: "اگر این نشانی را در اپ بگذارید، تغییرهای سرور خودکار به اپ می‌رسد.",
			Last30:  "مصرف ۳۰ روز گذشته", Moved: "در این ۳۰ روز", NothingMoved: "در ۳۰ روز گذشته مصرفی نبوده است.",
			Start: "راه‌اندازی در سه قدم", Step1: "نصب اپ نورا", Step1Help: "اپ اندروید را از صفحهٔ انتشار نورا بگیرید. برای بیشتر گوشی‌ها نسخهٔ arm64 درست است.",
			Get: "دریافت نورا", Step2: "افزودن حساب", Step2Help: "روی «افزودن به اپ نورا» بزنید، یا لینک پایین را کپی کنید و در اپ با دکمهٔ + بیفزایید.",
			Step3: "اتصال", Step3Help: "در اپ دکمهٔ بزرگ اتصال را بزنید. نورا خودش راهی را که کار می‌کند پیدا می‌کند.",
			states: map[string]string{"active": "فعال", "expired": "پایان یافته", "used up": "حجم تمام شده", "disabled": "خاموش"},
		}
	}
	return words{
		Title: "Novra account", Used: "Used", Of: "of", Left: "Left", NoLimit: "No limit",
		Ends: "Ends", Never: "Never", DaysLeft: "days left", Devices: "Devices connected", Link: "Your link",
		Open: "Add to the Novra app", Scan: "Or scan this code with the Novra app on another phone.", Sub: "Subscription",
		SubHelp: "Put this address in the app, and changes on the server reach it by themselves.",
		Last30:  "Use in the last 30 days", Moved: "in these 30 days", NothingMoved: "Nothing was used in the last 30 days.",
		Start: "Get connected in three steps", Step1: "Install Novra", Step1Help: "Get the Android app from Novra's releases page. The arm64 build is the one for most phones.",
		Get: "Get Novra", Step2: "Add your account", Step2Help: "Tap “Add to the Novra app”, or copy the link below and add it in the app with the + button.",
		Step3: "Connect", Step3Help: "Tap the big connect button in the app. Novra finds the way that works by itself.",
		states: map[string]string{"active": "Active", "expired": "Ended", "used up": "Used up", "disabled": "Off"},
	}
}

type pageData struct {
	W                                          words
	Lang, Dir, Name, State, Kind, Level        string
	Used, Quota, Left, Ends, DaysLeft, Devices string
	Share                                      int
	Link, Sub, Get                             string
	QR                                         template.URL
	// Open is the link, for the app to open: a scheme of Novra's own.
	Open template.URL
	// Chart is what was moved each day of the last 30; Moved, in all.
	Chart           template.HTML
	Moved, From, To string
}

var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="{{.Lang}}" dir="{{.Dir}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<meta name="color-scheme" content="light dark">
<title>{{.W.Title}} · {{.Name}}</title>
<style>
:root { color-scheme: light dark; --page: #f5f7fb; --card: #fff; --card-2: #f7f8fc; --line: #e1e5f0; --ink: #141b3d; --quiet: #5b6385; --primary: #1e2f7a; --on-primary: #fff; --tonal: #e6eaf7; --on-tonal: #1e2f7a; --track: #e6eaf4; --live: #12a5a0; --live-ink: #0a7671; --live-soft: #e3f4f2; --warn: #e3a21a; --warn-ink: #8a5a00; --warn-soft: #fcf1dc; --bad: #b5312c; --bad-ink: #9b2a25; --bad-soft: #fbe9e8; --off-ink: #4a5170; --off-soft: #eef0f6; --bar-day: #b9c3e6; }
@media (prefers-color-scheme: dark) { :root { --page: #0e1430; --card: #182046; --card-2: #212a55; --line: #262f5e; --ink: #eef1fb; --quiet: #a9b2d6; --primary: #4fd6ce; --on-primary: #0e1430; --tonal: #212a55; --on-tonal: #8ae8e2; --track: #2a3463; --live-ink: #4fd6ce; --live-soft: rgba(18,165,160,.18); --warn-ink: #f2c46b; --warn-soft: rgba(227,162,26,.16); --bad: #e2625c; --bad-ink: #f4a19c; --bad-soft: rgba(181,49,44,.26); --off-ink: #c3cae6; --off-soft: #212a55; --bar-day: #3b4680; } }
* { box-sizing: border-box; }
body { margin: 0; background: var(--page); color: var(--ink); font: 15px/1.6 "Vazirmatn", system-ui, sans-serif; -webkit-text-size-adjust: 100%; }
main { max-width: 480px; margin: 0 auto; padding: 20px 16px 48px; display: grid; gap: 14px; }
header { display: flex; align-items: center; gap: 12px; padding: 4px 2px 6px; }
header svg { width: 48px; height: 48px; flex: none; }
h1 { font-size: 1.35rem; line-height: 1.3; margin: 0; overflow-wrap: anywhere; }
h2 { font-size: 1rem; margin: 0; }
p { margin: 0; }
.tag { display: inline-block; margin-top: 2px; padding: 1px 10px; border-radius: 999px; font-size: .82rem; font-weight: 700; }
.tag.live { background: var(--live-soft); color: var(--live-ink); }
.tag.bad { background: var(--bad-soft); color: var(--bad-ink); }
.tag.off { background: var(--off-soft); color: var(--off-ink); }
.card { background: var(--card); border: 1px solid var(--line); border-radius: 16px; padding: 16px; display: grid; gap: 12px; }
.row { display: flex; justify-content: space-between; align-items: baseline; gap: 12px; }
.quiet { color: var(--quiet); }
.small { font-size: .85rem; }
.big { font-size: 1.6rem; font-weight: 700; line-height: 1.2; }
.bar { height: 8px; border-radius: 4px; background: var(--track); overflow: hidden; }
.bar span { display: block; height: 100%; background: var(--live); border-radius: 4px; }
.bar.warn span { background: var(--warn); }
.bar.bad span { background: var(--bad); }
.rows { display: grid; gap: 8px; border-top: 1px solid var(--line); padding-top: 12px; }
.chart { display: block; width: 100%; height: 88px; }
.chart .day { fill: var(--bar-day); }
.chart .day.today { fill: var(--live); }
.axis { display: flex; justify-content: space-between; direction: ltr; }
ol.steps { list-style: none; margin: 0; padding: 0; display: grid; gap: 14px; counter-reset: step; }
ol.steps li { display: grid; grid-template-columns: 32px 1fr; gap: 4px 12px; counter-increment: step; }
ol.steps li::before { content: counter(step); grid-row: span 3; width: 32px; height: 32px; border-radius: 50%; background: var(--tonal); color: var(--on-tonal); display: grid; place-items: center; font-weight: 700; }
html[lang="fa"] ol.steps li::before { content: counter(step, persian); }
.button { display: block; text-align: center; padding: 12px 16px; border-radius: 12px; background: var(--primary); color: var(--on-primary); font-weight: 700; text-decoration: none; min-height: 44px; }
.button.tonal { background: var(--tonal); color: var(--on-tonal); }
.qr { width: 100%; max-width: 240px; margin: 0 auto; display: block; border-radius: 10px; background: #fff; }
textarea { width: 100%; font: 12px/1.45 ui-monospace, Menlo, monospace; padding: 10px; border-radius: 10px; border: 1px solid var(--line); background: var(--card-2); color: var(--ink); resize: none; direction: ltr; }
.bad-ink { color: var(--bad-ink); } .warn-ink { color: var(--warn-ink); }
</style>
</head>
<body>
<main>
<header>
<svg viewBox="4 4 100 100" aria-hidden="true"><rect x="4" y="4" width="100" height="100" rx="24" fill="#1E2F7A"/><path d="M40,71 L40,38 L68,70 L68,37" fill="none" stroke="#fff" stroke-width="6" stroke-linecap="round" stroke-linejoin="round"/><circle cx="40" cy="71" r="6" fill="#fff"/><circle cx="68" cy="37" r="7.5" fill="#fff"/><circle cx="68" cy="37" r="5" fill="#12A5A0"/></svg>
<div><h1 dir="auto">{{.Name}}</h1><span class="tag {{.Kind}}">{{.State}}</span></div>
</header>

<section class="card" aria-label="{{.W.Title}}">
<div class="row"><span class="quiet">{{.W.Used}}</span><span class="big">{{.Used}}</span></div>
{{if .Quota}}<div class="bar{{if .Level}} {{.Level}}{{end}}"><span style="width: {{.Share}}%"></span></div>{{end}}
<div class="rows">
<div class="row"><span class="quiet">{{.W.Left}}</span><span{{if eq .Level "bad"}} class="bad-ink"{{end}}>{{if .Quota}}{{.Left}} {{.W.Of}} {{.Quota}}{{else}}{{.W.NoLimit}}{{end}}</span></div>
<div class="row"><span class="quiet">{{.W.Ends}}</span><span>{{if .Ends}}<bdi>{{.Ends}}</bdi>{{if .DaysLeft}} · {{.DaysLeft}} {{.W.DaysLeft}}{{end}}{{else}}{{.W.Never}}{{end}}</span></div>
<div class="row"><span class="quiet">{{.W.Devices}}</span><span><bdi>{{.Devices}}</bdi></span></div>
</div>
</section>

<section class="card">
<div class="row"><h2>{{.W.Last30}}</h2>{{if .Moved}}<span class="quiet small">{{.Moved}} {{.W.Moved}}</span>{{end}}</div>
{{if .Chart}}{{.Chart}}<div class="axis quiet small"><span>{{.From}}</span><span>{{.To}}</span></div>{{else}}<p class="quiet">{{.W.NothingMoved}}</p>{{end}}
</section>

<section class="card">
<h2>{{.W.Start}}</h2>
<ol class="steps">
<li><strong>{{.W.Step1}}</strong><p class="quiet small">{{.W.Step1Help}}</p><a class="button tonal" href="{{.Get}}" rel="noopener noreferrer">{{.W.Get}}</a></li>
<li><strong>{{.W.Step2}}</strong><p class="quiet small">{{.W.Step2Help}}</p>{{if .Link}}<a class="button" href="{{.Open}}">{{.W.Open}}</a>{{end}}</li>
<li><strong>{{.W.Step3}}</strong><p class="quiet small">{{.W.Step3Help}}</p></li>
</ol>
</section>

{{if .Link}}<section class="card">
<h2>{{.W.Link}}</h2>
{{if .QR}}<img class="qr" src="{{.QR}}" alt="QR">{{end}}
<p class="quiet small">{{.W.Scan}}</p>
<textarea readonly rows="5" aria-label="{{.W.Link}}">{{.Link}}</textarea>
</section>{{end}}

<section class="card">
<h2>{{.W.Sub}}</h2>
<p class="quiet small">{{.W.SubHelp}}</p>
<textarea readonly rows="2" aria-label="{{.W.Sub}}">{{.Sub}}</textarea>
</section>
</main>
</body>
</html>
`))
