package email

import (
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
	"time"
)

// istZone is a fixed IST offset so email timestamps never depend on tzdata
// being present in the runtime environment.
var istZone = time.FixedZone("IST", 5*60*60+30*60)

// emailTimeFormat renders a friendly timestamp, e.g. "23 Dec 2026, 02:21 pm".
const emailTimeFormat = "02 Jan 2006, 03:04 pm"

// ---- View data ----

type alertOutage struct {
	Date  string
	Time  string
	Place string
	Areas string
	Work  string
}

type alertLocation struct {
	Name    string
	Area    string
	Label   string
	Summary string
	Outages []alertOutage
}

type alertData struct {
	Preheader string
	Headline  string
	Intro     string
	Date      string
	Locations []alertLocation
	PortalURL string
	SentAt    string
}

type testData struct {
	Preheader string
	Areas     string
	Location  string
	PortalURL string
	CheckTime string
	SentAt    string
}

// ---- HTML templates (table-based, inline CSS, Gmail-safe) ----

var alertHTMLTmpl = htmltemplate.Must(htmltemplate.New("alert_html").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="x-apple-disable-message-reformatting">
<title>{{.Headline}}</title>
</head>
<body style="margin:0;padding:0;background-color:#eef0f3;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="display:none;max-height:0;max-width:0;overflow:hidden;opacity:0;color:#eef0f3;font-size:1px;line-height:1px;">{{.Preheader}}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#eef0f3;">
<tr><td align="center" style="padding:30px 12px 42px;">
<table role="presentation" width="600" cellpadding="0" cellspacing="0" border="0" style="width:100%;max-width:600px;background-color:#ffffff;border-radius:16px;overflow:hidden;border:1px solid #e3e6ea;box-shadow:0 12px 32px rgba(16,31,51,0.08);">

<!-- Header -->
<tr><td style="background-color:#0b1a2c;padding:22px 32px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0"><tr>
<td width="42" valign="middle">
<div style="width:38px;height:38px;line-height:38px;border-radius:10px;background-color:#f2a10b;color:#20150a;font-size:20px;font-weight:700;text-align:center;">&#9889;</div>
</td>
<td valign="middle" style="padding-left:12px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="font-size:16px;line-height:20px;font-weight:700;color:#ffffff;letter-spacing:-0.2px;">EB Shutdown Notifier</div>
<div style="font-size:10px;line-height:14px;font-weight:600;color:#93a7be;letter-spacing:1.6px;text-transform:uppercase;padding-top:3px;">TANGEDCO &middot; Salem</div>
</td>
<td align="right" valign="middle">
<span style="display:inline-block;padding:5px 11px;border-radius:999px;background-color:#3b2900;color:#ffc24a;font-size:10px;line-height:14px;font-weight:700;letter-spacing:0.8px;text-transform:uppercase;">Shutdown alert</span>
</td>
</tr></table>
</td></tr>

<!-- Headline -->
<tr><td style="padding:30px 32px 4px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="font-size:11px;line-height:16px;font-weight:700;letter-spacing:1.4px;text-transform:uppercase;color:#b45309;">Power shutdown notice</div>
<h1 style="margin:10px 0 8px;font-size:27px;line-height:1.22;font-weight:700;letter-spacing:-0.6px;color:#0e1b2c;">{{.Headline}}</h1>
<p style="margin:0;font-size:15px;line-height:1.6;color:#42536a;">{{.Intro}}</p>
</td></tr>

{{range .Locations}}
<!-- Location card -->
<tr><td style="padding:22px 32px 0;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="width:100%;background-color:#fffaf1;border:1px solid #f0ddb8;border-radius:12px;">
<tr><td style="padding:15px 18px 12px;border-bottom:1px solid #f2e4c8;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="font-size:16px;line-height:21px;font-weight:700;color:#1a2433;">{{.Name}}{{if .Area}} &middot; {{.Area}}{{end}}</div>
<div style="font-size:11px;line-height:16px;color:#8a6a2f;padding-top:3px;">{{.Label}}</div>
</td></tr>
<tr><td style="padding:14px 18px 6px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="font-size:13px;line-height:1.55;color:#42536a;padding-bottom:6px;">{{.Summary}}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
{{range .Outages}}
<tr><td style="padding:11px 0;border-top:1px solid #f2e4c8;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0"><tr>
<td valign="top" style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="font-size:13px;line-height:19px;font-weight:700;color:#0e1b2c;">{{.Date}}{{if .Time}} &middot; {{.Time}}{{end}}</div>
{{if .Place}}<div style="font-size:12px;line-height:17px;color:#6b7788;padding-top:2px;">{{.Place}}</div>{{end}}
</td>
</tr></table>
{{if .Areas}}<div style="font-size:13px;line-height:1.55;color:#1f2c3d;padding-top:5px;"><span style="font-size:10px;font-weight:700;letter-spacing:1px;text-transform:uppercase;color:#9a6a14;">Affected areas</span><br>{{.Areas}}</div>{{end}}
{{if .Work}}<div style="font-size:12px;line-height:1.5;color:#6b7788;padding-top:4px;">Work: {{.Work}}</div>{{end}}
</td></tr>
{{end}}
</table>
</td></tr>
</table>
</td></tr>
{{end}}

<!-- Reference details -->
<tr><td style="padding:22px 32px 2px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<tr>
<td width="38%" style="padding:11px 0;border-top:1px solid #e8ebef;border-bottom:1px solid #e8ebef;font-size:13px;line-height:18px;color:#7a8798;">Detected at</td>
<td style="padding:11px 0;border-top:1px solid #e8ebef;border-bottom:1px solid #e8ebef;font-size:14px;line-height:19px;font-weight:600;color:#16202e;">{{.SentAt}} IST</td>
</tr>
<tr>
<td style="padding:11px 0;border-bottom:1px solid #e8ebef;font-size:13px;line-height:18px;color:#7a8798;">Official source</td>
<td style="padding:11px 0;border-bottom:1px solid #e8ebef;font-size:14px;line-height:19px;font-weight:600;"><a href="{{.PortalURL}}" style="color:#0e5fb0;text-decoration:underline;">TNPDCL planned outage portal &rarr;</a></td>
</tr>
</table>
</td></tr>

<!-- CTA -->
<tr><td style="padding:24px 32px 6px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<a href="{{.PortalURL}}" style="display:inline-block;background-color:#0b1a2c;color:#ffffff;text-decoration:none;font-size:14px;line-height:18px;font-weight:700;padding:13px 24px;border-radius:10px;">Verify on the official TNPDCL portal &rarr;</a>
</td></tr>

<!-- Footer -->
<tr><td style="padding:22px 32px 28px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="border-top:1px solid #e8ebef;padding-top:16px;font-size:12px;line-height:1.7;color:#8592a3;">
This is an automated alert from <strong style="color:#5b6979;">EB Shutdown Notifier</strong>.<br>
Always confirm with the official TNPDCL portal before making plans. The official lookup page asks for an image CAPTCHA; this notifier never bypasses CAPTCHAs and reads a public outage feed.<br>
<span style="color:#a3aebb;">Sent {{.SentAt}} IST &middot; {{.Date}}</span>
</div>
</td></tr>

</table>
<div style="max-width:600px;margin:14px auto 0;padding:0 12px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;font-size:11px;line-height:1.6;color:#98a3b1;text-align:center;">You are receiving this because you are on the EB shutdown alert list.</div>
</td></tr>
</table>
</body>
</html>`))

var testHTMLTmpl = htmltemplate.Must(htmltemplate.New("test_html").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="x-apple-disable-message-reformatting">
<title>Test email — EB Shutdown Notifier</title>
</head>
<body style="margin:0;padding:0;background-color:#eef0f3;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="display:none;max-height:0;max-width:0;overflow:hidden;opacity:0;color:#eef0f3;font-size:1px;line-height:1px;">{{.Preheader}}</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#eef0f3;">
<tr><td align="center" style="padding:30px 12px 42px;">
<table role="presentation" width="600" cellpadding="0" cellspacing="0" border="0" style="width:100%;max-width:600px;background-color:#ffffff;border-radius:16px;overflow:hidden;border:1px solid #e3e6ea;box-shadow:0 12px 32px rgba(16,31,51,0.08);">

<!-- Header -->
<tr><td style="background-color:#0b1a2c;padding:22px 32px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0"><tr>
<td width="42" valign="middle">
<div style="width:38px;height:38px;line-height:38px;border-radius:10px;background-color:#f2a10b;color:#20150a;font-size:20px;font-weight:700;text-align:center;">&#9889;</div>
</td>
<td valign="middle" style="padding-left:12px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="font-size:16px;line-height:20px;font-weight:700;color:#ffffff;letter-spacing:-0.2px;">EB Shutdown Notifier</div>
<div style="font-size:10px;line-height:14px;font-weight:600;color:#93a7be;letter-spacing:1.6px;text-transform:uppercase;padding-top:3px;">TANGEDCO &middot; Salem</div>
</td>
<td align="right" valign="middle">
<span style="display:inline-block;padding:5px 11px;border-radius:999px;background-color:#0f3d2e;color:#7ee2b8;font-size:10px;line-height:14px;font-weight:700;letter-spacing:0.8px;text-transform:uppercase;">Test email</span>
</td>
</tr></table>
</td></tr>

<!-- Headline -->
<tr><td style="padding:32px 32px 6px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="font-size:11px;line-height:16px;font-weight:700;letter-spacing:1.4px;text-transform:uppercase;color:#16794c;">Delivery confirmed</div>
<h1 style="margin:10px 0 10px;font-size:27px;line-height:1.22;font-weight:700;letter-spacing:-0.6px;color:#0e1b2c;">Your notifier is ready<br>to send alerts</h1>
<p style="margin:0;font-size:15px;line-height:1.6;color:#42536a;">This is a test email from your EB Shutdown Notifier. If you are reading this, email delivery is working correctly and every active recipient will receive an alert whenever a power shutdown is listed for <strong style="color:#16202e;">{{.Areas}}</strong>.</p>
</td></tr>

<!-- Summary cards -->
<tr><td style="padding:22px 32px 4px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background-color:#eef8f2;border:1px solid #bfe3d0;border-radius:12px;">
<tr>
<td width="50%" valign="top" style="padding:15px 20px;border-right:1px solid #cfe8da;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="font-size:10px;line-height:14px;font-weight:700;letter-spacing:1.1px;text-transform:uppercase;color:#2f7a58;padding-bottom:5px;">Daily check</div>
<div style="font-size:17px;line-height:22px;font-weight:700;color:#1a2433;">{{.CheckTime}} IST</div>
</td>
<td width="50%" valign="top" style="padding:15px 20px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="font-size:10px;line-height:14px;font-weight:700;letter-spacing:1.1px;text-transform:uppercase;color:#2f7a58;padding-bottom:5px;">Areas watched</div>
<div style="font-size:17px;line-height:22px;font-weight:700;color:#1a2433;">{{.Areas}}</div>
</td>
</tr>
</table>
</td></tr>

<!-- Details -->
<tr><td style="padding:20px 32px 2px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<tr>
<td width="34%" style="padding:11px 0;border-bottom:1px solid #e8ebef;font-size:13px;line-height:18px;color:#7a8798;">Primary location</td>
<td style="padding:11px 0;border-bottom:1px solid #e8ebef;font-size:14px;line-height:19px;font-weight:600;color:#16202e;">{{.Location}}</td>
</tr>
<tr>
<td style="padding:11px 0;border-bottom:1px solid #e8ebef;font-size:13px;line-height:18px;color:#7a8798;">Email type</td>
<td style="padding:11px 0;border-bottom:1px solid #e8ebef;font-size:14px;line-height:19px;font-weight:600;color:#16202e;">Test / delivery check</td>
</tr>
<tr>
<td style="padding:11px 0;border-bottom:1px solid #e8ebef;font-size:13px;line-height:18px;color:#7a8798;">Sent at</td>
<td style="padding:11px 0;border-bottom:1px solid #e8ebef;font-size:14px;line-height:19px;font-weight:600;color:#16202e;">{{.SentAt}} IST</td>
</tr>
<tr>
<td style="padding:11px 0;font-size:13px;line-height:18px;color:#7a8798;">Official portal</td>
<td style="padding:11px 0;font-size:14px;line-height:19px;font-weight:600;"><a href="{{.PortalURL}}" style="color:#0e5fb0;text-decoration:underline;">TNPDCL planned outage portal &rarr;</a></td>
</tr>
</table>
</td></tr>

<!-- CTA -->
<tr><td style="padding:26px 32px 6px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<a href="{{.PortalURL}}" style="display:inline-block;background-color:#0b1a2c;color:#ffffff;text-decoration:none;font-size:14px;line-height:18px;font-weight:700;padding:13px 24px;border-radius:10px;">Open the official TNPDCL portal &rarr;</a>
</td></tr>

<!-- Footer -->
<tr><td style="padding:22px 32px 28px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;">
<div style="border-top:1px solid #e8ebef;padding-top:16px;font-size:12px;line-height:1.7;color:#8592a3;">
This is an automated test from <strong style="color:#5b6979;">EB Shutdown Notifier</strong>.<br>
No action is needed. Real alerts are sent only when a shutdown is listed for your watched locations.<br>
<span style="color:#a3aebb;">Sent {{.SentAt}} IST</span>
</div>
</td></tr>

</table>
<div style="max-width:600px;margin:14px auto 0;padding:0 12px;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;font-size:11px;line-height:1.6;color:#98a3b1;text-align:center;">You are receiving this because you are on the EB shutdown alert list.</div>
</td></tr>
</table>
</body>
</html>`))

// ---- Plain-text fallbacks (for multipart/alternative and text-only clients) ----

var alertTextTmpl = texttemplate.Must(texttemplate.New("alert_text").Parse(`⚡ EB SHUTDOWN NOTICE

{{.Headline}}

{{.Intro}}
{{range .Locations}}
────────────────────────────
{{.Name}}{{if .Area}} · {{.Area}}{{end}}
{{.Label}}
{{.Summary}}
{{range .Outages}}
• {{.Date}}{{if .Time}} · {{.Time}}{{end}}{{if .Place}} · {{.Place}}{{end}}
{{if .Areas}}  Affected areas: {{.Areas}}
{{end}}{{if .Work}}  Work: {{.Work}}
{{end}}{{end}}{{end}}
Verify on the official TNPDCL portal: {{.PortalURL}}

—
Automated alert from EB Shutdown Notifier
Detected {{.SentAt}} IST · {{.Date}}
The official lookup page asks for an image CAPTCHA; this notifier never bypasses CAPTCHAs and reads a public outage feed. Always confirm on the official portal before making plans.
`))

var testTextTmpl = texttemplate.Must(texttemplate.New("test_text").Parse(`EB Shutdown Notifier — Test email

Your EB Shutdown Notifier is configured correctly. Email delivery is working.

Areas watched: {{.Areas}}
Primary location: {{.Location}}
Daily check: {{.CheckTime}} IST
Official portal: {{.PortalURL}}

Whenever a power shutdown is listed for your watched locations, every active recipient on your list receives an alert email.

—
Automated test from EB Shutdown Notifier
Sent {{.SentAt}} IST
`))

// ---- Render helpers ----

func renderAlertHTML(d alertData) string {
	return executeHTML(alertHTMLTmpl, d)
}

func renderAlertText(d alertData) string {
	var b strings.Builder
	if err := alertTextTmpl.Execute(&b, d); err != nil {
		return d.Headline + "\n\n" + d.Intro + "\n"
	}
	return b.String()
}

func renderTestHTML(d testData) string {
	return executeHTML(testHTMLTmpl, d)
}

func renderTestText(d testData) string {
	var b strings.Builder
	if err := testTextTmpl.Execute(&b, d); err != nil {
		return "EB Shutdown Notifier test email — email delivery is working.\n"
	}
	return b.String()
}

func executeHTML(t *htmltemplate.Template, data interface{}) string {
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return ""
	}
	return b.String()
}
