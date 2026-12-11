package connectors

import (
	"fmt"
	"hash/fnv"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/services/connectors/fake"
)

// The test provider is the connectors' tests' fake provider (services/connectors/fake), built in, for trying
// connections where nobody has an account to connect: local by default, staging when its operator says so
// (CONNECTORS_TEST_PROVIDERS), never production. It speaks Google's protocol, in process, with no network: the same
// OAuth with PKCE, the same sync tokens, the same Test. Its sign-in approves itself as a made-up account, its calendar
// and contacts are made up, and everything read from it is marked as test data wherever it appears.

const providerTest = "test"

// testConnectors are the catalog's test connectors, listed only where test providers are on.
var testConnectors = []Connector{
	{Slug: "test-calendar", Name: "Test calendar", Provider: providerTest, Category: CategoryCalendar,
		Capabilities: []string{CapabilityCalendar},
		Owners:       []string{OwnerMember}, Publisher: "Harbinger", Test: true,
		Description: "A built-in calendar with made-up events, for trying calendar sync without an account: no " +
			"real calendar is touched.",
		Asks:   []string{"Nothing real: it signs in as a made-up account, and its events are test data"},
		scopes: []string{"openid", "email", "https://www.googleapis.com/auth/calendar.events"}},
	{Slug: "test-contacts", Name: "Test contacts", Provider: providerTest, Category: CategoryContacts,
		Capabilities: []string{CapabilityContacts},
		Owners:       []string{OwnerWorkspace}, Publisher: "Harbinger", Test: true,
		Description: "Built-in made-up contacts, for trying a contacts import without an account: they're marked " +
			"as test data.",
		Asks:   []string{"Nothing real: it signs in as a made-up account, and its contacts are test data"},
		scopes: []string{"openid", "email", "https://www.googleapis.com/auth/contacts.readonly"}},
}

// catalog is the connectors this server lists: every real one, and the test ones where test providers are on.
func (s *Service) catalog() []Connector {
	if _, on := s.providers[providerTest]; on {
		return slices.Concat(catalog, testConnectors, planned)
	}
	return slices.Concat(catalog, planned)
}

// testProvider is a provider speaking Google's protocol to the fake, in process. Its authorization URL is the fake's
// answer itself, straight back to the callback with a code: there's nobody to sign in as.
type testProvider struct {
	*google
	fake *fake.Fake
}

// testBase is the fake's made-up origin: requests to it never leave the process.
const testBase = "https://test-provider.invalid"

// NewTestProvider is the test provider, on its own fake.
func NewTestProvider() Provider {
	f := fake.New(fake.Account{ID: "test-account", Email: "test.person@example.com"})
	f.Seed = seed
	// Its notifications go out over the network, to the API's public address, as a provider's would.
	f.Notifier = httpClient
	return newTestProvider(f)
}

func newTestProvider(f *fake.Fake) *testProvider {
	client := &http.Client{Timeout: 20 * time.Second, Transport: fake.Transport{H: f.Handler()},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	app := config.OAuthApp{ClientID: "harbinger-test-provider", ClientSecret: "not-a-secret"}
	f.ClientID, f.ClientSecret = app.ClientID, app.ClientSecret
	urls := GoogleURLs{Authorize: fake.GoogleAuthorize(testBase), Token: fake.GoogleToken(testBase),
		Revoke: fake.GoogleRevoke(testBase), UserInfo: fake.GoogleUserInfo(testBase),
		Calendar: fake.GoogleCalendar(testBase), People: fake.GooglePeople(testBase)}
	return &testProvider{google: newGoogle(providerTest, app, urls, client), fake: f}
}

func (t *testProvider) AuthorizeURL(state, challenge, redirect string, scopes []string) string {
	to, err := t.fake.Authorize(map[string][]string{"response_type": {"code"}, "client_id": {t.app.ClientID},
		"redirect_uri": {redirect}, "scope": {strings.Join(scopes, " ")}, "state": {state}, "code_challenge": {challenge},
		"code_challenge_method": {"S256"}})
	if err != nil {
		return redirect + "?error=server_error"
	}
	return to
}

// seed is the test account's made-up calendar and contacts: a few busy hours on each of the next ten weekdays, one
// marked free and one all-day, and a short list of contacts, one with no address and one twice. Everything is on
// example.com.
func seed(account string) ([]fake.Event, []fake.Contact) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(account))
	n := int(h.Sum32() % 3)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	var evs []fake.Event
	titles := []string{"Team standup", "Planning", "Customer call", "Focus time", "Supplier review"}
	for d, added := 0, 0; added < 10; d++ {
		day := today.AddDate(0, 0, d)
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			continue
		}
		added++
		start := day.Add(time.Duration(9+(added+n)%3) * time.Hour)
		evs = append(evs, fake.Event{Title: titles[added%len(titles)], Start: start, End: start.Add(time.Hour)},
			fake.Event{Title: "Lunch", Start: day.Add(12 * time.Hour), End: day.Add(13 * time.Hour),
				Free: added%4 == 0})
		if added == 5 {
			evs = append(evs, fake.Event{Title: "Offsite", Start: day, End: day.AddDate(0, 0, 1), AllDay: true})
		}
	}
	names := []string{"Avery Lin", "Jordan Patel", "Sam Okafor", "Riley Chen", "Morgan Diaz", "Casey Novak",
		"Taylor Brooks", "Jamie Reyes", "Quinn Foster", "Drew Kim"}
	companies := []string{"Northwind Supply", "Bluebird Services", "Cedar & Co.", ""}
	var cs []fake.Contact
	for i, name := range names {
		cs = append(cs, fake.Contact{ID: fmt.Sprintf("c%02d", i), Name: name,
			Email: fmt.Sprintf("person%02d@example.com", i), Phone: fmt.Sprintf("+1 555 01%02d", i),
			Company: companies[i%len(companies)]})
	}
	cs = append(cs, fake.Contact{ID: "c90", Phone: "+1 555 0190"},
		fake.Contact{ID: "c91", Name: "Avery Lin", Email: "person00@example.com"})
	return evs, cs
}
