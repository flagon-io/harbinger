package identity_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/databasetest"
	"github.com/flagon-io/harbinger/internal/mail"
	"github.com/flagon-io/harbinger/internal/migrate"
	"github.com/flagon-io/harbinger/internal/server"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/storagetest"
	"github.com/flagon-io/harbinger/internal/typeid"
	"github.com/flagon-io/harbinger/services/identity"
)

// newAvatarAPI is newAPI keeping avatars in the test bucket (internal/storagetest), and the bucket.
func newAvatarAPI(t *testing.T) (*api, *storage.Bucket) {
	t.Helper()
	bucket := storagetest.Open(t)
	box := &inbox{}
	pool := databasetest.Open(t, migrate.Source{Schema: identity.Name,
		FS: identity.New(nil, nil, identity.PwnedPasswords{}).Migrations()})
	fake, pwnedPasswords := newPwned(t, breachedPassword)
	svc := identity.New(pool, box, pwnedPasswords).WithAvatars(bucket).WithLayout(mail.PreviewLayout)
	h := server.New(slog.New(slog.DiscardHandler), config.Config{Env: config.EnvTest},
		server.Edge{Credentials: svc}, svc)
	return &api{t: t, h: h, pool: pool, inbox: box, pwned: fake, client: newClient()}, bucket
}

type upload struct {
	ID              string            `json:"id"`
	UploadURL       string            `json:"upload_url"`
	UploadHeaders   map[string]string `json:"upload_headers"`
	UploadExpiresAt time.Time         `json:"upload_expires_at"`
}

// avatarKey is the key in the bucket that an avatar's URL ends with.
func avatarKey(t *testing.T, url string) string {
	t.Helper()
	i := strings.Index(url, "avatars/")
	if i < 0 {
		t.Fatalf("%s isn't an avatar's URL", url)
	}
	return url[i:]
}

// png is the start of a PNG file: what the API checks a picture by.
var png = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 56)...)

// startUpload asks to upload a PNG of size bytes.
func (a *api) startUpload(token string, size int) (int, upload, string) {
	a.t.Helper()
	rec := a.do(token, http.MethodPost, "/users/me/avatars", `{"content_type":"image/png","size":`+strconv.Itoa(size)+`}`)
	var up upload
	if rec.Code == http.StatusCreated {
		if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil {
			a.t.Fatal(err)
		}
	}
	return rec.Code, up, rec.Body.String()
}

// putFile uploads body to an upload's URL, as a browser would.
func putFile(t *testing.T, up upload, body []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, up.UploadURL, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range up.UploadHeaders {
		req.Header.Set(name, value)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("uploading: %d", res.StatusCode)
	}
}

// uploaded is a picture of the person's, uploaded and ready to set.
func (a *api) uploaded(token string, body []byte) upload {
	a.t.Helper()
	status, up, answer := a.startUpload(token, len(body))
	if status != http.StatusCreated {
		a.t.Fatalf("starting an upload: %d %s", status, answer)
	}
	putFile(a.t, up, body)
	return up
}

// A picture is uploaded straight to the bucket by the URL the API gives, then set as the person's avatar, which
// anyone can see at avatar_url; another replaces it, the one before deleted, and null removes it.
func TestSetYourAvatar(t *testing.T) {
	t.Parallel()
	a, bucket := newAvatarAPI(t)
	ada := a.person("ada")
	status, up, body := a.startUpload(ada.Token, len(png))
	if status != http.StatusCreated || !strings.HasPrefix(up.UploadURL, "http") ||
		up.UploadHeaders["Content-Type"] != "image/png" || time.Until(up.UploadExpiresAt) > identity.AvatarUploadTTL ||
		time.Until(up.UploadExpiresAt) < identity.AvatarUploadTTL-time.Minute {
		t.Fatalf("starting an upload: %d %s", status, body)
	}
	if _, err := typeid.Parse[typeid.AvatarID](up.ID); err != nil {
		t.Errorf("its ID: %q", up.ID)
	}
	if status, _, body := a.patchMe(ada.Token, `{"avatar_id":"`+up.ID+`"}`); status != http.StatusUnprocessableEntity ||
		!strings.Contains(body, "avatar_id") {
		t.Errorf("setting it before it's uploaded: %d %s, want 422", status, body)
	}
	putFile(t, up, png)
	status, u, body := a.patchMe(ada.Token, `{"avatar_id":"`+up.ID+`"}`)
	if status != http.StatusOK || u.AvatarURL == nil || !strings.Contains(*u.AvatarURL, up.ID) {
		t.Fatalf("setting it: %d %s", status, body)
	}
	first := *u.AvatarURL
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, first, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("seeing it, signed out: %v %v", res, err)
	}
	_ = res.Body.Close()
	if status, again, _ := a.patchMe(ada.Token, `{"avatar_id":"`+up.ID+`"}`); status != http.StatusOK ||
		again.AvatarURL == nil || *again.AvatarURL != first {
		t.Errorf("setting it again: %d", status)
	}

	next := a.uploaded(ada.Token, png)
	if status, u, body = a.patchMe(ada.Token, `{"avatar_id":"`+next.ID+`"}`); status != http.StatusOK ||
		u.AvatarURL == nil || *u.AvatarURL == first {
		t.Fatalf("replacing it: %d %s", status, body)
	}
	second := *u.AvatarURL
	nextKey, firstKey := avatarKey(t, second), avatarKey(t, first)
	if _, err := bucket.Stat(t.Context(), firstKey); !errors.Is(err, storage.ErrNoObject) {
		t.Errorf("the replaced picture's file: %v, want it deleted", err)
	}
	if me := a.do(ada.Token, http.MethodGet, "/users/me", ""); !strings.Contains(me.Body.String(), next.ID) {
		t.Errorf("/users/me: %s", me.Body)
	}
	if status, u, body = a.patchMe(ada.Token, `{"avatar_id":null}`); status != http.StatusOK || u.AvatarURL != nil {
		t.Fatalf("removing it: %d %s", status, body)
	}
	if _, err := bucket.Stat(t.Context(), nextKey); !errors.Is(err, storage.ErrNoObject) {
		t.Errorf("the removed picture's file: %v, want it deleted", err)
	}
	if status, _, body := a.patchMe(ada.Token, `{"avatar_id":"`+next.ID+`"}`); status != http.StatusNotFound {
		t.Errorf("setting a removed avatar again: %d %s, want 404", status, body)
	}
}

// Only a picture's own person can set it; an upload of another type, size or content than it said is refused; and
// what an upload says is checked when it's asked for.
func TestAvatarsAreChecked(t *testing.T) {
	t.Parallel()
	a, _ := newAvatarAPI(t)
	ada, bob := a.person("ada"), a.person("bob")
	up := a.uploaded(ada.Token, png)
	for _, id := range []string{up.ID, typeid.AvatarID(uuid.NewV7()).String()} {
		if status, _, body := a.patchMe(bob.Token, `{"avatar_id":"`+id+`"}`); status != http.StatusNotFound {
			t.Errorf("bob setting %s: %d %s, want 404", id, status, body)
		}
	}
	if status, _, _ := a.patchMe(bob.Token, `{"avatar_id":"not-an-id"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("an avatar_id that isn't one: %d, want 422", status)
	}

	for _, body := range []string{`{"content_type":"image/gif","size":10}`, `{"content_type":"image/png","size":0}`,
		`{"content_type":"image/png","size":1048577}`, `{"content_type":"image/png"}`} {
		if rec := a.do(ada.Token, http.MethodPost, "/users/me/avatars", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", body, rec.Code, rec.Body)
		}
	}

	html := []byte("<html><script>alert(1)</script></html>")
	fake := a.uploaded(ada.Token, html) // said to be a PNG of its length
	if status, _, body := a.patchMe(ada.Token, `{"avatar_id":"`+fake.ID+`"}`); status != http.StatusUnprocessableEntity {
		t.Errorf("a file that isn't a PNG: %d %s, want 422", status, body)
	}
	if status, _, _ := a.patchMe(ada.Token, `{"avatar_id":"`+fake.ID+`"}`); status != http.StatusNotFound {
		t.Errorf("the refused upload, again: %d, want 404: it's gone", status)
	}
	if status, u, body := a.patchMe(ada.Token, `{"avatar_id":"`+up.ID+`","name":"Ada"}`); status != http.StatusOK ||
		u.AvatarURL == nil || u.Name == nil {
		t.Errorf("her own picture, with her name: %d %s", status, body)
	}
}

// A token holding user:write may upload and set an avatar; one without it may not.
func TestAvatarsByToken(t *testing.T) {
	t.Parallel()
	a, _ := newAvatarAPI(t)
	ada := a.person("ada")
	reader, _ := a.plantToken(ada.User.ID.String(), []string{"user:read"}, nil)
	writer, _ := a.plantToken(ada.User.ID.String(), []string{"user:write"}, nil)
	if status, _, _ := a.startUpload(reader, 64); status != http.StatusForbidden {
		t.Errorf("by a token without user:write: %d, want 403", status)
	}
	up := a.uploaded(writer, png)
	if status, u, body := a.patchMe(writer, `{"avatar_id":"`+up.ID+`"}`); status != http.StatusOK || u.AvatarURL == nil {
		t.Errorf("setting it by a token with user:write: %d %s", status, body)
	}
}

// Without a bucket, avatars are off: asking to upload, or setting one, is 503, saying so, and the rest of a profile
// still changes.
func TestAvatarsWithoutStorage(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	ada := a.person("ada")
	status, _, body := a.startUpload(ada.Token, 64)
	if status != http.StatusServiceUnavailable || !strings.Contains(body, "Avatars aren't available yet.") {
		t.Errorf("starting an upload: %d %s, want 503 saying why", status, body)
	}
	for _, patch := range []string{`{"avatar_id":"` + typeid.AvatarID(uuid.NewV7()).String() + `"}`, `{"avatar_id":null}`} {
		if status, _, body := a.patchMe(ada.Token, patch); status != http.StatusServiceUnavailable {
			t.Errorf("%s: %d %s, want 503", patch, status, body)
		}
	}
	if status, u, _ := a.patchMe(ada.Token, `{"name":"Ada"}`); status != http.StatusOK || u.AvatarURL != nil {
		t.Errorf("changing her name: %d", status)
	}
}
