package config

import (
	"strings"
	"testing"
)

const resendKeyValue, twilioToken = "re_s3cr3tk3y", "s3cr3tt0k3n"

// Outside local, each channel's provider is a choice: unset, unknown, the log in production, or a provider without
// its keys, the process doesn't start, and the error names the setting, never a key.
func TestLoadMessagingFailsClosed(t *testing.T) {
	t.Parallel()
	both := func(email, sms string) map[string]string {
		return map[string]string{"MESSAGING_EMAIL_PROVIDER": email, "MESSAGING_SMS_PROVIDER": sms}
	}
	with := func(m map[string]string, kv ...string) map[string]string {
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	for _, tc := range []struct {
		name  string
		env   Env
		vars  map[string]string
		names string
	}{
		{"staging without an email provider", EnvStaging, map[string]string{"MESSAGING_SMS_PROVIDER": "log"},
			"MESSAGING_EMAIL_PROVIDER"},
		{"production without a text provider", EnvProduction, map[string]string{"MESSAGING_EMAIL_PROVIDER": "none"},
			"MESSAGING_SMS_PROVIDER"},
		{"tests without either", EnvTest, nil, "MESSAGING_EMAIL_PROVIDER"},
		{"an unknown provider", EnvStaging, both("smtp", "log"), "MESSAGING_EMAIL_PROVIDER"},
		{"email's provider for texts", EnvStaging, both("log", "resend"), "MESSAGING_SMS_PROVIDER"},
		{"the log in production", EnvProduction, both("none", "log"), "MESSAGING_SMS_PROVIDER"},
		{"resend without its key", EnvProduction, with(both("resend", "none"), "RESEND_WEBHOOK_SECRET", "whsec_x"),
			"RESEND_API_KEY"},
		{"resend without its webhook secret", EnvProduction, with(both("resend", "none"), "RESEND_API_KEY",
			resendKeyValue), "RESEND_WEBHOOK_SECRET"},
		{"twilio without its sid", EnvStaging, with(both("none", "twilio"), "TWILIO_AUTH_TOKEN", twilioToken),
			"TWILIO_ACCOUNT_SID"},
		{"twilio without its token", EnvStaging, with(both("none", "twilio"), "TWILIO_ACCOUNT_SID", "AC1"),
			"TWILIO_AUTH_TOKEN"},
		{"locally, twilio still needs its keys", EnvLocal, map[string]string{"MESSAGING_SMS_PROVIDER": "twilio"},
			"TWILIO_ACCOUNT_SID"},
		{"an API URL that isn't one", EnvStaging, with(both("none", "twilio"), "TWILIO_ACCOUNT_SID", "AC1",
			"TWILIO_AUTH_TOKEN", twilioToken, "TWILIO_API_URL", "127.0.0.1:4010"), "TWILIO_API_URL"},
	} {
		_, err := LoadMessaging(env(tc.vars), tc.env)
		if err == nil || !strings.HasPrefix(err.Error(), tc.names+" ") {
			t.Errorf("%s: %v, want an error naming %s", tc.name, err, tc.names)
			continue
		}
		if strings.Contains(err.Error(), "s3cr3t") {
			t.Errorf("%s: the error shows a key: %v", tc.name, err)
		}
	}
}

func TestLoadMessaging(t *testing.T) {
	t.Parallel()
	got, err := LoadMessaging(env(nil), EnvLocal)
	if err != nil || got.Email != MessagingLog || got.SMS != MessagingLog {
		t.Errorf("locally, unset: %+v, %v; want the log for both", got, err)
	}
	got, err = LoadMessaging(env(map[string]string{"MESSAGING_EMAIL_PROVIDER": "resend",
		"RESEND_API_KEY": resendKeyValue, "RESEND_WEBHOOK_SECRET": "whsec_x", "MESSAGING_SMS_PROVIDER": "twilio",
		"TWILIO_ACCOUNT_SID": "AC1", "TWILIO_AUTH_TOKEN": twilioToken}), EnvProduction)
	if err != nil || got.ResendAPIKey != resendKeyValue || got.TwilioAuthToken != twilioToken {
		t.Errorf("production with both providers: %v", err)
	}
	if got, err = LoadMessaging(env(map[string]string{"MESSAGING_EMAIL_PROVIDER": "log",
		"MESSAGING_SMS_PROVIDER": "none"}), EnvStaging); err != nil || got.SMS != MessagingNone {
		t.Errorf("staging, the log and none: %+v, %v", got, err)
	}
}
