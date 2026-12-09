package mail

import (
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	t.Parallel()
	ok := Preview{ID: "sign-in-code", Name: "Sign-in code", Description: "When someone asks for a code.",
		Message: Message{To: "alex@example.com", Subject: "Your code", Text: "123456\n"}}
	if err := Check([]Preview{ok, {ID: "other", Name: "x", Description: "x",
		Message: Message{To: "a@mail.example.com", Subject: "x", Text: "x"}}}); err != nil {
		t.Errorf("good previews: %v", err)
	}
	cases := map[string]func(p *Preview){
		"kebab-case":  func(p *Preview) { p.ID = "Sign_In" },
		"a name":      func(p *Preview) { p.Name = "" },
		"a text":      func(p *Preview) { p.Message.Text = "" },
		"example.com": func(p *Preview) { p.Message.To = "alex@mail.test" },
	}
	for want, change := range cases {
		p := ok
		change(&p)
		if err := Check([]Preview{p}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want an error saying %q, got %v", want, err)
		}
	}
	if err := Check([]Preview{ok, ok}); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("an ID used twice: %v", err)
	}
}
