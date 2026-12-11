package config

import (
	"errors"
	"fmt"
	"net/url"
)

// The providers a workspace's messages go through, by channel: a real one, the log (which records a message and marks
// it delivered, sending nothing), or none, which blocks every message on the channel.
const (
	MessagingNone   = "none"
	MessagingLog    = "log"
	MessagingResend = "resend"
	MessagingTwilio = "twilio"
)

// Messaging is how the installation sends its workspaces' messages (docs/engineering/messaging.md).
type Messaging struct {
	// Email is MESSAGING_EMAIL_PROVIDER: resend, log or none. SMS is MESSAGING_SMS_PROVIDER: twilio, log or none.
	Email, SMS string
	// ResendAPIKey (RESEND_API_KEY) sends through Resend; ResendWebhookSecret (RESEND_WEBHOOK_SECRET) checks what
	// it reports back; ResendAPIURL (RESEND_API_URL), for tests, is where it's called. Never printed.
	ResendAPIKey, ResendWebhookSecret, ResendAPIURL string
	// TwilioAccountSID and TwilioAuthToken (TWILIO_ACCOUNT_SID, TWILIO_AUTH_TOKEN) send through Twilio and check
	// what it sends back; TwilioAPIURL (TWILIO_API_URL), for tests, is where it's called. Never printed.
	TwilioAccountSID, TwilioAuthToken, TwilioAPIURL string
}

// LoadMessaging reads MESSAGING_EMAIL_PROVIDER and MESSAGING_SMS_PROVIDER, and each provider's settings. It fails
// closed: outside local, each must say which provider, none included, so messages are never sent, or not, because
// nobody set it; production never takes the log, which would mark messages delivered that went nowhere; a real
// provider needs its keys, checked only for being set, never printed. Locally, unset is the log.
func LoadMessaging(getenv func(string) string, env Env) (Messaging, error) {
	var m Messaging
	var err error
	if m.Email, err = LocalDefault(getenv, env, "MESSAGING_EMAIL_PROVIDER", MessagingLog); err != nil {
		return Messaging{}, err
	}
	if m.SMS, err = LocalDefault(getenv, env, "MESSAGING_SMS_PROVIDER", MessagingLog); err != nil {
		return Messaging{}, err
	}
	for _, c := range []struct{ name, value, real string }{{"MESSAGING_EMAIL_PROVIDER", m.Email, MessagingResend},
		{"MESSAGING_SMS_PROVIDER", m.SMS, MessagingTwilio}} {
		switch c.value {
		case MessagingNone, c.real:
		case MessagingLog:
			if env == EnvProduction {
				return Messaging{}, fmt.Errorf("%s log is not for production, where it would mark messages "+
					"delivered that went nowhere: use %s or none", c.name, c.real)
			}
		default:
			return Messaging{}, fmt.Errorf("%s %q is not one of %s, %s or %s", c.name, c.value, c.real, MessagingLog,
				MessagingNone)
		}
	}
	if m.Email == MessagingResend {
		m.ResendAPIKey, m.ResendWebhookSecret = getenv("RESEND_API_KEY"), getenv("RESEND_WEBHOOK_SECRET")
		if m.ResendAPIURL, err = providerOrigin(getenv, "RESEND_API_URL"); err != nil {
			return Messaging{}, err
		}
		if m.ResendAPIKey == "" {
			return Messaging{}, errors.New("RESEND_API_KEY is not set: MESSAGING_EMAIL_PROVIDER resend needs it")
		}
		if m.ResendWebhookSecret == "" {
			return Messaging{}, errors.New("RESEND_WEBHOOK_SECRET is not set: MESSAGING_EMAIL_PROVIDER resend " +
				"needs it, to check what Resend reports")
		}
	}
	if m.SMS == MessagingTwilio {
		m.TwilioAccountSID, m.TwilioAuthToken = getenv("TWILIO_ACCOUNT_SID"), getenv("TWILIO_AUTH_TOKEN")
		if m.TwilioAPIURL, err = providerOrigin(getenv, "TWILIO_API_URL"); err != nil {
			return Messaging{}, err
		}
		if m.TwilioAccountSID == "" {
			return Messaging{}, errors.New("TWILIO_ACCOUNT_SID is not set: MESSAGING_SMS_PROVIDER twilio needs it")
		}
		if m.TwilioAuthToken == "" {
			return Messaging{}, errors.New("TWILIO_AUTH_TOKEN is not set: MESSAGING_SMS_PROVIDER twilio needs it")
		}
	}
	return m, nil
}

// providerOrigin reads an optional http(s) origin a provider's API is called at instead of its own.
func providerOrigin(getenv func(string) string, name string) (string, error) {
	v := getenv(name)
	if v == "" {
		return "", nil
	}
	if u, err := url.Parse(v); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New(name + " is not an http(s) origin: unset it for the provider's own API")
	}
	return v, nil
}
