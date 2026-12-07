package config

import "testing"

func TestProviderCredentialsHaveNoEmbeddedDefaults(t *testing.T) {
	for _, key := range []string{"RESEND_API_KEY", "SMS_API_KEY", "SMS_PARTNER_ID"} {
		t.Setenv(key, "")
	}
	c := LoadConfig()
	if c.ResendAPIKey != "" || c.SMSApiKey != "" || c.SMSPartnerID != "" {
		t.Fatal("provider configured without explicit credentials")
	}
}
func TestPublicApplicationURLValidation(t *testing.T) {
	for _, raw := range []string{"javascript:alert(1)", "https://user:password@example.com", "https://example.com?token=abc", "https://example.com/#fragment"} {
		c := &Config{PublicAppURL: raw}
		if c.Validate() == nil {
			t.Fatalf("unsafe app URL accepted: %s", raw)
		}
	}
	if e := (&Config{PublicAppURL: "https://example.com/track"}).Validate(); e != nil {
		t.Fatal(e)
	}
}
