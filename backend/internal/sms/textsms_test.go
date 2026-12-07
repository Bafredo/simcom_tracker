package sms

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSMSDeliveryChecksGatewayResult(t *testing.T) {
	for _, test := range []struct {
		body   string
		status int
		ok     bool
	}{{`{"responses":[{"response-code":200}]}`, 200, true}, {`{"responses":[{"response-code":1001}]}`, 200, false}, {`{}`, 200, false}, {`not-json`, 200, false}, {`{"responses":[{"response-code":200}]}`, 503, false}} {
		client := NewTextSMSClient("test-key", "test-partner", "Test")
		client.client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "254700000001") || !strings.Contains(string(body), "123456") {
				t.Fatal("incorrect SMS request")
			}
			return &http.Response{StatusCode: test.status, Body: io.NopCloser(strings.NewReader(test.body)), Header: make(http.Header)}, nil
		})}
		if e := client.SendOTP("0700000001", "123456", ""); (e == nil) != test.ok {
			t.Fatalf("gateway %d %s: %v", test.status, test.body, e)
		}
	}
}

func TestNoImplicitProviderCredentials(t *testing.T) {
	t.Setenv("SMS_API_KEY", "")
	t.Setenv("SMS_PARTNER_ID", "")
	if NewTextSMSClient("", "", "").IsConfigured() {
		t.Fatal("provider enabled without credentials")
	}
}
