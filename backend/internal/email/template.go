package email

import (
	"fmt"
	htmlsafe "html"
	"net/url"
	"strings"
	"time"
)

// EmailMessage contains the subject, HTML, and plain-text representation of an email.
type EmailMessage struct {
	Subject string
	HTML    string
	Text    string
}

func getTimestamps() (utc, eat string) {
	now := time.Now().UTC()
	utc = now.Format("02 Jan 2006, 15:04 UTC")
	eat = now.Add(3 * time.Hour).Format("02 Jan 2006, 15:04 EAT")
	return
}

func renderEmailShell(accentGradient, icon, badgeText, contentHTML, preheaderText string) string {
	if accentGradient == "" {
		accentGradient = "linear-gradient(90deg, #0284c7 0%, #38bdf8 50%, #06b6d4 100%)"
	}
	if icon == "" {
		icon = "🛰️"
	}

	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>SIMCOMTRACK Notification</title>
</head>
<body style="margin: 0; padding: 0; background-color: #0b0f19; font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif; -webkit-font-smoothing: antialiased; color: #f1f5f9;">
  <div style="display: none; font-size: 1px; color: #0b0f19; line-height: 1px; max-height: 0px; max-width: 0px; opacity: 0; overflow: hidden; mso-hide: all;">
    %s
  </div>

  <table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #0b0f19; min-height: 100vh; padding: 32px 16px;">
    <tr>
      <td align="center" valign="top">
        <table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="max-width: 580px; background-color: #111827; border: 1px solid #1f2937; border-radius: 16px; overflow: hidden; box-shadow: 0 20px 25px -5px rgba(0, 0, 0, 0.5);">
          
          <!-- Top Accent Bar -->
          <tr>
            <td style="background: %s; height: 4px; line-height: 4px; font-size: 4px;">&nbsp;</td>
          </tr>

          <!-- Header Section -->
          <tr>
            <td style="padding: 32px 32px 20px 32px; text-align: center; border-bottom: 1px solid #1f2937;">
              <table role="presentation" align="center" border="0" cellspacing="0" cellpadding="0">
                <tr>
                  <td style="background: rgba(56, 189, 248, 0.1); border: 1px solid rgba(56, 189, 248, 0.25); border-radius: 12px; padding: 10px 14px; text-align: center; vertical-align: middle;">
                    <span style="font-size: 22px; line-height: 1;">%s</span>
                  </td>
                  <td style="padding-left: 14px; text-align: left;">
                    <div style="font-size: 20px; font-weight: 800; letter-spacing: 1.5px; color: #f8fafc; line-height: 1.2;">SIMCOMTRACK</div>
                    <div style="font-size: 11px; text-transform: uppercase; letter-spacing: 1.2px; color: #38bdf8; font-weight: 600; margin-top: 3px;">Fleet Intelligence &amp; Asset Protection</div>
                  </td>
                </tr>
              </table>
              <div style="margin-top: 18px;">
                <span style="display: inline-block; background-color: #1e293b; color: #94a3b8; border: 1px solid #334155; font-size: 11px; font-weight: 600; letter-spacing: 0.8px; text-transform: uppercase; padding: 4px 12px; border-radius: 9999px;">
                  %s
                </span>
              </div>
            </td>
          </tr>

          <!-- Body Content -->
          <tr>
            <td style="padding: 28px 32px 24px 32px;">
              %s
            </td>
          </tr>

          <!-- Footer Section -->
          <tr>
            <td style="padding: 24px 32px; background-color: #0d121f; border-top: 1px solid #1f2937; text-align: center;">
              <p style="font-size: 12px; font-weight: 600; color: #94a3b8; margin: 0 0 6px 0;">
                SIMCOMTRACK &bull; Telemetry &amp; Asset Security System
              </p>
              <p style="font-size: 11px; color: #64748b; margin: 0 0 10px 0;">
                Operated by Rupra Electronics &bull; Nairobi, Kenya &bull; Support: <a href="mailto:info@rupra.co.ke" style="color: #38bdf8; text-decoration: none;">info@rupra.co.ke</a>
              </p>
              <p style="font-size: 10px; color: #475569; margin: 0; line-height: 14px;">
                Automated system notification &bull; Portal: <a href="https://track.rupra.co.ke" style="color: #64748b; text-decoration: underline;">track.rupra.co.ke</a>
              </p>
            </td>
          </tr>

        </table>
      </td>
    </tr>
  </table>
</body>
</html>`, htmlsafe.EscapeString(preheaderText), accentGradient, icon, badgeText, contentHTML)
}

// 1. Password Reset Template
func BuildPasswordResetTemplate(recipient, code string) EmailMessage {
	utc, eat := getTimestamps()
	spacedCode := strings.Join(strings.Split(code, ""), " ")

	subject := fmt.Sprintf("SIMCOMTRACK Security: Verification Code %s", code)
	preheader := fmt.Sprintf("Your SIMCOMTRACK one-time verification code is %s. Valid for 10 minutes.", code)

	body := formatHTML(`
		<h2 style="font-size: 18px; font-weight: 600; color: #f8fafc; margin: 0 0 12px 0;">Hello,</h2>
		<p style="font-size: 14px; line-height: 22px; color: #cbd5e1; margin: 0 0 16px 0;">
			A request was received to reset credentials for the SIMCOMTRACK account registered under <strong style="color: #f1f5f9; text-decoration: underline;">%s</strong>.
		</p>
		<p style="font-size: 14px; line-height: 22px; color: #94a3b8; margin: 0 0 20px 0;">
			Enter the following one-time passcode on the recovery screen to proceed:
		</p>

		<table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #0f172a; border: 2px solid #0284c7; border-radius: 12px; margin: 0 0 24px 0; text-align: center;">
			<tr>
				<td style="padding: 24px 16px;">
					<div style="font-size: 11px; text-transform: uppercase; letter-spacing: 2px; color: #38bdf8; font-weight: 700; margin-bottom: 8px;">
						ONE-TIME PASSCODE (OTP)
					</div>
					<div style="font-family: 'JetBrains Mono', Consolas, Monaco, monospace; font-size: 38px; font-weight: 800; letter-spacing: 8px; color: #38bdf8; line-height: 1.1; margin: 0 0 8px 0;">
						%s
					</div>
					<div style="font-size: 12px; color: #94a3b8;">
						⏱ Valid for <strong style="color: #f8fafc;">10 minutes</strong> &bull; Single-use verification
					</div>
				</td>
			</tr>
		</table>

		<table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #1e293b; border-radius: 10px; border-left: 4px solid #38bdf8; margin: 0 0 24px 0;">
			<tr>
				<td style="padding: 14px 18px;">
					<div style="font-size: 13px; font-weight: 700; color: #f8fafc; margin-bottom: 6px;">Important Account Guidance</div>
					<ul style="margin: 0; padding-left: 18px; font-size: 12px; line-height: 19px; color: #cbd5e1;">
						<li><strong>Dual-Mode Sign-In:</strong> If you registered with Google OAuth, setting a password enables email &amp; password sign-in while preserving your Google login.</li>
						<li><strong>Security:</strong> All active sessions on other devices will be securely terminated.</li>
					</ul>
				</td>
			</tr>
		</table>

		<div style="font-size: 11px; color: #64748b; line-height: 16px; padding-top: 12px; border-top: 1px solid #1f2937;">
			<strong>Timestamp:</strong> %s (%s) &bull; <strong>Delivery:</strong> Secure Transport
		</div>
	`, recipient, spacedCode, utc, eat)

	html := renderEmailShell("linear-gradient(90deg, #0284c7 0%, #38bdf8 50%, #06b6d4 100%)", "🔑", "Password Recovery Challenge", body, preheader)

	text := fmt.Sprintf(`SIMCOMTRACK: Verification Code %s
Account: %s
OTP: %s (Valid for 10 minutes)
Dual-Mode Sign-In: Setting a password preserves your Google sign-in.
Timestamp: %s (%s)`, code, recipient, code, utc, eat)

	return EmailMessage{Subject: subject, HTML: html, Text: text}
}

// 1b. Multi-Factor Authentication Verification Code Template
func BuildMFAVerificationTemplate(recipient, fullName, code string) EmailMessage {
	utc, eat := getTimestamps()
	subject := fmt.Sprintf("SIMCOMTRACK Verification Code: %s", code)
	preheader := fmt.Sprintf("Your one-time authentication code is %s. Valid for 5 minutes.", code)

	spacedCode := ""
	for i, r := range code {
		if i > 0 {
			spacedCode += "  "
		}
		spacedCode += string(r)
	}

	displayName := fullName
	if displayName == "" {
		displayName = recipient
	}

	body := formatHTML(`
		<h1 style="font-size: 20px; font-weight: 700; color: #f8fafc; margin: 0 0 10px 0; letter-spacing: -0.5px;">Sign-In Verification Code</h1>
		<p style="font-size: 14px; line-height: 22px; color: #94a3b8; margin: 0 0 24px 0;">
			Hello <strong style="color: #f8fafc;">%s</strong>, a sign-in attempt was detected for your account (<strong style="color: #38bdf8;">%s</strong>). Enter the verification code below to complete authentication.
		</p>

		<!-- Passcode Display Box -->
		<table role="presentation" width="100%%%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #0d1526; border: 1px solid #1e3a5f; border-radius: 12px; margin: 0 0 24px 0;">
			<tr>
				<td style="padding: 24px; text-align: center;">
					<div style="font-size: 11px; font-weight: 600; text-transform: uppercase; letter-spacing: 1.5px; color: #38bdf8; margin-bottom: 12px;">Authentication Passcode</div>
					<div style="font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, Courier, monospace; font-size: 34px; font-weight: 800; letter-spacing: 4px; color: #38bdf8; background: rgba(56, 189, 248, 0.08); padding: 12px 20px; border-radius: 8px; display: inline-block; border: 1px dashed rgba(56, 189, 248, 0.4); margin-bottom: 12px;">
						%s
					</div>
					<div style="font-size: 12px; color: #94a3b8;">
						⏱ Valid for <strong style="color: #f8fafc;">5 minutes</strong> &bull; Do not share this code with anyone
					</div>
				</td>
			</tr>
		</table>

		<div style="font-size: 11px; color: #64748b; line-height: 16px; padding-top: 12px; border-top: 1px solid #1f2937;">
			<strong>Timestamp:</strong> %s (%s) &bull; <strong>Delivery:</strong> Secure Email Delivery
		</div>
	`, displayName, recipient, spacedCode, utc, eat)

	html := renderEmailShell("linear-gradient(90deg, #10b981 0%, #38bdf8 50%, #6366f1 100%)", "🛡️", "Sign-In Verification", body, preheader)

	text := fmt.Sprintf(`SIMCOMTRACK: Sign-In Verification Code %s
Account: %s
OTP: %s (Valid for 5 minutes)
Timestamp: %s (%s)`, code, recipient, code, utc, eat)

	return EmailMessage{Subject: subject, HTML: html, Text: text}
}

// 2. Account Activation & Credential Setup Template
func BuildAccountActivationTemplate(recipient, fullName, token, code string, appURL ...string) EmailMessage {
	utc, eat := getTimestamps()
	base := "http://localhost:5173"
	if len(appURL) > 0 && appURL[0] != "" {
		base = strings.TrimRight(appURL[0], "/")
	}
	activationLink := fmt.Sprintf("%s/activate?token=%s", base, url.QueryEscape(token))
	directAPILink := activationLink

	subject := "Action Required: Activate Your SIMCOMTRACK Account"
	preheader := fmt.Sprintf("Welcome to SIMCOMTRACK! Please activate your account. Verification Code: %s", code)

	displayName := fullName
	if displayName == "" {
		displayName = recipient
	}

	body := formatHTML(`
		<h2 style="font-size: 18px; font-weight: 600; color: #f8fafc; margin: 0 0 10px 0;">Welcome, %s!</h2>
		<p style="font-size: 14px; line-height: 22px; color: #cbd5e1; margin: 0 0 16px 0;">
			Your SIMCOMTRACK asset tracking account for <strong style="color: #f1f5f9; text-decoration: underline;">%s</strong> has been successfully created and is currently <span style="background-color: #3b2014; color: #fb923c; padding: 2px 8px; border-radius: 4px; font-weight: 600; font-size: 12px;">PENDING ACTIVATION</span>.
		</p>
		<p style="font-size: 14px; line-height: 22px; color: #cbd5e1; margin: 0 0 24px 0;">
			To activate your access and finalize your secure password credentials, click the activation button below:
		</p>

		<!-- One-Click Activation CTA Button -->
		<table role="presentation" align="center" border="0" cellspacing="0" cellpadding="0" style="margin: 0 auto 28px auto;">
			<tr>
				<td align="center" style="border-radius: 8px; background: #0284c7;">
					<a href="%s" target="_blank" style="display: inline-block; padding: 14px 36px; font-size: 15px; font-weight: 700; color: #ffffff; text-decoration: none; border-radius: 8px; background-color: #0284c7; border: 1px solid #38bdf8; box-shadow: 0 4px 6px -1px rgba(2, 132, 199, 0.4);">
						Activate Account &amp; Set Password &rarr;
					</a>
				</td>
			</tr>
		</table>

		<!-- Verification Code Option -->
		<table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #0f172a; border: 1px solid #334155; border-radius: 12px; margin: 0 0 24px 0; text-align: center;">
			<tr>
				<td style="padding: 18px 16px;">
					<div style="font-size: 11px; text-transform: uppercase; letter-spacing: 1.5px; color: #94a3b8; font-weight: 600; margin-bottom: 6px;">
						OR ENTER VERIFICATION PASSCODE
					</div>
					<div style="font-family: 'JetBrains Mono', Consolas, Monaco, monospace; font-size: 32px; font-weight: 800; letter-spacing: 6px; color: #38bdf8; line-height: 1.1; margin: 0 0 6px 0;">
						%s
					</div>
					<div style="font-size: 12px; color: #64748b;">
						Valid for 24 hours &bull; Single-use activation token
					</div>
				</td>
			</tr>
		</table>

		<!-- Capabilities Info Box -->
		<table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #1e293b; border-radius: 10px; border-left: 4px solid #10b981; margin: 0 0 20px 0;">
			<tr>
				<td style="padding: 14px 18px;">
					<div style="font-size: 13px; font-weight: 700; color: #f8fafc; margin-bottom: 6px;">What Happens When Activated?</div>
					<ul style="margin: 0; padding-left: 18px; font-size: 12px; line-height: 19px; color: #cbd5e1;">
						<li><strong>Full Platform Access:</strong> You can monitor assigned hardware, track telemetry fixes, and configure geofences.</li>
						<li><strong>Dual Sign-In:</strong> You can sign in using your email &amp; password combo, or seamlessly via Google OAuth.</li>
						<li><strong>Security:</strong> If you did not register for this service, no changes will take effect without activation.</li>
					</ul>
				</td>
			</tr>
		</table>

		<p style="font-size: 11px; color: #64748b; line-height: 16px; margin: 0 0 10px 0;">
			If the button above does not work, copy and paste this link into your browser:<br>
			<a href="%s" style="color: #38bdf8; word-break: break-all;">%s</a>
		</p>

		<div style="font-size: 11px; color: #64748b; line-height: 16px; padding-top: 12px; border-top: 1px solid #1f2937;">
			<strong>Timestamp:</strong> %s (%s) &bull; Direct activation endpoint: <a href="%s" style="color: #38bdf8;">Activate via API</a>
		</div>
	`, displayName, recipient, activationLink, code, activationLink, activationLink, utc, eat, directAPILink)

	html := renderEmailShell("linear-gradient(90deg, #10b981 0%, #38bdf8 100%)", "✨", "Account Provisioning • Activation Required", body, preheader)

	text := fmt.Sprintf(`Welcome to SIMCOMTRACK!

Hello %s,
Your account (%s) is pending activation.

To activate your account and set up your password:
Click the link: %s
Or use verification code: %s (Valid for 24 hours)

Dual-Mode Sign-In: Activating allows both password and Google OAuth login.
Timestamp: %s (%s)`, displayName, recipient, activationLink, code, utc, eat)

	return EmailMessage{Subject: subject, HTML: html, Text: text}
}

// 3. Account Activated Confirmation Template
func BuildAccountActivatedTemplate(recipient, fullName string) EmailMessage {
	utc, eat := getTimestamps()
	subject := "Welcome to SIMCOMTRACK — Your Account is Now Active"
	preheader := "Your SIMCOMTRACK account has been successfully activated. You can now access your fleet dashboard."

	displayName := fullName
	if displayName == "" {
		displayName = recipient
	}

	body := formatHTML(`
		<h2 style="font-size: 18px; font-weight: 600; color: #f8fafc; margin: 0 0 10px 0;">Account Activated!</h2>
		<p style="font-size: 14px; line-height: 22px; color: #cbd5e1; margin: 0 0 16px 0;">
			Hello %s, your SIMCOMTRACK profile (<strong style="color: #f1f5f9;">%s</strong>) is now active and ready for use.
		</p>
		<p style="font-size: 14px; line-height: 22px; color: #cbd5e1; margin: 0 0 24px 0;">
			You can sign in to the web console or mobile app using your password or your connected Google OAuth account.
		</p>

		<table role="presentation" align="center" border="0" cellspacing="0" cellpadding="0" style="margin: 0 auto 24px auto;">
			<tr>
				<td align="center" style="border-radius: 8px; background: #0284c7;">
					<a href="https://track.rupra.co.ke" target="_blank" style="display: inline-block; padding: 12px 32px; font-size: 14px; font-weight: 700; color: #ffffff; text-decoration: none; border-radius: 8px; background-color: #0284c7; border: 1px solid #38bdf8;">
						Sign In to Dashboard &rarr;
					</a>
				</td>
			</tr>
		</table>

		<div style="font-size: 11px; color: #64748b; line-height: 16px; padding-top: 12px; border-top: 1px solid #1f2937;">
			<strong>Activated at:</strong> %s (%s)
		</div>
	`, displayName, recipient, utc, eat)

	html := renderEmailShell("linear-gradient(90deg, #10b981 0%, #06b6d4 100%)", "✅", "Account Active", body, preheader)

	text := fmt.Sprintf(`SIMCOMTRACK: Account Activated
Hello %s, your account (%s) is now active.
Sign in at: https://track.rupra.co.ke
Timestamp: %s (%s)`, displayName, recipient, utc, eat)

	return EmailMessage{Subject: subject, HTML: html, Text: text}
}

// 4. Password Changed Security Alert
func BuildPasswordChangedTemplate(recipient, fullName string) EmailMessage {
	utc, eat := getTimestamps()
	subject := "Security Alert: Your SIMCOMTRACK Password Was Changed"
	preheader := "Your SIMCOMTRACK account password was changed. If you did not make this change, take action immediately."

	body := formatHTML(`
		<h2 style="font-size: 18px; font-weight: 600; color: #f8fafc; margin: 0 0 10px 0;">Password Changed Notice</h2>
		<p style="font-size: 14px; line-height: 22px; color: #cbd5e1; margin: 0 0 16px 0;">
			This email confirms that the password for SIMCOMTRACK account <strong style="color: #f1f5f9;">%s</strong> was successfully updated.
		</p>

		<table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: rgba(239, 68, 68, 0.08); border: 1px solid rgba(239, 68, 68, 0.25); border-radius: 10px; margin: 0 0 20px 0;">
			<tr>
				<td style="padding: 14px 18px;">
					<div style="font-size: 12px; font-weight: 700; color: #fca5a5; margin-bottom: 4px;">
						🛡️ Did You Make This Change?
					</div>
					<div style="font-size: 12px; line-height: 18px; color: #fca5a5;">
						If you authorized this change, no further action is required. If you did NOT change your password, please contact our support team immediately at <a href="mailto:info@rupra.co.ke" style="color: #fca5a5; text-decoration: underline;">info@rupra.co.ke</a> or your organizational administrator.
					</div>
				</td>
			</tr>
		</table>

		<div style="font-size: 11px; color: #64748b; line-height: 16px; padding-top: 12px; border-top: 1px solid #1f2937;">
			<strong>Timestamp:</strong> %s (%s)
		</div>
	`, recipient, utc, eat)

	html := renderEmailShell("linear-gradient(90deg, #f59e0b 0%, #ef4444 100%)", "🔒", "Security Alert • Password Changed", body, preheader)

	text := fmt.Sprintf(`SIMCOMTRACK Security Alert: Password Changed
The password for %s was updated at %s (%s).
If you did not do this, contact info@rupra.co.ke immediately.`, recipient, utc, eat)

	return EmailMessage{Subject: subject, HTML: html, Text: text}
}

// 5. App PIN Changed Security Alert
func BuildPINChangedTemplate(recipient, fullName string) EmailMessage {
	utc, eat := getTimestamps()
	subject := "Security Alert: Your SIMCOMTRACK Device PIN Was Updated"
	preheader := "Your SIMCOMTRACK mobile app unlock PIN has been updated."

	body := formatHTML(`
		<h2 style="font-size: 18px; font-weight: 600; color: #f8fafc; margin: 0 0 10px 0;">App Unlock PIN Updated</h2>
		<p style="font-size: 14px; line-height: 22px; color: #cbd5e1; margin: 0 0 16px 0;">
			The quick-unlock PIN for account <strong style="color: #f1f5f9;">%s</strong> was updated.
		</p>
		<p style="font-size: 13px; line-height: 20px; color: #94a3b8; margin: 0 0 16px 0;">
			If you initiated this change in the mobile application, your new PIN is now active. If you did not update your PIN, please sign in to the portal and reset your security credentials.
		</p>

		<div style="font-size: 11px; color: #64748b; line-height: 16px; padding-top: 12px; border-top: 1px solid #1f2937;">
			<strong>Timestamp:</strong> %s (%s)
		</div>
	`, recipient, utc, eat)

	html := renderEmailShell("linear-gradient(90deg, #6366f1 0%, #a855f7 100%)", "📱", "Security Notice • App PIN", body, preheader)

	text := fmt.Sprintf(`SIMCOMTRACK: App PIN Updated for %s at %s (%s).`, recipient, utc, eat)

	return EmailMessage{Subject: subject, HTML: html, Text: text}
}

// 6. Device Remote Lock / Immobilization / Unlock Alert
func BuildDeviceSecurityAlertTemplate(recipient, fullName, deviceName, serial, action, actor string) EmailMessage {
	utc, eat := getTimestamps()
	subject := fmt.Sprintf("🚨 SIMCOMTRACK Asset Alert: %s is now %s", deviceName, action)
	preheader := fmt.Sprintf("Asset %s (Serial: %s) remote command '%s' initiated by %s.", deviceName, serial, action, actor)

	accent := "linear-gradient(90deg, #ef4444 0%, #f97316 100%)"
	icon := "🚨"
	if strings.Contains(strings.ToUpper(action), "UNLOCK") {
		accent = "linear-gradient(90deg, #10b981 0%, #38bdf8 100%)"
		icon = "🔓"
	}

	body := formatHTML(`
		<h2 style="font-size: 18px; font-weight: 600; color: #f8fafc; margin: 0 0 10px 0;">Hardware Command Notice</h2>
		<p style="font-size: 14px; line-height: 22px; color: #cbd5e1; margin: 0 0 16px 0;">
			A critical hardware command was executed for asset <strong style="color: #f1f5f9;">%s</strong>.
		</p>

		<table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #0f172a; border: 1px solid #334155; border-radius: 10px; margin: 0 0 20px 0;">
			<tr>
				<td style="padding: 16px 20px;">
					<table role="presentation" width="100%%" style="font-size: 13px; line-height: 22px; color: #cbd5e1;">
						<tr>
							<td style="color: #94a3b8; width: 120px;">Device Name:</td>
							<td><strong style="color: #f8fafc;">%s</strong></td>
						</tr>
						<tr>
							<td style="color: #94a3b8;">Serial Number:</td>
							<td style="font-family: monospace;">%s</td>
						</tr>
						<tr>
							<td style="color: #94a3b8;">Command:</td>
							<td><strong style="color: #38bdf8;">%s</strong></td>
						</tr>
						<tr>
							<td style="color: #94a3b8;">Initiated By:</td>
							<td>%s</td>
						</tr>
					</table>
				</td>
			</tr>
		</table>

		<table role="presentation" align="center" border="0" cellspacing="0" cellpadding="0" style="margin: 0 auto 20px auto;">
			<tr>
				<td align="center" style="border-radius: 8px; background: #0284c7;">
					<a href="https://track.rupra.co.ke" target="_blank" style="display: inline-block; padding: 12px 28px; font-size: 14px; font-weight: 700; color: #ffffff; text-decoration: none; border-radius: 8px; background-color: #0284c7;">
						View Device on Live Map &rarr;
					</a>
				</td>
			</tr>
		</table>

		<div style="font-size: 11px; color: #64748b; line-height: 16px; padding-top: 12px; border-top: 1px solid #1f2937;">
			<strong>Timestamp:</strong> %s (%s)
		</div>
	`, deviceName, deviceName, serial, action, actor, utc, eat)

	html := renderEmailShell(accent, icon, "Asset Control Event", body, preheader)

	text := fmt.Sprintf(`SIMCOMTRACK Alert: %s is %s
Serial: %s
Initiated by: %s
Timestamp: %s (%s)`, deviceName, action, serial, actor, utc, eat)

	return EmailMessage{Subject: subject, HTML: html, Text: text}
}

// 7. Device Ownership Assignment / Transfer Notice
func BuildDeviceTransferNoticeTemplate(recipient, fullName, deviceName, serial, assetTag string) EmailMessage {
	utc, eat := getTimestamps()
	subject := fmt.Sprintf("SIMCOMTRACK Asset Assignment: %s", deviceName)
	preheader := fmt.Sprintf("Asset %s (Serial: %s) has been assigned to your profile.", deviceName, serial)

	displayName := fullName
	if displayName == "" {
		displayName = recipient
	}

	body := formatHTML(`
		<h2 style="font-size: 18px; font-weight: 600; color: #f8fafc; margin: 0 0 10px 0;">Asset Assignment Notice</h2>
		<p style="font-size: 14px; line-height: 22px; color: #cbd5e1; margin: 0 0 16px 0;">
			Hello %s, tracker asset <strong style="color: #f1f5f9;">%s</strong> has been assigned to your SIMCOMTRACK profile.
		</p>

		<table role="presentation" width="100%%" border="0" cellspacing="0" cellpadding="0" style="background-color: #0f172a; border: 1px solid #334155; border-radius: 10px; margin: 0 0 20px 0;">
			<tr>
				<td style="padding: 16px 20px;">
					<table role="presentation" width="100%%" style="font-size: 13px; line-height: 22px; color: #cbd5e1;">
						<tr>
							<td style="color: #94a3b8; width: 120px;">Asset Name:</td>
							<td><strong style="color: #f8fafc;">%s</strong></td>
						</tr>
						<tr>
							<td style="color: #94a3b8;">Serial Number:</td>
							<td style="font-family: monospace;">%s</td>
						</tr>
						<tr>
							<td style="color: #94a3b8;">Asset Tag:</td>
							<td>%s</td>
						</tr>
					</table>
				</td>
			</tr>
		</table>

		<p style="font-size: 13px; line-height: 20px; color: #94a3b8; margin: 0 0 20px 0;">
			You can now view live GPS fixes, historical routes, battery status, and telemetry diagnostics for this asset directly in your console.
		</p>

		<table role="presentation" align="center" border="0" cellspacing="0" cellpadding="0" style="margin: 0 auto 20px auto;">
			<tr>
				<td align="center" style="border-radius: 8px; background: #0284c7;">
					<a href="https://track.rupra.co.ke" target="_blank" style="display: inline-block; padding: 12px 28px; font-size: 14px; font-weight: 700; color: #ffffff; text-decoration: none; border-radius: 8px; background-color: #0284c7;">
						View Asset Details &rarr;
					</a>
				</td>
			</tr>
		</table>

		<div style="font-size: 11px; color: #64748b; line-height: 16px; padding-top: 12px; border-top: 1px solid #1f2937;">
			<strong>Assigned at:</strong> %s (%s)
		</div>
	`, displayName, deviceName, deviceName, serial, assetTag, utc, eat)

	html := renderEmailShell("linear-gradient(90deg, #38bdf8 0%, #818cf8 100%)", "📦", "Asset Assignment", body, preheader)

	text := fmt.Sprintf(`SIMCOMTRACK: Asset %s (Serial %s, Tag %s) assigned to %s at %s (%s).`, deviceName, serial, assetTag, displayName, utc, eat)

	return EmailMessage{Subject: subject, HTML: html, Text: text}
}

// 8. Low Battery Alert Template
func BuildBatteryAlertTemplate(recipient, fullName, deviceName, serial string, battery int) EmailMessage {
	utc, eat := getTimestamps()
	subject := fmt.Sprintf("⚠️ Battery Alert: %s is at %d%%", deviceName, battery)
	preheader := fmt.Sprintf("Asset %s (Serial %s) battery level is critically low (%d%%). Please recharge immediately.", deviceName, serial, battery)

	body := formatHTML(`
		<h2 style="font-size: 18px; font-weight: 600; color: #f8fafc; margin: 0 0 10px 0;">Critically Low Battery Warning</h2>
		<p style="font-size: 14px; line-height: 22px; color: #cbd5e1; margin: 0 0 16px 0;">
			Tracker <strong style="color: #f1f5f9;">%s</strong> (Serial: %s) reported a critical battery level of <strong style="color: #f87171;">%d%%</strong>.
		</p>
		<p style="font-size: 13px; line-height: 20px; color: #94a3b8; margin: 0 0 20px 0;">
			To prevent loss of GPS signal and telemetry communication, please connect the asset to a charging source as soon as possible.
		</p>

		<table role="presentation" align="center" border="0" cellspacing="0" cellpadding="0" style="margin: 0 auto 20px auto;">
			<tr>
				<td align="center" style="border-radius: 8px; background: #0284c7;">
					<a href="https://track.rupra.co.ke" target="_blank" style="display: inline-block; padding: 12px 28px; font-size: 14px; font-weight: 700; color: #ffffff; text-decoration: none; border-radius: 8px; background-color: #0284c7;">
						Open Telemetry Map &rarr;
					</a>
				</td>
			</tr>
		</table>

		<div style="font-size: 11px; color: #64748b; line-height: 16px; padding-top: 12px; border-top: 1px solid #1f2937;">
			<strong>Reported at:</strong> %s (%s)
		</div>
	`, deviceName, serial, battery, utc, eat)

	html := renderEmailShell("linear-gradient(90deg, #ef4444 0%, #f59e0b 100%)", "🪫", "Hardware Telemetry Alert", body, preheader)

	text := fmt.Sprintf(`SIMCOMTRACK Battery Alert: %s (Serial %s) battery is %d%% at %s (%s). Recharge immediately.`, deviceName, serial, battery, utc, eat)

	return EmailMessage{Subject: subject, HTML: html, Text: text}
}

// Dynamic values are text or URL attributes; all are escaped before entering the email shell.
func formatHTML(format string, args ...interface{}) string {
	for i, value := range args {
		if text, ok := value.(string); ok {
			args[i] = htmlsafe.EscapeString(text)
		}
	}
	return fmt.Sprintf(format, args...)
}
