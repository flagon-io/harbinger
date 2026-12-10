package identity

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"

	"github.com/flagon-io/harbinger/internal/auth"
	"github.com/flagon-io/harbinger/internal/httpapi"
	"github.com/flagon-io/harbinger/internal/idempotency"
	"github.com/flagon-io/harbinger/internal/scope"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity/internal/store"
)

// The limits on avatars: how big a picture may be, how long its upload's URL works, and how many uploads a person may
// have waiting to be set at once.
const (
	AvatarMaxSize       = 1 << 20
	AvatarUploadTTL     = 10 * time.Minute
	AvatarUploadsAtOnce = 10
)

// avatarTypes are the pictures an avatar may be, by content type, with their files' extensions.
var avatarTypes = map[string]string{"image/webp": ".webp", "image/png": ".png", "image/jpeg": ".jpg"}

// errNoAvatars is every avatar operation's answer while no bucket is configured (storage.ErrNotConfigured).
var errNoAvatars = httpapi.Unavailable("Avatars aren't available yet.")

var errNoAvatar = huma.Error404NotFound("There's no such avatar of yours.")

func (s *Service) registerAvatars(api huma.API) {
	huma.Register(api, s.keys.Accept(api, huma.Operation{
		OperationID: "create-current-user-avatar", Security: auth.User(scope.UserWrite),
		Method: http.MethodPost, Path: "/users/me/avatars", Tags: []string{accountTag},
		Middlewares:   httpapi.NoStore(),
		DefaultStatus: http.StatusCreated,
		Summary:       "Upload an avatar",
		Description: "Starts uploading a picture: say its type (WebP, PNG or JPEG) and its size in bytes (at most " +
			"1 MiB), and get a URL to `PUT` the file to, straight from the browser, with `upload_headers` and " +
			"exactly that many bytes, within ten minutes (`upload_expires_at`). Once it's uploaded, set it as your " +
			"avatar with `PATCH /users/me` and `{\"avatar_id\": \"<id>\"}`, which checks the file is what was said. " +
			"At most 10 uploads may wait to be set at once (429 past that). While avatars aren't available, it's " +
			"503. Send an `Idempotency-Key` to retry safely: a retry gets the first answer again, without " +
			"`upload_url`, which is shown once.",
		Extensions: httpapi.NotTool("a person's own account settings, changed in Settings"),
	}, idempotency.WithoutField("upload_url")), s.createAvatar)
}

type createAvatarInput struct {
	Body struct {
		ContentType string `json:"content_type" enum:"image/webp,image/png,image/jpeg" doc:"The picture's type." example:"image/webp"`
		Size        int64  `json:"size" minimum:"1" maximum:"1048576" doc:"The picture's size, in bytes: at most 1 MiB." example:"48213"`
	}
}

type createdAvatarOutput struct {
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer carries a URL that uploads." example:"no-store"`
	Body         struct {
		ID              typeid.AvatarID   `json:"id" doc:"The avatar's ID, to set it with PATCH /users/me once it's uploaded."`
		UploadURL       string            `json:"upload_url,omitempty" required:"false" format:"uri" doc:"Where to PUT the file, shown once: it works for this one file until upload_expires_at. A replay (Idempotent-Replayed: true) leaves it out." example:"https://fly.storage.tigris.dev/harbinger-production-avatars/avatars/avatar_01kc54x3swfmn9p7jcbnq7z2mv.webp?X-Amz-Signature=madeUpForTheDocs"`
		UploadHeaders   map[string]string `json:"upload_headers" doc:"The headers to send with the PUT, as they are." example:"{\"Content-Type\":\"image/webp\"}"`
		UploadExpiresAt time.Time         `json:"upload_expires_at" doc:"When upload_url stops working, in UTC." example:"2026-12-08T09:40:00Z"`
	}
}

func (s *Service) createAvatar(ctx context.Context, in *createAvatarInput) (*createdAvatarOutput, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, errSignIn
	}
	if s.avatars == nil {
		return nil, errNoAvatars
	}
	id := uuid.NewV7()
	key := "avatars/" + typeid.AvatarID(id).String() + avatarTypes[in.Body.ContentType]
	var stale []string
	full := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := idempotency.Claim(ctx, tx); err != nil {
			return err
		}
		q := store.New(tx)
		var err error
		// Uploads whose URLs have long expired, never set: forgotten, their files deleted after.
		if stale, err = q.ClearStaleAvatarUploads(ctx, store.ClearStaleAvatarUploadsParams{UserID: user,
			Before: time.Now().Add(-time.Hour)}); err != nil {
			return err
		}
		n, err := q.PendingAvatarUploads(ctx, user)
		if err != nil {
			return err
		}
		if n >= AvatarUploadsAtOnce {
			full = true
			return errFull
		}
		_, err = q.CreateAvatar(ctx, store.CreateAvatarParams{ID: id, UserID: user, ObjectKey: key,
			ContentType: in.Body.ContentType, Size: int32(in.Body.Size)}) //nolint:gosec // at most AvatarMaxSize
		return err
	})
	if full {
		return nil, huma.ErrorWithHeaders(huma.Error429TooManyRequests("You have 10 avatar uploads waiting to be "+
			"set. Set one, or try again in an hour."), http.Header{"Retry-After": {"3600"}})
	}
	if err != nil {
		return nil, err
	}
	s.deleteFiles(ctx, stale...)
	up, err := s.avatars.PresignPut(ctx, key, in.Body.ContentType, in.Body.Size, AvatarUploadTTL)
	if err != nil {
		return nil, err
	}
	out := &createdAvatarOutput{CacheControl: "no-store"}
	out.Body.ID, out.Body.UploadURL, out.Body.UploadHeaders, out.Body.UploadExpiresAt =
		typeid.AvatarID(id), up.URL, up.Headers, up.ExpiresAt
	return out, nil
}

// uploadedAvatar is one of the person's uploads, by its ID (as PATCH /users/me's avatar_id gives it), checked against
// what's in the bucket: there, the size and type declared for it, and, by its first bytes, really that type. An
// upload that isn't is deleted, file and row, and a new one must be asked for.
func (s *Service) uploadedAvatar(ctx context.Context, user uuid.UUID, avatarID typeid.AvatarID) (store.IdentityAvatar,
	error) {
	q := store.New(s.pool)
	a, err := q.UserAvatar(ctx, store.UserAvatarParams{ID: avatarID.UUID(), UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.IdentityAvatar{}, errNoAvatar
	}
	if err != nil || a.SetAt != nil {
		return a, err // already their avatar: nothing to check
	}
	obj, err := s.avatars.Stat(ctx, a.ObjectKey)
	if errors.Is(err, storage.ErrNoObject) {
		return a, invalid(&huma.ErrorDetail{Location: "body.avatar_id", Message: "hasn't been uploaded yet"})
	}
	if err != nil {
		return a, err
	}
	var head []byte
	if obj.Size == int64(a.Size) && obj.ContentType == a.ContentType {
		if head, err = s.avatars.Head(ctx, a.ObjectKey, 12); err != nil {
			return a, err
		}
	}
	if !isImage(a.ContentType, head) {
		s.deleteFiles(ctx, a.ObjectKey)
		if err := q.DeleteAvatar(ctx, store.DeleteAvatarParams{ID: a.ID, UserID: user}); err != nil {
			return a, err
		}
		return a, invalid(&huma.ErrorDetail{Location: "body.avatar_id",
			Message: "isn't the picture its upload was asked for: upload it again"})
	}
	return a, nil
}

// isImage reports whether a file's first bytes are those of contentType's pictures.
func isImage(contentType string, head []byte) bool {
	switch contentType {
	case "image/png":
		return bytes.HasPrefix(head, []byte("\x89PNG\r\n\x1a\n"))
	case "image/jpeg":
		return bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF})
	case "image/webp":
		return len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WEBP"
	}
	return false
}

// deleteFiles deletes files from the bucket, best effort: what's left behind costs a little storage, never a
// request, so a failure is logged and the answer stands.
func (s *Service) deleteFiles(ctx context.Context, keys ...string) {
	for _, key := range keys {
		if err := s.avatars.Delete(ctx, key); err != nil {
			slog.WarnContext(ctx, "an avatar's file was left in the bucket", "error", err.Error())
		}
	}
}
