package webhooks

import (
	"context"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/flagon-io/harbinger/internal/httpapi"
)

// EventType is a kind of event a webhook can be sent: its name, what it means, and the scope a subscriber needs to
// receive it. A type is registered only once something sends it: the catalog promises nothing it doesn't deliver.
type EventType struct {
	// Name is how a webhook subscribes to it, and its body's type: <resource>.<action>, or a word of the
	// platform's own (ping).
	Name string
	// Description says when it's sent.
	Description string
	// Scope is what a subscriber needs to receive it (internal/scope), or empty for one every webhook gets.
	Scope string
	// Always is a type every webhook receives, unsubscribed: it can't be chosen, or left out.
	Always bool
}

// Ping is the event a webhook is sent to check it: when it's added, and whenever someone asks (POST
// .../webhooks/{webhookId}/pings).
const Ping = "ping"

// eventTypes is the catalog. A workspace's own events (a member added, an invitation accepted) join it with the
// producers that send them, which wait on the event spine (docs/engineering/open-work.md).
var eventTypes = []EventType{
	{Name: Ping, Description: "Sent to check a webhook: when it's added, and whenever you ask. Every webhook " +
		"receives it.", Always: true},
}

// EventTypes is every type a webhook can be sent, by name.
func EventTypes() []EventType {
	all := slices.Clone(eventTypes)
	slices.SortFunc(all, func(a, b EventType) int {
		switch {
		case a.Name < b.Name:
			return -1
		case a.Name > b.Name:
			return 1
		}
		return 0
	})
	return all
}

// subscribable reports whether a webhook may subscribe to the type with this name: one in the catalog that isn't
// sent to every webhook anyway.
func subscribable(name string) bool {
	i := slices.IndexFunc(eventTypes, func(t EventType) bool { return t.Name == name })
	return i >= 0 && !eventTypes[i].Always
}

// EventTypeOut is an event type as the API shows it.
type EventTypeOut struct {
	Name        string `json:"name" doc:"The type's name: what a webhook subscribes to, and its deliveries' type." example:"ping"`
	Description string `json:"description" doc:"When it's sent." example:"Sent to check a webhook: when it's added, and whenever you ask. Every webhook receives it."`
	Scope       string `json:"scope" doc:"The scope a subscriber needs to receive it, or empty for none." example:""`
	Always      bool   `json:"always" doc:"Whether every webhook receives it, without subscribing: it can't be chosen in event_types." example:"true"`
}

type listEventTypesInput struct {
	httpapi.Page
}

type listEventTypesOutput struct {
	Link string         `header:"Link" doc:"The next page, as <url>; rel=\"next\", when there is one."`
	Body []EventTypeOut `nullable:"false"`
}

func (s *Service) registerEventTypes(api huma.API) {
	tags := []string{"Webhooks"}
	huma.Register(api, huma.Operation{
		OperationID: "list-webhook-event-types", Method: http.MethodGet, Path: "/webhook-event-types", Tags: tags,
		Middlewares: huma.Middlewares{func(ctx huma.Context, next func(huma.Context)) {
			ctx.SetHeader("Cache-Control", "public, max-age=300") // the same for everyone, and changes with a deploy
			next(ctx)
		}},
		Summary: "List the webhook event types",
		Description: "Every type of event a webhook can be sent: when each is sent, and the scope a subscriber " +
			"needs. Only what's delivered today is listed; more come as they're sent. Anyone may ask. A page at a " +
			"time, by name: `limit` of them (25 unless it says, 100 at most), and, when there are more, the next " +
			"page's URL in `Link` (rel=\"next\").",
	}, s.listEventTypes)
}

func (s *Service) listEventTypes(ctx context.Context, in *listEventTypesInput) (*listEventTypesOutput, error) {
	var after string
	ok, err := in.After(ctx, &after)
	if err != nil {
		return nil, err
	}
	var rows []EventType
	for _, t := range EventTypes() {
		if (!ok || t.Name > after) && len(rows) < int(in.Fetch()) {
			rows = append(rows, t)
		}
	}
	rows, link, err := httpapi.Paginate(ctx, in.Page, rows, func(t EventType) any { return t.Name })
	if err != nil {
		return nil, err
	}
	out := make([]EventTypeOut, 0, len(rows))
	for _, t := range rows {
		out = append(out, EventTypeOut(t))
	}
	return &listEventTypesOutput{Link: link, Body: out}, nil
}
