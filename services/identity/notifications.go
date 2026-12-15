package identity

import (
	"context"
	"errors"
	"net/http"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	identityclient "github.com/flagon-io/harbinger/services/identity/client"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// Notifications: where, and whether, what Harbinger sends a person reaches them. Only identity knows a person's
// addresses, so every service's mail to a person goes through it (identityclient.Tell), naming its category, and the
// workspace it's about if one; identity decides by the person's settings here.
//
//   - Security and account mail (sign-in codes, word of changes to how they sign in, an app given access, and, to a
//     workspace's owners, its access tokens, recovery codes and verified domains) always goes, to the address it's
//     about or their primary: a setting here never stops or moves it, a workspace's route included, so no one who gets
//     into an account can quietly silence what would tell its owner.
//   - Any other category goes unless they've turned it off, to the address they route its workspace's mail to (one of
//     their proven addresses, for a workspace they're in), else their default address for notifications, else their
//     primary.
//
// A category is on or off by channel. Email is the one channel today: the model keeps a channel beside each choice,
// so another is a new value, not a new shape.

// channelEmail is the one channel so far.
const channelEmail = "email"

// notificationCategory is a kind of notification, as people see it.
type notificationCategory struct {
	ID          string
	Name        string
	Description string
	// Required is mail that always goes, whatever the person's settings: RequiredReason says why.
	Required       bool
	RequiredReason string
	// ByDefault is whether it goes by email until they say.
	ByDefault bool
}

// notificationCategories is the catalog: every category a service may send, in the order people see them.
var notificationCategories = []notificationCategory{
	{
		ID:   identityclient.CategorySecurity,
		Name: "Security and your account",
		Description: "Sign-in codes, and word of changes to how you sign in: your password, your addresses, " +
			"personal access tokens, and apps given access to your account. For a workspace you own, word of its " +
			"access tokens, its recovery codes used and its verified domains.",
		Required: true, ByDefault: true,
		RequiredReason: "Always sent, to your primary address or the address it's about, so nobody who gets into " +
			"your account can quietly turn off what would tell you.",
	},
	{
		ID:   identityclient.CategoryInvitations,
		Name: "Invitations",
		Description: "When someone invites your account to join a workspace. The invitation waits for you in the " +
			"app either way. An invitation sent to one of your addresses, rather than your account, always goes to " +
			"that address.",
		ByDefault: true,
	},
}

// categoryByID is the catalog's category with this ID.
func categoryByID(id string) (notificationCategory, bool) {
	for _, c := range notificationCategories {
		if c.ID == id {
			return c, true
		}
	}
	return notificationCategory{}, false
}

// errNoDelivery is a message identity won't send: the person turned its category off.
var errNoDelivery = errors.New("identity: the person turned this category off")

// deliveryAddress is where a message of category, about workspace if it's about one, goes to user by email:
// errNoDelivery when they've turned it off; pgx.ErrNoRows when there's no such person.
func deliveryAddress(ctx context.Context, q *store.Queries, user uuid.UUID, c notificationCategory,
	workspace *uuid.UUID) (string, error) {
	if c.Required {
		u, err := q.UserByID(ctx, user)
		return u.Email, err
	}
	d, err := q.NotificationDelivery(ctx, store.NotificationDeliveryParams{UserID: user, Category: c.ID,
		WorkspaceID: workspace, ByDefault: c.ByDefault})
	if err != nil {
		return "", err
	}
	if !d.Enabled {
		return "", errNoDelivery
	}
	return d.Email, nil
}

func (s *Service) registerNotifications(api huma.API) {
	tags := []string{accountTag}
	noStore := httpapi.NoStore()
	const path = "/users/me/notification-settings"
	huma.Register(api, huma.Operation{
		OperationID: "get-current-user-notification-settings", Security: auth.User(scope.UserRead),
		Method: http.MethodGet, Path: path, Tags: tags,
		Middlewares: noStore,
		Summary:     "Get your notification settings",
		Description: "Where Harbinger's notifications reach you, and which: your default address for them (`email`; " +
			"`email_id` null means your primary address, whichever it is), the address you've routed each " +
			"workspace's notifications to (`workspaces`), and each category with whether it reaches you by each " +
			"channel. Email is the one channel. A `required` category always reaches you, whatever you set: " +
			"security and account mail goes to your primary address, or the address it's about.",
		Extensions: httpapi.NotTool("a person's own account settings, changed in Settings"),
	}, s.getNotificationSettings)
	huma.Register(api, huma.Operation{
		OperationID: "update-current-user-notification-settings", Security: auth.User(scope.UserWrite),
		Method: http.MethodPatch, Path: path, Tags: tags,
		Middlewares: noStore,
		Summary:     "Choose your default address for notifications",
		Description: "Changes what's sent, as a JSON merge patch: `email_id`, one of your verified addresses (422 " +
			"for one that isn't, or isn't verified), or null for your primary address, whichever it is. Removing " +
			"the address later puts you back on your primary. Answers with your settings.",
		Extensions: httpapi.NotTool("a person's own account settings, changed in Settings"),
	}, s.updateNotificationSettings)
	huma.Register(api, huma.Operation{
		OperationID: "update-current-user-notification-category", Security: auth.User(scope.UserWrite),
		Method: http.MethodPatch, Path: path + "/categories/{categoryId}", Tags: tags,
		Middlewares: noStore,
		Summary:     "Turn a category of notifications on or off",
		Description: "Changes, as a JSON merge patch, whether a category reaches you by each channel: `email`, true " +
			"or false. A category that isn't in your settings is 404; a `required` one can't be turned off (422). " +
			"Answers with your settings.",
		Extensions: httpapi.NotTool("a person's own account settings, changed in Settings"),
	}, s.updateNotificationCategory)
	huma.Register(api, huma.Operation{
		OperationID: "update-current-user-notification-workspace", Security: auth.User(scope.UserWrite),
		Method: http.MethodPut, Path: path + "/workspaces/{workspaceId}", Tags: tags,
		Middlewares: noStore,
		Summary:     "Route a workspace's notifications",
		Description: "Sends notifications about one of your workspaces to one of your verified addresses " +
			"(`email_id`, 422 for one that isn't) instead of your default. A workspace you're not in is 404. " +
			"Removing the address later removes the route. Security and account mail never follows it. Answers " +
			"with your settings.",
		Extensions: httpapi.AnyMember(httpapi.NotTool("a person's own account settings, changed in Settings")),
	}, s.putNotificationRoute)
	huma.Register(api, huma.Operation{
		OperationID: "delete-current-user-notification-workspace", Security: auth.User(scope.UserWrite),
		Method: http.MethodDelete, Path: path + "/workspaces/{workspaceId}", Tags: tags,
		Middlewares:   noStore,
		DefaultStatus: http.StatusNoContent,
		Summary:       "Stop routing a workspace's notifications",
		Description: "Sends notifications about one of your workspaces to your default address again. Idempotent: " +
			"a workspace with no route is 204 too. A workspace you're not in is 404.",
		Extensions: httpapi.AnyMember(httpapi.NotTool("a person's own account settings, changed in Settings")),
	}, s.deleteNotificationRoute)
}

// NotificationSettings is where, and which, notifications reach a person.
type NotificationSettings struct {
	EmailID    *typeid.EmailID        `json:"email_id" nullable:"true" doc:"The default address you chose for notifications, by its ID, or null: your primary address, whichever it is."`
	Email      string                 `json:"email" format:"email" doc:"Where notifications reach you unless a workspace's route says otherwise." example:"ada@example.com"`
	Workspaces []NotificationRoute    `json:"workspaces" nullable:"false" doc:"The workspaces whose notifications you send to another address."`
	Categories []NotificationCategory `json:"categories" nullable:"false" doc:"Every category of notification, in the order to show them."`
}

// NotificationRoute is one workspace's notifications, sent to another of a person's addresses.
type NotificationRoute struct {
	WorkspaceID typeid.WorkspaceID `json:"workspace_id" doc:"The workspace's ID."`
	EmailID     typeid.EmailID     `json:"email_id" doc:"The address's ID."`
	Email       string             `json:"email" format:"email" doc:"The address." example:"ada@acme.example.com"`
}

// NotificationCategory is a kind of notification, and whether it reaches the person by each channel.
type NotificationCategory struct {
	ID             string               `json:"id" doc:"The category's ID." example:"invitations"`
	Name           string               `json:"name" doc:"Its name, as people see it." example:"Invitations"`
	Description    string               `json:"description" doc:"What it is." example:"When someone invites your account to join a workspace."`
	Required       bool                 `json:"required" doc:"Whether it always reaches you, whatever you set." example:"false"`
	RequiredReason *string              `json:"required_reason" nullable:"true" doc:"Why it always reaches you, when it does; otherwise null." example:"Always sent, so nobody who gets into your account can quietly turn off what would tell you."`
	Channels       NotificationChannels `json:"channels" doc:"Whether it reaches you by each channel."`
}

// NotificationChannels is whether a category reaches a person by each channel: email alone, so far.
type NotificationChannels struct {
	Email bool `json:"email" doc:"Whether it reaches you by email." example:"true"`
}

type notificationSettingsOutput struct{ Body NotificationSettings }

type updateNotificationSettingsInput struct {
	Body struct {
		EmailID httpapi.Patch[typeid.EmailID] `json:"email_id" required:"false" doc:"One of your verified addresses, by its ID, for notifications to reach you at; null for your primary address."`
	} `contentType:"application/merge-patch+json"`
}

type updateNotificationCategoryInput struct {
	CategoryID string `path:"categoryId" doc:"The category's ID." example:"invitations"`
	Body       struct {
		Email httpapi.Patch[bool] `json:"email" required:"false" doc:"Whether it reaches you by email." example:"false"`
	} `contentType:"application/merge-patch+json"`
}

type putNotificationRouteInput struct {
	httpapi.InWorkspace
	Body struct {
		EmailID typeid.EmailID `json:"email_id" doc:"One of your verified addresses, by its ID."`
	}
}

var errNoCategory = huma.Error404NotFound("There's no such category of notification.")

// notAddressOfYours is 422 naming email_id: an address that isn't one of the person's verified ones.
func notAddressOfYours() error {
	return invalid(&huma.ErrorDetail{Location: "body.email_id", Message: "isn't one of your verified addresses"})
}

func (s *Service) getNotificationSettings(ctx context.Context, _ *struct{}) (*notificationSettingsOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	return s.notificationSettings(ctx, user)
}

// notificationSettings is user's settings, as the API shows them.
func (s *Service) notificationSettings(ctx context.Context, user uuid.UUID) (*notificationSettingsOutput, error) {
	q := store.New(s.pool)
	def, err := q.NotificationDefault(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	routes, err := q.NotificationRoutes(ctx, user)
	if err != nil {
		return nil, err
	}
	prefs, err := q.NotificationPreferences(ctx, user)
	if err != nil {
		return nil, err
	}
	out := NotificationSettings{Email: def.Email, Workspaces: make([]NotificationRoute, 0, len(routes)),
		Categories: make([]NotificationCategory, 0, len(notificationCategories))}
	if def.Chosen {
		id := typeid.EmailID(def.ID)
		out.EmailID = &id
	}
	for _, r := range routes {
		out.Workspaces = append(out.Workspaces, NotificationRoute{WorkspaceID: typeid.WorkspaceID(r.WorkspaceID),
			EmailID: typeid.EmailID(r.EmailID), Email: r.Email})
	}
	for _, c := range notificationCategories {
		email := c.ByDefault
		for _, p := range prefs {
			if p.Category == c.ID && p.Channel == channelEmail {
				email = p.Enabled
			}
		}
		nc := NotificationCategory{ID: c.ID, Name: c.Name, Description: c.Description, Required: c.Required,
			Channels: NotificationChannels{Email: email || c.Required}}
		if c.Required {
			reason := c.RequiredReason
			nc.RequiredReason = &reason
		}
		out.Categories = append(out.Categories, nc)
	}
	return &notificationSettingsOutput{Body: out}, nil
}

func (s *Service) updateNotificationSettings(ctx context.Context, in *updateNotificationSettingsInput) (
	*notificationSettingsOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	if in.Body.EmailID.Sent {
		var email *uuid.UUID
		if in.Body.EmailID.Set() {
			id := in.Body.EmailID.Value.UUID()
			email = &id
		}
		err := store.New(s.pool).SetNotificationDefault(ctx, store.SetNotificationDefaultParams{UserID: user,
			EmailID: email})
		if isConstraint(err, "notification_settings_email_fkey") {
			return nil, notAddressOfYours()
		}
		if err != nil {
			return nil, err
		}
	}
	return s.notificationSettings(ctx, user)
}

func (s *Service) updateNotificationCategory(ctx context.Context, in *updateNotificationCategoryInput) (
	*notificationSettingsOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	c, ok := categoryByID(in.CategoryID)
	if !ok {
		return nil, errNoCategory
	}
	if in.Body.Email.Sent {
		if in.Body.Email.Null {
			return nil, invalid(&huma.ErrorDetail{Location: "body.email", Message: "is true or false"})
		}
		if c.Required && !in.Body.Email.Value {
			return nil, invalid(&huma.ErrorDetail{Location: "body.email", Message: c.RequiredReason})
		}
		if !c.Required {
			if err := store.New(s.pool).SetNotificationPreference(ctx, store.SetNotificationPreferenceParams{
				UserID: user, Category: c.ID, Channel: channelEmail, Enabled: in.Body.Email.Value}); err != nil {
				return nil, err
			}
		}
	}
	return s.notificationSettings(ctx, user)
}

func (s *Service) putNotificationRoute(ctx context.Context, in *putNotificationRouteInput) (
	*notificationSettingsOutput, error) {
	user, workspace, err := notifiedWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	email := in.Body.EmailID.UUID()
	err = store.New(s.pool).SetNotificationRoute(ctx, store.SetNotificationRouteParams{UserID: user,
		WorkspaceID: workspace, EmailID: email})
	if isConstraint(err, "notification_routes_email_fkey") {
		return nil, notAddressOfYours()
	}
	if err != nil {
		return nil, err
	}
	return s.notificationSettings(ctx, user)
}

func (s *Service) deleteNotificationRoute(ctx context.Context, _ *httpapi.InWorkspace) (*struct{}, error) {
	user, workspace, err := notifiedWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	return nil, store.New(s.pool).DeleteNotificationRoute(ctx, store.DeleteNotificationRouteParams{UserID: user,
		WorkspaceID: workspace})
}

// notifiedWorkspace is who's asking and the workspace they name: the edge has found their membership of it from the
// path's {workspaceId} (internal/server), so one they're not in never reaches here, answered 404 as one that
// doesn't exist.
func notifiedWorkspace(ctx context.Context) (user, workspace uuid.UUID, err error) {
	user, signedIn := auth.UserFrom(ctx)
	m, inWorkspace := auth.MembershipFrom(ctx)
	if !signedIn || !inWorkspace {
		return user, uuid.Nil(), errSignIn
	}
	return user, m.Workspace, nil
}

// isConstraint reports whether err is the database refusing a row by the named constraint.
func isConstraint(err error, name string) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.ConstraintName == name
}
