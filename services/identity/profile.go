package identity

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// accountTag is the tag of the operations on a person's own account: who they are, and changing it.
const accountTag = "Your account"

func (s *Service) registerProfile(api huma.API) {
	api.OpenAPI().Tags = append(api.OpenAPI().Tags, &huma.Tag{Name: accountTag,
		Description: "Your own account: your profile, your password and your addresses. Nobody else's is ever " +
			"reachable here."})
	tags := []string{accountTag}
	noStore := httpapi.NoStore()
	huma.Register(api, huma.Operation{
		OperationID: "get-current-user", Security: auth.User(scope.UserRead), Extensions: httpapi.Tool(),
		Method: http.MethodGet, Path: "/users/me", Tags: tags,
		Middlewares: noStore,
		Summary:     "Get yourself",
		Description: "The signed-in user and every address of theirs. Their workspaces are at /workspaces.",
	}, s.getCurrentUser)
	huma.Register(api, huma.Operation{
		OperationID: "update-current-user", Security: auth.User(scope.UserWrite),
		Method: http.MethodPatch, Path: "/users/me", Tags: tags,
		Middlewares: noStore,
		Summary:     "Update your profile",
		Description: "Changes what's sent, as a JSON merge patch (RFC 7396, `application/merge-patch+json`; " +
			"`application/json` is read the same way): a field left out stays as it is, and one sent as null is " +
			"removed. `name` is 1 to 100 characters, trimmed, or null for none. `avatar_id` sets your avatar to " +
			"a picture uploaded by `POST /users/me/avatars`, once the file is in place and is what its upload said " +
			"(422 if not, 404 for one that isn't yours), or null removes it; the picture before is deleted. While " +
			"avatars aren't available, sending `avatar_id` is 503. Answers with you, as `GET /users/me` does: " +
			"`avatar_url` is where anyone can see the picture.",
		Extensions: httpapi.NotTool("a person's own account settings, changed in Settings"),
	}, s.updateCurrentUser)
	s.registerPassword(api)
	s.registerAvatars(api)
	s.registerEmails(api)
	s.registerEmailVerification(api)
}

type updateUserInput struct {
	Body struct {
		Name     httpapi.Patch[string]          `json:"name" required:"false" maxLength:"100" doc:"Your name, as people in your workspaces see it: 1 to 100 characters, trimmed. Null removes it." example:"Ada Lovelace"`
		AvatarID httpapi.Patch[typeid.AvatarID] `json:"avatar_id" required:"false" doc:"An uploaded picture's ID (POST /users/me/avatars), to make it your avatar. Null removes your avatar."`
	} `contentType:"application/merge-patch+json"`
}

func (s *Service) getCurrentUser(ctx context.Context, _ *struct{}) (*userOutput, error) {
	id, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	u, err := s.user(ctx, store.New(s.pool), id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	return &userOutput{Body: u}, nil
}

func (s *Service) updateCurrentUser(ctx context.Context, in *updateUserInput) (*userOutput, error) {
	id, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	var name *string
	if in.Body.Name.Set() {
		trimmed := strings.TrimSpace(in.Body.Name.Value)
		if n := utf8.RuneCountInString(trimmed); n < 1 || n > 100 {
			return nil, invalid(&huma.ErrorDetail{Location: "body.name",
				Message: "must be 1 to 100 characters, not counting spaces at either end"})
		}
		name = &trimmed
	}
	avatar := in.Body.AvatarID
	var picture store.IdentityAvatar
	if avatar.Sent && s.avatars == nil {
		return nil, errNoAvatars
	}
	if avatar.Set() {
		var err error
		if picture, err = s.uploadedAvatar(ctx, id, avatar.Value); err != nil {
			return nil, err
		}
		// Readable by anyone from now on, the file alone: checked, it's fit to be seen. Before it's set, it isn't.
		if picture.SetAt == nil {
			if err := s.avatars.Publish(ctx, picture.ObjectKey); err != nil {
				return nil, err
			}
		}
	}
	var u User
	var replaced []string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if in.Body.Name.Sent {
			if err := q.SetUserName(ctx, store.SetUserNameParams{ID: id, Name: name}); err != nil {
				return err
			}
		}
		if avatar.Sent && picture.SetAt == nil { // null, or a picture that isn't their avatar yet
			var err error
			if replaced, err = q.ClearCurrentAvatar(ctx, id); err != nil {
				return err
			}
			if avatar.Set() {
				if err := q.SetCurrentAvatar(ctx, store.SetCurrentAvatarParams{ID: picture.ID, UserID: id}); err != nil {
					return err
				}
			}
		}
		var err error
		u, err = s.user(ctx, q, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errSignIn
	}
	if err != nil {
		return nil, err
	}
	s.deleteFiles(ctx, replaced...) // once the change is kept: the picture before is no one's
	return &userOutput{Body: u}, nil
}
