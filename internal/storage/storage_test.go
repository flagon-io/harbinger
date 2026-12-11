package storage_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/flagon-io/harbinger/internal/config"
	"github.com/flagon-io/harbinger/internal/storage"
	"github.com/flagon-io/harbinger/internal/storagetest"
)

// get reads url as anyone could, signed out.
func get(t *testing.T, url string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}
	return http.DefaultClient.Do(req)
}

// put makes the presigned request as a browser would: the headers it was given, and the body.
func put(t *testing.T, up storage.Upload, body []byte, contentType string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, up.URL, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range up.Headers {
		req.Header.Set(name, value)
	}
	req.Header.Set("Content-Type", contentType)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode
}

// A presigned PUT puts exactly the object it was signed for: its size and type, at its key. What's put is read back,
// in part, and anyone reads it at its public URL under avatars/, and nowhere else.
func TestPresignedPut(t *testing.T) {
	t.Parallel()
	b := storagetest.Open(t)
	key := "avatars/" + uuid.NewV7().String() + ".png"
	body := []byte("\x89PNG\r\n\x1a\nnot really the rest of one")
	up, err := b.PresignPut(t.Context(), key, "image/png", int64(len(body)), 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if up.Headers["Content-Type"] != "image/png" || up.Headers["Host"] != "" ||
		time.Until(up.ExpiresAt) > 10*time.Minute || time.Until(up.ExpiresAt) < 9*time.Minute {
		t.Errorf("the upload: %+v", up)
	}
	if _, err := b.Stat(t.Context(), key); !errors.Is(err, storage.ErrNoObject) {
		t.Errorf("before it's put: %v, want ErrNoObject", err)
	}
	if status := put(t, up, append(body, 'x'), "image/png"); status < 300 {
		t.Errorf("a longer body: %d, want it refused", status)
	}
	if status := put(t, up, body, "text/html"); status < 300 {
		t.Errorf("another type: %d, want it refused", status)
	}
	if status := put(t, up, body, "image/png"); status != http.StatusOK {
		t.Fatalf("the body it was signed for: %d", status)
	}
	obj, err := b.Stat(t.Context(), key)
	if err != nil || obj.Size != int64(len(body)) || obj.ContentType != "image/png" {
		t.Errorf("what was put: %+v %v", obj, err)
	}
	if head, err := b.Head(t.Context(), key, 8); err != nil || string(head) != "\x89PNG\r\n\x1a\n" {
		t.Errorf("its first bytes: %q %v", head, err)
	}
	// RustFS takes the ACL and ignores it (the test bucket's policy lets anyone read avatars/): this checks the call
	// is one an S3-compatible bucket takes. That it makes the object public is Tigris's to keep.
	if err := b.Publish(t.Context(), key); err != nil {
		t.Errorf("publishing it: %v", err)
	}
	res, err := get(t, b.URL(key))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(got, body) {
		t.Errorf("reading it at its public URL: %d", res.StatusCode)
	}
	if res, err := get(t, strings.Replace(b.URL(key), "/avatars/", "/private/", 1)); err != nil {
		t.Errorf("reading outside avatars/: %v, want 403", err)
	} else {
		_ = res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("reading outside avatars/: %d, want 403", res.StatusCode)
		}
	}

	for range 2 {
		if err := b.Delete(t.Context(), key); err != nil {
			t.Errorf("deleting it: %v", err)
		}
	}
	if _, err := b.Stat(t.Context(), key); !errors.Is(err, storage.ErrNoObject) {
		t.Errorf("once deleted: %v, want ErrNoObject", err)
	}
	if _, err := b.Head(t.Context(), key, 8); !errors.Is(err, storage.ErrNoObject) {
		t.Errorf("reading it once deleted: %v, want ErrNoObject", err)
	}
}

// What the API puts itself stays private: nobody reads it at its URL, and a presigned GET reads it, saved under the
// name it was signed with, until it's deleted.
func TestPutAndPresignedGet(t *testing.T) {
	t.Parallel()
	b := storagetest.Open(t)
	key := "exports/" + uuid.NewV7().String() + ".zip"
	body := []byte("PK\x03\x04 not really the rest of one")
	if err := b.Put(t.Context(), key, "application/zip", bytes.NewReader(body), int64(len(body))); err != nil {
		t.Fatal(err)
	}
	if obj, err := b.Stat(t.Context(), key); err != nil || obj.Size != int64(len(body)) ||
		obj.ContentType != "application/zip" {
		t.Errorf("what was put: %+v %v", obj, err)
	}
	if res, err := get(t, b.URL(key)); err != nil {
		t.Errorf("reading it unsigned: %v, want 403", err)
	} else {
		_ = res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("reading it unsigned: %d, want 403", res.StatusCode)
		}
	}
	down, err := b.PresignGet(t.Context(), key, "acme-export.zip", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if time.Until(down.ExpiresAt) > 5*time.Minute || time.Until(down.ExpiresAt) < 4*time.Minute {
		t.Errorf("the download expires at %s", down.ExpiresAt)
	}
	res, err := get(t, down.URL)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || !bytes.Equal(got, body) ||
		res.Header.Get("Content-Disposition") != `attachment; filename="acme-export.zip"` {
		t.Errorf("reading it signed: %d %q %q", res.StatusCode, got, res.Header.Get("Content-Disposition"))
	}
	if err := b.Delete(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	if res, err := get(t, down.URL); err == nil {
		_ = res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("reading it signed once deleted: %d, want 404", res.StatusCode)
		}
	}
}

// Locally every setting has compose.yml's value. Anywhere else, with neither credential set, storage isn't
// configured; with one, every setting is required, and none's value is ever quoted.
func TestFromEnv(t *testing.T) {
	t.Parallel()
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	if b, err := storage.FromEnv(env(nil), config.EnvLocal); err != nil || b.URL("avatars/a.png") !=
		"http://127.0.0.1:9000/harbinger-avatars/avatars/a.png" {
		t.Errorf("locally: %v", err)
	}
	for _, e := range []config.Env{config.EnvTest, config.EnvStaging, config.EnvProduction} {
		if _, err := storage.FromEnv(env(nil), e); !errors.Is(err, storage.ErrNotConfigured) {
			t.Errorf("%s with nothing set: %v, want ErrNotConfigured", e, err)
		}
		if _, err := storage.FromEnv(env(map[string]string{"BUCKET_NAME": "b"}), e); !errors.Is(err,
			storage.ErrNotConfigured) {
			t.Errorf("%s without credentials: %v, want ErrNotConfigured", e, err)
		}
		partial := map[string]string{"AWS_ACCESS_KEY_ID": "an-id", "AWS_SECRET_ACCESS_KEY": "a-secret-value",
			"AWS_ENDPOINT_URL_S3": "https://fly.storage.tigris.dev", "AWS_REGION": "auto"}
		_, err := storage.FromEnv(env(partial), e)
		if err == nil || errors.Is(err, storage.ErrNotConfigured) || !strings.Contains(err.Error(), "BUCKET_NAME") ||
			strings.Contains(err.Error(), "a-secret-value") {
			t.Errorf("%s with a credential and no bucket: %v, want an error naming BUCKET_NAME", e, err)
		}
		partial["BUCKET_NAME"], partial["STORAGE_PUBLIC_URL"] = "b", "not a url"
		if _, err := storage.FromEnv(env(partial), e); err == nil || !strings.Contains(err.Error(), "STORAGE_PUBLIC_URL") {
			t.Errorf("%s with a public URL that isn't one: %v", e, err)
		}
		partial["STORAGE_PUBLIC_URL"] = "https://b.fly.storage.tigris.dev"
		if _, err := storage.FromEnv(env(partial), e); err != nil {
			t.Errorf("%s with everything: %v", e, err)
		}
	}
}

// A link signed with PresignGetAs answers as it says (a picture inline, as its type, never cached), and stops working
// once it expires.
func TestPresignGetAsExpires(t *testing.T) {
	t.Parallel()
	b := storagetest.Open(t)
	key := "files/" + uuid.NewV7().String()
	body := []byte("\x89PNG\r\n\x1a\n and the rest")
	if err := b.Put(t.Context(), key, "application/octet-stream", bytes.NewReader(body), int64(len(body))); err != nil {
		t.Fatal(err)
	}
	down, err := b.PresignGetAs(t.Context(), key, storage.Response{ContentType: "image/png", Inline: true,
		Filename: "Filter, before.png"}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	res, err := get(t, down.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" ||
		!strings.HasPrefix(res.Header.Get("Content-Disposition"), `inline; filename="Filter, before.png"`) ||
		res.Header.Get("Cache-Control") != "private, no-store" {
		t.Errorf("reading it: %d %v", res.StatusCode, res.Header)
	}
	time.Sleep(2 * time.Second)
	res, err = get(t, down.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("reading it once it expired: %d, want 403", res.StatusCode)
	}
}

// The private bucket's settings are FromEnv's under FILES_, without a public URL: locally compose.yml's second
// bucket; anywhere else, not configured without its own credentials, and every setting required with one.
func TestFilesFromEnv(t *testing.T) {
	t.Parallel()
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	if _, err := storage.FilesFromEnv(env(nil), config.EnvLocal); err != nil {
		t.Errorf("locally: %v", err)
	}
	for _, e := range []config.Env{config.EnvTest, config.EnvStaging, config.EnvProduction} {
		public := map[string]string{"AWS_ACCESS_KEY_ID": "an-id", "AWS_SECRET_ACCESS_KEY": "a-secret-value"}
		if _, err := storage.FilesFromEnv(env(public), e); !errors.Is(err, storage.ErrFilesNotConfigured) {
			t.Errorf("%s with only the public bucket's credentials: %v, want ErrFilesNotConfigured", e, err)
		}
		partial := map[string]string{"FILES_AWS_ACCESS_KEY_ID": "an-id",
			"FILES_AWS_SECRET_ACCESS_KEY": "a-secret-value", "FILES_AWS_REGION": "auto",
			"FILES_AWS_ENDPOINT_URL_S3": "https://fly.storage.tigris.dev"}
		_, err := storage.FilesFromEnv(env(partial), e)
		if err == nil || !strings.Contains(err.Error(), "FILES_BUCKET_NAME") ||
			strings.Contains(err.Error(), "a-secret-value") {
			t.Errorf("%s without a bucket: %v, want an error naming FILES_BUCKET_NAME", e, err)
		}
		partial["FILES_BUCKET_NAME"], partial["FILES_AWS_ENDPOINT_URL_S3"] = "b", "not a url"
		if _, err := storage.FilesFromEnv(env(partial), e); err == nil ||
			!strings.Contains(err.Error(), "FILES_AWS_ENDPOINT_URL_S3") {
			t.Errorf("%s with an endpoint that isn't one: %v", e, err)
		}
		partial["FILES_AWS_ENDPOINT_URL_S3"] = "https://fly.storage.tigris.dev"
		if _, err := storage.FilesFromEnv(env(partial), e); err != nil {
			t.Errorf("%s with everything: %v", e, err)
		}
	}
}
