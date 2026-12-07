package handlers

import (
	"html/template"
	"strings"
)

var activationPage = template.Must(template.New("activation").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{if .Success}}Account activated{{else if .Error}}Activation unavailable{{else}}Activate your account{{end}} · SIMCOMTRACK</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#f3f6f2;color:#18362b;font:16px/1.6 system-ui,sans-serif;min-height:100dvh;display:grid;place-items:center;padding:24px}
main{width:100%;max-width:460px;padding:clamp(24px,6vw,44px);background:white;border:1px solid #d8e3da;border-radius:20px;box-shadow:0 16px 60px #18362b12}
.brand{font-size:13px;font-weight:700;letter-spacing:.16em;color:#35634d}h1{font-size:clamp(25px,6vw,32px);line-height:1.2;margin:24px 0 16px}p{color:#415c4d}
a,button{font:inherit;font-weight:650;display:inline-block;background:#176b54;color:white;border:0;border-radius:10px;padding:12px 20px;text-decoration:none;cursor:pointer;margin-top:12px}a:focus-visible,button:focus-visible{outline:3px solid #3b82f6;outline-offset:4px}.note{font-size:14px;margin-top:24px}
</style></head><body><main><div class="brand">SIMCOMTRACK</div>
{{if .Success}}<h1>Account activated</h1><p>Your account is ready. Continue to sign in with your existing password or Google account.</p><a href="{{.AppURL}}">Continue to sign in</a>
{{else if .Error}}<h1>Activation unavailable</h1><p role="alert">{{.Error}}</p><a href="{{.AppURL}}">Return to sign in</a>
{{else}}<h1>Activate your account</h1><p>Confirm your email address to finish setting up your account.</p><form method="post" action="/activate?token={{.Token}}"><button type="submit">Activate account</button></form><p class="note">Only continue if you created a SIMCOMTRACK account. Opening this page does not activate it.</p>{{end}}
</main></body></html>`))

func renderActivationConfirmation(token, appURL string, success bool, message string) string {
	if appURL == "" {
		appURL = "/"
	}
	var out strings.Builder
	_ = activationPage.Execute(&out, struct {
		Token, AppURL string
		Success       bool
		Error         string
	}{token, appURL, success, message})
	return out.String()
}
