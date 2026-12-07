package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type TextSMSClient struct {
	ApiKey    string
	PartnerID string
	SenderID  string
	client    *http.Client
}

type textSMSRequest struct {
	ApiKey    string `json:"apikey"`
	PartnerID string `json:"partnerID"`
	Message   string `json:"message"`
	Shortcode string `json:"shortcode"`
	Mobile    string `json:"mobile"`
}

type TextSMSResponse struct {
	ResponseCode int         `json:"response-code"`
	ResponseDesc string      `json:"response-description"`
	Success      bool        `json:"success"`
	Data         interface{} `json:"data,omitempty"`
}

func NewTextSMSClient(apiKey, partnerID, senderID string) *TextSMSClient {
	if apiKey == "" {
		apiKey = os.Getenv("SMS_API_KEY")
	}
	if partnerID == "" {
		partnerID = os.Getenv("SMS_PARTNER_ID")
	}
	if senderID == "" {
		senderID = os.Getenv("SMS_SENDER_ID")
		if senderID == "" {
			senderID = "TextSMS"
		}
	}

	return &TextSMSClient{
		ApiKey:    apiKey,
		PartnerID: partnerID,
		SenderID:  senderID,
		client: &http.Client{
			Timeout: 12 * time.Second,
		},
	}
}

func (c *TextSMSClient) IsConfigured() bool {
	return c != nil && strings.TrimSpace(c.ApiKey) != "" && strings.TrimSpace(c.PartnerID) != ""
}

// NormalizeKenyanPhone converts 07XXXXXXXX, +2547XXXXXXXX, etc. to 2547XXXXXXXX
func NormalizeKenyanPhone(phone string) string {
	digits := ""
	for _, ch := range phone {
		if ch >= '0' && ch <= '9' {
			digits += string(ch)
		}
	}

	if strings.HasPrefix(digits, "0") && len(digits) == 10 {
		return "254" + digits[1:]
	}
	if strings.HasPrefix(digits, "254") && len(digits) == 12 {
		return digits
	}
	if strings.HasPrefix(digits, "7") && len(digits) == 9 {
		return "254" + digits
	}
	if strings.HasPrefix(digits, "1") && len(digits) == 9 {
		return "254" + digits
	}

	return digits
}

// SendOTP dispatches an SMS verification code with AutoRead header and optional SMS retriever app hash
func (c *TextSMSClient) SendOTP(mobile, code, appSignature string) error {
	return c.SendOTPContext(context.Background(), mobile, code, appSignature)
}
func (c *TextSMSClient) SendOTPContext(ctx context.Context, mobile, code, appSignature string) error {
	if !c.IsConfigured() {
		return fmt.Errorf("SMS not configured")
	}
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return fmt.Errorf("invalid verification code")
	}
	normalized := NormalizeKenyanPhone(mobile)
	if len(normalized) < 9 {
		return fmt.Errorf("invalid phone number: %s", mobile)
	}

	// Format SMS with Android SMS User Consent and SMS Retriever markers
	var msg string
	if appSignature != "" {
		msg = fmt.Sprintf("<#> Your SIMCOMTRACK verification code is %s. Valid for 5 minutes. Do not share this code.\n%s", code, appSignature)
	} else {
		msg = fmt.Sprintf("<#> Your SIMCOMTRACK verification code is %s. Valid for 5 minutes. Do not share this code.", code)
	}

	reqPayload := textSMSRequest{
		ApiKey:    c.ApiKey,
		PartnerID: c.PartnerID,
		Message:   msg,
		Shortcode: c.SenderID,
		Mobile:    normalized,
	}

	data, err := json.Marshal(reqPayload)
	if err != nil {
		return fmt.Errorf("failed to marshal TextSMS payload: %w", err)
	}

	endpoint := "https://sms.textsms.co.ke/api/services/sendsms/"
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewBuffer(data))
	if err != nil {
		return fmt.Errorf("failed to create TextSMS request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("TextSMS request failed: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16384))
	if err != nil {
		return err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("SMS gateway returned status %d", resp.StatusCode)
	}

	var result struct {
		Responses []struct {
			Code int `json:"response-code"`
		} `json:"responses"`
	}
	if json.Unmarshal(bodyBytes, &result) != nil {
		return fmt.Errorf("invalid SMS gateway response")
	}
	if len(result.Responses) == 0 {
		return fmt.Errorf("SMS gateway returned no delivery result")
	}
	for _, r := range result.Responses {
		if r.Code != 200 {
			return fmt.Errorf("SMS gateway rejected delivery")
		}
	}
	return nil
}
