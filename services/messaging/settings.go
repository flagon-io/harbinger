package messaging

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	messagingclient "github.com/flagon-io/harbinger/services/messaging/client"
	"github.com/flagon-io/harbinger/services/messaging/internal/store"
)

// defaults are a workspace's settings until it changes them: 8 a.m. to 8 p.m. in the recipient's day, no zone of
// its own, 60 messages a minute, and no postal address, which marketing email needs.
var defaults = store.GetSettingsRow{WindowStart: "08:00", WindowEnd: "20:00", RatePerMinute: 60}

// Settings are a workspace's sending settings, as the API shows them.
type Settings struct {
	WindowStart   string    `json:"window_start" doc:"When, in the recipient's day, its messages that aren't urgent may start going out: HH:MM, 24-hour." example:"08:00"`
	WindowEnd     string    `json:"window_end" doc:"When they stop: HH:MM, 24-hour, after window_start; 24:00 is midnight." example:"20:00"`
	TimeZone      *string   `json:"time_zone" nullable:"true" doc:"The IANA time zone of a recipient whose own isn't known, or null: then a message that must wait for a window, and has no zone, is blocked." example:"America/Chicago"`
	RatePerMinute int32     `json:"rate_per_minute" doc:"The most messages the workspace sends a minute, of every channel: more wait their turn." example:"60"`
	PostalAddress string    `json:"postal_address" doc:"The workspace's postal address, which every marketing email carries at its foot: a marketing email is blocked while it's empty." example:"100 Main Street, Springfield, IL 62701"`
	Version       int32     `json:"version" doc:"How many times they've been written: 0 until the first change. Send it in If-Match." example:"1"`
	UpdatedAt     time.Time `json:"updated_at" doc:"When they last changed, in UTC: the zero time until the first change." example:"2026-12-10T09:30:00Z"`
}

func toSettings(r store.GetSettingsRow) Settings {
	return Settings{WindowStart: r.WindowStart, WindowEnd: r.WindowEnd, TimeZone: r.TimeZone,
		RatePerMinute: r.RatePerMinute, PostalAddress: r.PostalAddress, Version: r.Version, UpdatedAt: r.UpdatedAt.UTC()}
}

type settingsOutput struct {
	ETag string `header:"ETag" doc:"The settings' version, quoted."`
	Body Settings
}

type updateSettingsInput struct {
	httpapi.InWorkspace
	httpapi.Precondition
	Body struct {
		WindowStart   httpapi.Patch[string] `json:"window_start" required:"false" doc:"When messages may start going out, HH:MM." example:"08:00"`
		WindowEnd     httpapi.Patch[string] `json:"window_end" required:"false" doc:"When they stop, HH:MM; 24:00 is midnight." example:"20:00"`
		TimeZone      httpapi.Patch[string] `json:"time_zone" required:"false" maxLength:"64" doc:"An IANA time zone, or null for none." example:"America/Chicago"`
		RatePerMinute httpapi.Patch[int32]  `json:"rate_per_minute" required:"false" minimum:"1" maximum:"1000" doc:"The most messages a minute, 1 to 1000." example:"60"`
		PostalAddress httpapi.Patch[string] `json:"postal_address" required:"false" maxLength:"500" doc:"The postal address marketing email carries, or null for none." example:"100 Main Street, Springfield, IL 62701"`
	} `contentType:"application/merge-patch+json"`
}

var clock = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$|^24:00$`)

func (s *Service) registerSettings(api huma.API) {
	path := workspacePath("messaging-settings")
	huma.Register(api, huma.Operation{
		OperationID: "get-messaging-settings", Method: http.MethodGet, Path: path, Tags: tags,
		Security:   auth.Workspace(scope.MessagesRead),
		Extensions: httpapi.Permission("messaging-settings:see", httpapi.Tool()),
		Summary:    "Get the workspace's messaging settings",
		Description: "The hours of the recipient's day the workspace's messages that aren't urgent may go out in, " +
			"the time zone of a recipient whose own isn't known, the most it sends a minute, and the postal address " +
			"its marketing email carries. Until changed they're the defaults: 08:00 to 20:00, no zone, 60 a minute, " +
			"no address. Reads only; changes nothing.",
	}, s.getSettings)
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "update-messaging-settings", Method: http.MethodPatch, Path: path, Tags: tags,
		Security:   auth.Workspace(scope.MessagesWrite),
		Extensions: httpapi.Permission("messaging-settings:manage", httpapi.Tool()),
		Summary:    "Change the workspace's messaging settings",
		Description: "Changes only the fields sent, as a JSON merge patch, for the workspace's owners and admins. " +
			"The window applies to messages checked from now on, held ones included; the rules' own hours for " +
			"marketing apply as well, the narrower winning. Send `If-Match` with the version you saw to be refused " +
			"(412) if they changed since, and an `Idempotency-Key` to retry safely.",
	}), s.updateSettings)
}

// settings are the workspace's, or the defaults.
func settings(ctx context.Context, q *store.Queries) (store.GetSettingsRow, error) {
	row, err := q.GetSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return defaults, nil
	}
	return row, err
}

func (s *Service) getSettings(ctx context.Context, _ *httpapi.InWorkspace) (*settingsOutput, error) {
	var row store.GetSettingsRow
	err := s.inTenant(ctx, func(tx pgx.Tx) (err error) {
		row, err = settings(ctx, store.New(tx))
		return err
	})
	if err != nil {
		return nil, err
	}
	return &settingsOutput{ETag: httpapi.VersionTag(row.Version), Body: toSettings(row)}, nil
}

func (s *Service) updateSettings(ctx context.Context, in *updateSettingsInput) (*settingsOutput, error) {
	if err := manager(ctx, messagingclient.ManageSettings); err != nil {
		return nil, err
	}
	want, check, err := in.Expected()
	if err != nil {
		return nil, err
	}
	b := in.Body
	for field, p := range map[string]httpapi.Patch[string]{"window_start": b.WindowStart, "window_end": b.WindowEnd} {
		if p.Null {
			return nil, httpapi.Invalid("body."+field, "can't be cleared")
		}
		if p.Set() && !clock.MatchString(p.Value) {
			return nil, httpapi.Invalid("body."+field, "must be a time of day, HH:MM, 24-hour")
		}
	}
	if b.RatePerMinute.Null {
		return nil, httpapi.Invalid("body.rate_per_minute", "can't be cleared")
	}
	if b.TimeZone.Set() {
		if _, err := time.LoadLocation(b.TimeZone.Value); err != nil || b.TimeZone.Value == "" ||
			b.TimeZone.Value == "Local" {
			return nil, httpapi.Invalid("body.time_zone", "must be an IANA time zone, such as America/Chicago")
		}
	}
	var row store.SaveSettingsRow
	err = s.inTenant(ctx, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		version, err := q.LockSettings(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			version, err = 0, nil
		}
		if err != nil {
			return err
		}
		if check && version != want {
			return httpapi.PreconditionFailed()
		}
		cur, err := settings(ctx, q)
		if err != nil {
			return err
		}
		p := store.SaveSettingsParams{WindowStart: cur.WindowStart, WindowEnd: cur.WindowEnd, TimeZone: cur.TimeZone,
			RatePerMinute: cur.RatePerMinute, PostalAddress: cur.PostalAddress, UpdatedBy: who(ctx)}
		if b.WindowStart.Set() {
			p.WindowStart = b.WindowStart.Value
		}
		if b.WindowEnd.Set() {
			p.WindowEnd = b.WindowEnd.Value
		}
		if p.WindowStart >= p.WindowEnd {
			return httpapi.Invalid("body.window_end", "must be after window_start")
		}
		if b.TimeZone.Sent {
			p.TimeZone = nil
			if b.TimeZone.Set() {
				p.TimeZone = &b.TimeZone.Value
			}
		}
		if b.RatePerMinute.Set() {
			p.RatePerMinute = b.RatePerMinute.Value
		}
		if b.PostalAddress.Sent {
			p.PostalAddress = strings.TrimSpace(b.PostalAddress.Value)
		}
		row, err = q.SaveSettings(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := toSettings(store.GetSettingsRow(row))
	return &settingsOutput{ETag: httpapi.VersionTag(out.Version), Body: out}, nil
}
