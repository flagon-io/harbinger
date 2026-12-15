package connectors

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/connectors/internal/store"
)

// Every connection can be tested (docs/engineering/architecture.md#every-connection-can-be-tested): the Test action
// runs what the connection does, for real, with its own access, and answers each step in order, passed, failed with a
// plain reason and what to fix, or skipped once an earlier one failed. Nothing is claimed for a step it never reached,
// and nothing the provider sent is in the answer. The result is kept as the connection's last test, and in its
// activity.

// The steps, in order.
const (
	stepConfigured    = "configured"
	stepAuthorization = "authorization"
	stepAccount       = "account"
	stepPermissions   = "permissions"
	stepRead          = "read"
	stepWrite         = "write"
)

// testsPerHour is how many tests a connection may run an hour.
const testsPerHour = 10

func (s *Service) registerTests(api huma.API) {
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "test-workspace-connection", Security: auth.User(scope.ConnectionsWrite),
		Extensions: httpapi.AnyMember(httpapi.Tool()),
		Method:     http.MethodPost, Path: connections + "/{connectionId}/tests", Tags: []string{"Connections"},
		Middlewares: httpapi.NoStore(),
		Summary:     "Test a connection",
		Description: "Tests the connection now, for real, with its own access (test my connections): whether the " +
			"server has the provider's OAuth app, whether its access still works, whether it's the account " +
			"connected, whether it was granted what the connector needs, and whether reading (and for a calendar, " +
			"writing) works. Each step is passed, failed (with a plain reason and what to do) or skipped once an " +
			"earlier step failed, and `summary` says the result in one sentence. Nothing the other system answered " +
			"is in it. It's kept as the connection's `last_test`, and in its activity. A member tests their own; " +
			"owners and admins the workspace's. Ten an hour a connection (429 past that).",
	}), s.test)
}

type testOutput struct {
	Body ConnectionTest
}

func (s *Service) test(ctx context.Context, in *ConnectionPath) (*testOutput, error) {
	m, user, r, err := s.load(ctx, in.ConnectionID.UUID())
	if err != nil {
		return nil, err
	}
	if !mayAct(ctx, user, r) {
		if r.UserID != nil {
			return nil, errNotYours
		}
		return nil, errManagersOnly
	}
	// Rate limited by the connection's own recent tests.
	var recent int
	err = s.inTenant(ctx, m.Workspace, func(_ pgx.Tx, q *store.Queries) error {
		rows, err := q.ListActivity(ctx, store.ListActivityParams{ConnectionID: r.ID, RowLimit: 50})
		for _, a := range rows {
			if a.Kind == "test" && s.now().Sub(a.At) < time.Hour {
				recent++
			}
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if recent >= testsPerHour {
		return nil, httpapi.NewError(http.StatusTooManyRequests, "This connection has been tested 10 times in the "+
			"last hour: try again later.")
	}
	c, _ := connectorBySlug(r.Connector)
	started := s.now()
	t := s.run(ctx, m.Workspace, r, c)
	t.At = s.now().UTC()
	raw, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	failure := ""
	revoked := false
	if !t.Passed {
		for _, st := range t.Steps {
			if st.Status == "failed" {
				failure = st.Message
				if st.Fix != "" {
					failure += " " + st.Fix
				}
				revoked = st.Step == stepAuthorization && strings.Contains(st.Message, "no longer accepts")
				break
			}
		}
	}
	err = s.inTenant(ctx, m.Workspace, func(tx pgx.Tx, q *store.Queries) error {
		if err := idempotencyClaim(ctx, tx); err != nil {
			return err
		}
		if err := q.SaveTest(ctx, store.SaveTestParams{ID: r.ID, LastTest: raw}); err != nil {
			return err
		}
		return s.record(ctx, q, r.ID, activity{kind: "test", ok: t.Passed, summary: t.Summary,
			duration: s.now().Sub(started), by: &user}, failure, revoked)
	})
	if err != nil {
		return nil, err
	}
	return &testOutput{Body: t}, nil
}

// run is the test itself.
func (s *Service) run(ctx context.Context, workspace uuid.UUID, r conn, c Connector) ConnectionTest {
	steps := []ConnectionTestStep{
		{Step: stepConfigured, Title: "This server can connect to " + providerName(c)},
		{Step: stepAuthorization, Title: "The connection's access works"},
		{Step: stepAccount, Title: "It's the account that was connected"},
		{Step: stepPermissions, Title: "It allowed everything " + c.Name + " needs"},
	}
	// Then each capability's own steps, in the order the connector declares them.
	for _, capability := range c.Capabilities {
		switch capability {
		case CapabilityCalendar:
			steps = append(steps, ConnectionTestStep{Step: stepRead, Title: "Reads your calendar"},
				ConnectionTestStep{Step: stepWrite, Title: "Can add what's assigned to you"})
		case CapabilityContacts:
			steps = append(steps, ConnectionTestStep{Step: stepRead, Title: "Reads the contacts"})
		}
	}
	i := 0
	pass := func(msg string) { steps[i].Status, steps[i].Message = "passed", msg; i++ }
	fail := func(msg, fix string) ConnectionTest {
		steps[i].Status, steps[i].Message, steps[i].Fix = "failed", msg, fix
		for j := i + 1; j < len(steps); j++ {
			steps[j].Status, steps[j].Message = "skipped", "Not checked: an earlier step failed."
		}
		return ConnectionTest{Passed: false, Steps: steps,
			Summary: c.Name + " isn't working: " + strings.ToLower(steps[i].Title[:1]) + steps[i].Title[1:] +
				" failed. " + msg + " " + fix}
	}
	if why := s.availability(c); why != nil {
		return fail(why.Reason+": this server doesn't have "+providerName(c)+"'s OAuth app.", why.Note)
	}
	pass("This server has " + providerName(c) + "'s OAuth app.")

	access, err := s.access(ctx, workspace, r.ID)
	if err != nil {
		if errors.Is(err, ErrRevoked) {
			return fail(c.Name+" no longer accepts this connection's access: it was revoked, expired, or the "+
				"account's password changed.", "Connect it again.")
		}
		return fail(reasonOf(c, err), "Test again in a few minutes.")
	}
	pass("Its access works: " + providerName(c) + " gave a current token.")

	p := s.provider(c)
	account, err := p.Account(ctx, access)
	if err != nil {
		return fail(reasonOf(c, err), "Test again in a few minutes.")
	}
	if account.ID != r.AccountID {
		return fail("The access answers for a different account from the one connected.",
			"Disconnect it, and connect the account you mean.")
	}
	pass("It's " + account.Email + ", the account connected.")

	if missing := missingScopes(c, r.Scopes); len(missing) > 0 {
		return fail("It wasn't granted everything "+c.Name+" asks for.",
			"Connect it again, and leave every permission it asks for checked.")
	}
	pass("It allowed everything " + c.Name + " asks for.")

	for _, capability := range c.Capabilities {
		switch capability {
		case CapabilityCalendar:
			writable, err := p.CalendarAccess(ctx, access)
			if err != nil {
				if errors.Is(err, ErrForbidden) {
					return fail(c.Name+" refused to show the calendar.", "Connect it again and allow calendar access.")
				}
				return fail(reasonOf(c, err), "Test again in a few minutes.")
			}
			pass("Your calendar answered: we can read when you're busy.")
			if !writable {
				return fail("The account can't add events to its main calendar.",
					"Use an account that owns its calendar, or ask its owner to let it make changes.")
			}
			pass("We can add what's assigned to you to your calendar.")
		case CapabilityContacts:
			list, _, err := p.Contacts(ctx, access, "")
			if err != nil {
				if errors.Is(err, ErrForbidden) {
					return fail(c.Name+" refused to show the contacts.", "Connect it again and allow contacts access.")
				}
				return fail(reasonOf(c, err), "Test again in a few minutes.")
			}
			if len(list) == 0 {
				pass("The contacts answered: the account has none to import yet.")
			} else {
				pass("The contacts answered: we can read them to import.")
			}
		}
	}
	return ConnectionTest{Passed: true, Steps: steps, Summary: c.Name + " is working: every check passed."}
}

// providerName is the provider a connector speaks to, as people name it.
func providerName(c Connector) string {
	switch c.Provider {
	case providerGoogle:
		return "Google"
	case providerMicrosoft:
		return "Microsoft"
	case providerTest:
		return "the test provider"
	}
	return c.Name
}

// typeidEntry is an entry's ID as its marker on an event carries it.
func typeidEntry(id uuid.UUID) string { return typeid.CalendarEntryID(id).String() }
