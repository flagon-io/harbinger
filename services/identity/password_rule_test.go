package identity_test

import (
	"encoding/json/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// The API's sentences for a password it won't take.
const (
	ruleError     = "The password must be at least 15 characters, or 8 with a number and a lowercase letter."
	breachedError = "The password has appeared in a data breach. Choose another."
)

// passwordCases are the rule's edges, each with the error a password breaking it gets ("" when it's taken): signing
// up, changing a password and setting a first one all hold to the same rule.
var passwordCases = []struct {
	password, want string
}{
	{"plumkettleorbit", ""},       // 15 plain letters
	{"kettle42", ""},              // 8, a number and a lowercase letter
	{"kettleab", ruleError},       // 8 without a number
	{"KETTLE42", ruleError},       // 8 without a lowercase letter
	{"plumkettleorbi", ruleError}, // 14 plain letters
	{"kettl42", "The password must be at least 8 characters."}, // 7 with both: short of the schema's least
	{strings.Repeat("x", 1025), "The password must be at most 1024 characters."},
	{breachedPassword, breachedError},
	{"ÅÅÅÅÅÅÅÅÅÅÅÅÅÅ", ruleError}, // 14 characters, though 28 bytes
	{"ÅÅÅÅÅÅÅÅÅÅÅÅÅÅÅ", ""},       // 15 characters
	{"ÅÅÅÅÅÅ٤é", ""},              // 8 characters (14 bytes): a number and a lowercase letter, beyond ASCII
}

// passwordErrors is what a 422's body says about the password: the API's shape, the message and errors by field.
func passwordErrors(t *testing.T, body []byte) []string {
	t.Helper()
	var e struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("the error %s: %v", body, err)
	}
	if e.Message != "The given data was invalid." {
		t.Errorf("the message: %q", e.Message)
	}
	return e.Errors["password"]
}

// passwordBody is a request's body, the password written as JSON writes it.
func passwordBody(t *testing.T, fields map[string]string) string {
	t.Helper()
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// checkRule checks one answer against its case: 422 with the case's sentence on the password, or taken (ok).
func checkRule(t *testing.T, password, want string, code, ok int, body []byte) bool {
	t.Helper()
	if want == "" {
		if code != ok {
			t.Errorf("%.20q: %d %s, want %d", password, code, body, ok)
		}
		return code == ok
	}
	if code != http.StatusUnprocessableEntity {
		t.Errorf("%.20q: %d %s, want 422", password, code, body)
		return false
	}
	if got := passwordErrors(t, body); !slices.Equal(got, []string{want}) {
		t.Errorf("%.20q: %q, want %q", password, got, want)
	}
	return false
}

// Signing up holds to the rule, and only the first five characters of a password's SHA-1 hash ever leave the API.
func TestSignUpKeepsToThePasswordRule(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	for _, c := range passwordCases {
		a.client = newClient() // past codes' limit by network, which a refused sign-up counts toward too
		rec := a.do("", http.MethodPost, "/sign-ups",
			passwordBody(t, map[string]string{"email": address("ada"), "password": c.password, "name": "Ada"}))
		checkRule(t, c.password, c.want, rec.Code, http.StatusAccepted, rec.Body.Bytes())
	}
	a.pwned.mu.Lock()
	defer a.pwned.mu.Unlock()
	if len(a.pwned.asked) == 0 {
		t.Fatal("no password was checked against breaches")
	}
	for _, r := range a.pwned.asked {
		prefix, _ := strings.CutPrefix(r.URL.Path, "/range/")
		if len(prefix) != 5 || r.URL.RawQuery != "" || r.Header.Get("Add-Padding") != "true" {
			t.Errorf("asked Pwned Passwords %s %q, Add-Padding %q: want /range/ and five characters, padded",
				r.Method, r.URL, r.Header.Get("Add-Padding"))
		}
	}
}

// Changing a password holds the new one to the same rule; each one taken becomes the current one.
func TestChangingAPasswordKeepsToTheRule(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.passwordPerson("ada")
	current := firstPassword
	for _, c := range passwordCases {
		rec := a.putPassword(ada.Token,
			passwordBody(t, map[string]string{"current_password": current, "password": c.password}))
		if checkRule(t, c.password, c.want, rec.Code, http.StatusNoContent, rec.Body.Bytes()) {
			current = c.password
		}
	}
	if rec, _ := a.passwordSignIn(ada.User.Email, current); rec.Code != http.StatusCreated {
		t.Errorf("the last password taken: %d, want 201", rec.Code)
	}
}

// Setting a first password, for someone who signs in by codes alone, holds it to the same rule. Each one taken is
// removed again, so the next is a first password too.
func TestSettingAFirstPasswordKeepsToTheRule(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	for _, c := range passwordCases {
		rec := a.putPassword(ada.Token, passwordBody(t, map[string]string{"password": c.password}))
		if checkRule(t, c.password, c.want, rec.Code, http.StatusNoContent, rec.Body.Bytes()) {
			if rec := a.do(ada.Token, http.MethodDelete, "/users/me/password", ""); rec.Code != http.StatusNoContent {
				t.Fatalf("removing it: %d %s", rec.Code, rec.Body)
			}
		}
	}
}
