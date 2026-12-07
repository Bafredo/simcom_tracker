// Package email delivers recovery codes and operational notifications over Resend REST API or SMTP TLS.
package email

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/resend/resend-go/v4"
)

type SystemMailer interface {
	SendPasswordReset(ctx context.Context, recipient, code string) error
	SendMFAVerification(ctx context.Context, recipient, fullName, code string) error
	SendAccountActivation(ctx context.Context, recipient, fullName, token, code string) error
	SendAccountActivatedConfirmation(ctx context.Context, recipient, fullName string) error
	SendPasswordChangedAlert(ctx context.Context, recipient, fullName string) error
	SendPINChangedAlert(ctx context.Context, recipient, fullName string) error
	SendDeviceSecurityAlert(ctx context.Context, recipient, fullName, deviceName, serial, action, actor string) error
	SendDeviceTransferNotice(ctx context.Context, recipient, fullName, deviceName, serial, assetTag string) error
	SendBatteryAlert(ctx context.Context, recipient, fullName, deviceName, serial string, battery int) error
}

type ResendMailer struct {
	AppURL string
	client *resend.Client
	apiKey string
	from   string
}

func NewResendMailer(apiKey, from string) *ResendMailer {
	from = strings.TrimSpace(from)
	if from == "" {
		from = "SIMCOMTRACK <info@rupra.co.ke>"
	} else if !strings.Contains(from, "<") && strings.Contains(from, "@") {
		from = fmt.Sprintf("SIMCOMTRACK <%s>", from)
	}
	return &ResendMailer{
		client: resend.NewClient(apiKey),
		apiKey: apiKey,
		from:   from,
	}
}

func (r *ResendMailer) Validate() error {
	if strings.TrimSpace(r.apiKey) == "" {
		return errors.New("Resend API key is required")
	}
	if strings.TrimSpace(r.from) == "" {
		return errors.New("Resend sender address is required")
	}
	return nil
}

func (r *ResendMailer) send(ctx context.Context, recipient string, msg EmailMessage) error {
	if strings.ContainsAny(msg.Subject, "\r\n") {
		return errors.New("invalid email subject")
	}
	if e := r.Validate(); e != nil {
		return e
	}
	to, err := mail.ParseAddress(recipient)
	if err != nil || to.Address != recipient || strings.ContainsAny(recipient, "\r\n") {
		return errors.New("invalid recipient address")
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	params := &resend.SendEmailRequest{
		From:    r.from,
		To:      []string{to.Address},
		Subject: msg.Subject,
		Html:    msg.HTML,
		Text:    msg.Text,
	}

	_, err = r.client.Emails.SendWithContext(ctx, params)
	if err != nil {
		return fmt.Errorf("resend delivery failed: %w", err)
	}
	return nil
}

func (r *ResendMailer) SendPasswordReset(ctx context.Context, recipient, code string) error {
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return errors.New("invalid recovery code")
	}
	return r.send(ctx, recipient, BuildPasswordResetTemplate(recipient, code))
}

func (r *ResendMailer) SendMFAVerification(ctx context.Context, recipient, fullName, code string) error {
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return errors.New("invalid verification code")
	}
	return r.send(ctx, recipient, BuildMFAVerificationTemplate(recipient, fullName, code))
}

func (r *ResendMailer) SendAccountActivation(ctx context.Context, recipient, fullName, token, code string) error {
	return r.send(ctx, recipient, BuildAccountActivationTemplate(recipient, fullName, token, code, r.AppURL))
}

func (r *ResendMailer) SendAccountActivatedConfirmation(ctx context.Context, recipient, fullName string) error {
	return r.send(ctx, recipient, BuildAccountActivatedTemplate(recipient, fullName))
}

func (r *ResendMailer) SendPasswordChangedAlert(ctx context.Context, recipient, fullName string) error {
	return r.send(ctx, recipient, BuildPasswordChangedTemplate(recipient, fullName))
}

func (r *ResendMailer) SendPINChangedAlert(ctx context.Context, recipient, fullName string) error {
	return r.send(ctx, recipient, BuildPINChangedTemplate(recipient, fullName))
}

func (r *ResendMailer) SendDeviceSecurityAlert(ctx context.Context, recipient, fullName, deviceName, serial, action, actor string) error {
	return r.send(ctx, recipient, BuildDeviceSecurityAlertTemplate(recipient, fullName, deviceName, serial, action, actor))
}

func (r *ResendMailer) SendDeviceTransferNotice(ctx context.Context, recipient, fullName, deviceName, serial, assetTag string) error {
	return r.send(ctx, recipient, BuildDeviceTransferNoticeTemplate(recipient, fullName, deviceName, serial, assetTag))
}

func (r *ResendMailer) SendBatteryAlert(ctx context.Context, recipient, fullName, deviceName, serial string, battery int) error {
	return r.send(ctx, recipient, BuildBatteryAlertTemplate(recipient, fullName, deviceName, serial, battery))
}
