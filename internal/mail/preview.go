package mail

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Preview is one email the platform sends, as the design system's gallery shows it (/design-system/emails): what it
// is, when it's sent, and the message itself, built with sample data by the same function that builds the real one,
// so the gallery shows exactly what's sent.
type Preview struct {
	// ID names it within its service, in kebab-case: its page's address and its files' names (sign-in-code).
	ID string
	// Name is what the gallery calls it (Sign-in code).
	Name string
	// Description says when it's sent, as a sentence.
	Description string
	// Message is the email as sent, with sample data: a neutral name, example.com addresses, and fixed codes and
	// dates, so the gallery comes out the same every time it's generated. Never a real person's data.
	Message Message
}

// Previewer is a service that sends email, beside service.Service: the API's gallery collects each hosted service's
// (harbinger emails). Every email the service can send has a preview, each variant whose words differ its own, in
// the order its gallery lists them.
type Previewer interface {
	EmailPreviews() []Preview
}

var previewID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Check returns what's wrong with one service's previews: an ID that isn't kebab-case or is used twice, a field
// left empty, or a message to anything but an example.com address.
func Check(previews []Preview) error {
	var errs []error
	seen := map[string]bool{}
	for _, p := range previews {
		if !previewID.MatchString(p.ID) {
			errs = append(errs, fmt.Errorf("preview %q: its ID isn't kebab-case", p.ID))
		}
		if seen[p.ID] {
			errs = append(errs, fmt.Errorf("preview %q: its ID is used twice", p.ID))
		}
		seen[p.ID] = true
		if p.Name == "" || p.Description == "" || p.Message.Subject == "" || p.Message.Text == "" {
			errs = append(errs, fmt.Errorf("preview %q: it needs a name, a description, a subject and a text", p.ID))
		}
		if _, domain, _ := strings.Cut(p.Message.To, "@"); domain != "example.com" &&
			!strings.HasSuffix(domain, ".example.com") {
			errs = append(errs, fmt.Errorf("preview %q: it's to %q, not an example.com address", p.ID, p.Message.To))
		}
	}
	return errors.Join(errs...)
}
