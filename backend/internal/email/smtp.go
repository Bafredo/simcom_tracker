// Package email delivers recovery codes over certificate-verified SMTP TLS.
package email

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

type SMTP struct {
	AppURL                                     string
	Host, Port, Username, Password, From, Mode string
	tlsConfig                                  *tls.Config
}

func (s *SMTP) Validate() error {
	from, e := mail.ParseAddress(s.From)
	if e != nil || strings.ContainsAny(s.From, "\r\n") || from.Address == "" || s.Host == "" || strings.ContainsAny(s.Host, "/\r\n") {
		return errors.New("SMTP requires a host and valid sender address")
	}
	if _, e = net.LookupPort("tcp", s.Port); e != nil {
		return errors.New("SMTP_PORT must be a valid port")
	}
	if s.Mode != "starttls" && s.Mode != "tls" {
		return errors.New("SMTP_TLS_MODE must be starttls or tls")
	}
	if (s.Username == "") != (s.Password == "") {
		return errors.New("SMTP username and password must be configured together")
	}
	return nil
}
func (s *SMTP) send(ctx context.Context, recipient string, msg EmailMessage) error {
	if strings.ContainsAny(msg.Subject, "\r\n") {
		return errors.New("invalid email subject")
	}
	if e := s.Validate(); e != nil {
		return e
	}
	to, e := mail.ParseAddress(recipient)
	if e != nil || to.Address != recipient || strings.ContainsAny(recipient, "\r\n") {
		return errors.New("invalid recipient address")
	}
	from, _ := mail.ParseAddress(s.From)
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	conn, e := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, s.Port))
	if e != nil {
		return errors.New("email transport unavailable")
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if e = conn.SetDeadline(deadline); e != nil {
		return e
	}
	rawConn := conn
	stop := context.AfterFunc(ctx, func() { _ = rawConn.Close() })
	defer stop()
	tc := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: s.Host}
	if s.tlsConfig != nil {
		tc = s.tlsConfig.Clone()
		tc.ServerName = s.Host
	}
	if s.Mode == "tls" {
		secured := tls.Client(conn, tc)
		if e = secured.HandshakeContext(ctx); e != nil {
			return errors.New("email TLS verification failed")
		}
		conn = secured
	}
	client, e := smtp.NewClient(conn, s.Host)
	if e != nil {
		return errors.New("email greeting failed")
	}
	defer client.Close()
	if s.Mode == "starttls" {
		if e = client.StartTLS(tc); e != nil {
			return errors.New("email STARTTLS verification failed")
		}
	}
	if s.Username != "" {
		if e = client.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); e != nil {
			return errors.New("email authentication failed")
		}
	}
	if e = client.Mail(from.Address); e != nil {
		return errors.New("email sender rejected")
	}
	if e = client.Rcpt(to.Address); e != nil {
		return errors.New("email recipient rejected")
	}
	writer, e := client.Data()
	if e != nil {
		return errors.New("email delivery refused")
	}
	boundary := fmt.Sprintf("simcomtrack_bnd_%d", time.Now().UnixNano())
	header := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%s\r\n\r\n", from.String(), to.String(), msg.Subject, boundary)
	body := fmt.Sprintf("--%s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n--%s\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n%s\r\n--%s--\r\n", boundary, msg.Text, boundary, msg.HTML, boundary)
	message := header + body
	if _, e = writer.Write([]byte(message)); e != nil {
		return errors.New("email delivery interrupted")
	}
	if e = writer.Close(); e != nil {
		return errors.New("email delivery failed")
	}
	_ = client.Quit()
	return nil
}

func (s *SMTP) SendPasswordReset(ctx context.Context, recipient, code string) error {
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return errors.New("invalid recovery code")
	}
	return s.send(ctx, recipient, BuildPasswordResetTemplate(recipient, code))
}

func (s *SMTP) SendMFAVerification(ctx context.Context, recipient, fullName, code string) error {
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return errors.New("invalid verification code")
	}
	return s.send(ctx, recipient, BuildMFAVerificationTemplate(recipient, fullName, code))
}

func (s *SMTP) SendAccountActivation(ctx context.Context, recipient, fullName, token, code string) error {
	return s.send(ctx, recipient, BuildAccountActivationTemplate(recipient, fullName, token, code, s.AppURL))
}

func (s *SMTP) SendAccountActivatedConfirmation(ctx context.Context, recipient, fullName string) error {
	return s.send(ctx, recipient, BuildAccountActivatedTemplate(recipient, fullName))
}

func (s *SMTP) SendPasswordChangedAlert(ctx context.Context, recipient, fullName string) error {
	return s.send(ctx, recipient, BuildPasswordChangedTemplate(recipient, fullName))
}

func (s *SMTP) SendPINChangedAlert(ctx context.Context, recipient, fullName string) error {
	return s.send(ctx, recipient, BuildPINChangedTemplate(recipient, fullName))
}

func (s *SMTP) SendDeviceSecurityAlert(ctx context.Context, recipient, fullName, deviceName, serial, action, actor string) error {
	return s.send(ctx, recipient, BuildDeviceSecurityAlertTemplate(recipient, fullName, deviceName, serial, action, actor))
}

func (s *SMTP) SendDeviceTransferNotice(ctx context.Context, recipient, fullName, deviceName, serial, assetTag string) error {
	return s.send(ctx, recipient, BuildDeviceTransferNoticeTemplate(recipient, fullName, deviceName, serial, assetTag))
}

func (s *SMTP) SendBatteryAlert(ctx context.Context, recipient, fullName, deviceName, serial string, battery int) error {
	return s.send(ctx, recipient, BuildBatteryAlertTemplate(recipient, fullName, deviceName, serial, battery))
}
