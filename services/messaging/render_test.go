package messaging

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRender(t *testing.T) {
	t.Parallel()
	got, missing := render("Hi {{ name }}, see you {{day}}. {{ name }}!", map[string]string{"name": "Ada",
		"day": "<b>Thursday</b>"})
	if got != "Hi Ada, see you <b>Thursday</b>. Ada!" || missing != nil {
		t.Errorf("render: %q %v", got, missing)
	}
	if _, missing := render("{{ b }} {{ a }} {{ b }}", nil); !slices.Equal(missing, []string{"a", "b"}) {
		t.Errorf("missing %v", missing)
	}
	if v := variables("{{ day }}", "{{ name }} {{ day }}", "{{ Not }}"); !slices.Equal(v, []string{"day", "name"}) {
		t.Errorf("variables %v", v)
	}
}

// A text's segments: GSM-7, 160 in one and 153 in each of several, its extension characters counting twice; any
// other character makes it UCS-2, 70 and 67, a character outside the basic plane counting twice.
func TestSegments(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		body string
		want int32
	}{
		{"", 1},
		{strings.Repeat("a", 160), 1},
		{strings.Repeat("a", 161), 2},
		{strings.Repeat("a", 306), 2},
		{strings.Repeat("a", 307), 3},
		{strings.Repeat("€", 80), 1},
		{strings.Repeat("€", 81), 2},
		{strings.Repeat("é", 160), 1},
		{strings.Repeat("ê", 70), 1},
		{strings.Repeat("ê", 71), 2},
		{strings.Repeat("😀", 35), 1},
		{strings.Repeat("😀", 36), 2},
	} {
		if got := segments(tc.body); got != tc.want {
			t.Errorf("segments of %d characters %q...: %d, want %d", len([]rune(tc.body)),
				string([]rune(tc.body + " ")[:1]), got, tc.want)
		}
	}
}

func TestKeywords(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]string{"STOP": "stop", " stop. ": "stop", "Unsubscribe": "stop",
		"stop texting me please": "", "START": "start", "yes": "start", "HELP": "help", "info?": "help", "": ""} {
		if got := keyword(body); got != want {
			t.Errorf("keyword(%q): %q, want %q", body, got, want)
		}
	}
}

// Twilio's signature, by its documented example: the URL, then each field's name and value sorted by name.
func TestTwilioSignature(t *testing.T) {
	t.Parallel()
	form := url.Values{"CallSid": {"CA1234567890ABCDE"}, "Caller": {"+12349013030"}, "Digits": {"1234"},
		"From": {"+12349013030"}, "To": {"+18005551212"}}
	u := "https://mycompany.com/myapp.php?foo=1&bar=2"
	const token, want = "12345", "0/KCTR6DLpKmkAf8muzZqo1nDgQ="
	if !twilioSigned(token, u, form, want) {
		t.Error("Twilio's own example doesn't check")
	}
	if twilioSigned(token, u, form, "") || twilioSigned("other", u, form, want) ||
		twilioSigned(token, u+"&x=1", form, want) {
		t.Error("a signature checks for what it doesn't sign")
	}
}

// Resend's signature, by its signing library's documented example: the ID, the time and the body.
func TestResendSignature(t *testing.T) {
	t.Parallel()
	key := resendKey("whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw")
	now := time.Unix(1614265330, 0)
	body := []byte(`{"test": 2432232314}`)
	const id, want = "msg_p5jXN8AQM9LWM0D4loKWxJek", "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE="
	if !resendSigned(key, id, "1614265330", "v1,bm90IGl0 "+want, body, now) {
		t.Error("the signing library's own example doesn't check")
	}
	if resendSigned(key, id, "1614265330", want, body, now.Add(6*time.Minute)) {
		t.Error("a stale signature checks")
	}
	if resendSigned(key, id, "1614265330", want, []byte(`{"test": 1}`), now) ||
		resendSigned(nil, id, "1614265330", want, body, now) {
		t.Error("a signature checks for what it doesn't sign")
	}
}
