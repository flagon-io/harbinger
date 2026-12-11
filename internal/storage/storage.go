// Package storage keeps the platform's files in an S3-compatible bucket: RustFS locally (compose.yml), Tigris where
// it's deployed. Files never pass through the API: a client uploads straight to the bucket by a presigned URL, which
// says exactly what may be put where, and until when; the API then checks what arrived. What's meant to be seen by
// anyone (an avatar) is published, once checked: that object alone is readable by anyone, at its public URL, and the
// bucket stays private. (Locally, RustFS takes the object's ACL and ignores it: compose.yml's bucket lets anyone read
// what's under avatars/ instead.)
//
// The access key's secret is never logged, and an error never quotes a presigned URL, which carries a signature.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"

	"github.com/flagon-io/harbinger/internal/config"
)

// Config is how to reach a bucket.
type Config struct {
	// Endpoint is the S3 API's origin: http://127.0.0.1:9000 locally, https://fly.storage.tigris.dev deployed.
	Endpoint string
	// Bucket is the bucket's name.
	Bucket string
	// Region is the region requests are signed for: Tigris takes "auto".
	Region string
	// AccessKeyID and SecretAccessKey are the credentials. The secret is never logged.
	AccessKeyID     string
	SecretAccessKey string
	// PublicURL is where the bucket's public objects are read, a key appended to it: the bucket's own address, or a
	// domain in front of it. Empty for a private bucket, which publishes nothing.
	PublicURL string
}

// The local bucket: compose.yml's RustFS, with the bucket its bootstrap makes.
var local = Config{
	Endpoint:        "http://127.0.0.1:9000",
	Bucket:          "harbinger-avatars",
	Region:          "us-east-1",
	AccessKeyID:     "harbinger",
	SecretAccessKey: "harbinger-local-secret",
	PublicURL:       "http://127.0.0.1:9000/harbinger-avatars",
}

// ErrNotConfigured is FromEnv's answer where no bucket's credentials are set: the API runs without storage, and what
// needs it says it's unavailable.
var ErrNotConfigured = errors.New("storage is not configured: AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are not set")

// ErrFilesNotConfigured is FilesFromEnv's answer where the private bucket's credentials aren't set: files are off,
// and their operations say they're unavailable. Never the public bucket in its place.
var ErrFilesNotConfigured = errors.New("the files bucket is not configured: FILES_AWS_ACCESS_KEY_ID and " +
	"FILES_AWS_SECRET_ACCESS_KEY are not set")

// The local private bucket: compose.yml's RustFS, with the second bucket its bootstrap makes.
var localFiles = Config{
	Endpoint:        local.Endpoint,
	Bucket:          "harbinger-files",
	Region:          local.Region,
	AccessKeyID:     local.AccessKeyID,
	SecretAccessKey: local.SecretAccessKey,
}

// FilesFromEnv reads the private bucket workspaces' files are kept in (services/files): the same settings as
// FromEnv's under a FILES_ prefix (FILES_AWS_ENDPOINT_URL_S3, FILES_BUCKET_NAME, FILES_AWS_REGION,
// FILES_AWS_ACCESS_KEY_ID and FILES_AWS_SECRET_ACCESS_KEY), without a public URL: nothing in it is ever published.
// Locally each defaults to compose.yml's RustFS. Anywhere else it fails closed as FromEnv does: with neither
// credential it's ErrFilesNotConfigured, and with either, every setting is required.
func FilesFromEnv(getenv func(string) string, env config.Env) (*Bucket, error) {
	if env != config.EnvLocal && getenv("FILES_AWS_ACCESS_KEY_ID") == "" &&
		getenv("FILES_AWS_SECRET_ACCESS_KEY") == "" {
		return nil, ErrFilesNotConfigured
	}
	var c Config
	for _, s := range []struct {
		name  string
		value *string
		local string
	}{
		{"FILES_AWS_ENDPOINT_URL_S3", &c.Endpoint, localFiles.Endpoint},
		{"FILES_BUCKET_NAME", &c.Bucket, localFiles.Bucket},
		{"FILES_AWS_REGION", &c.Region, localFiles.Region},
		{"FILES_AWS_ACCESS_KEY_ID", &c.AccessKeyID, localFiles.AccessKeyID},
		{"FILES_AWS_SECRET_ACCESS_KEY", &c.SecretAccessKey, localFiles.SecretAccessKey},
	} {
		v, err := config.LocalDefault(getenv, env, s.name, s.local)
		if err != nil {
			return nil, err
		}
		*s.value = v
	}
	if u, err := url.Parse(c.Endpoint); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
		u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("FILES_AWS_ENDPOINT_URL_S3 is not an http(s) URL: it takes %s",
			config.Takes("FILES_AWS_ENDPOINT_URL_S3"))
	}
	return New(c)
}

// FromEnv reads the bucket from AWS_ENDPOINT_URL_S3, BUCKET_NAME, AWS_REGION, AWS_ACCESS_KEY_ID and
// AWS_SECRET_ACCESS_KEY, the secrets `fly storage create` sets on the app it's given, and STORAGE_PUBLIC_URL, where
// published objects are read. Locally each defaults to compose.yml's RustFS. Anywhere else it fails closed for what's configured: with neither credential set
// it's ErrNotConfigured, the bucket not provisioned yet, and with either set, every setting is required.
func FromEnv(getenv func(string) string, env config.Env) (*Bucket, error) {
	if env != config.EnvLocal && getenv("AWS_ACCESS_KEY_ID") == "" && getenv("AWS_SECRET_ACCESS_KEY") == "" {
		return nil, ErrNotConfigured
	}
	var c Config
	for _, s := range []struct {
		name  string
		value *string
		local string
	}{
		{"AWS_ENDPOINT_URL_S3", &c.Endpoint, local.Endpoint},
		{"BUCKET_NAME", &c.Bucket, local.Bucket},
		{"AWS_REGION", &c.Region, local.Region},
		{"STORAGE_PUBLIC_URL", &c.PublicURL, local.PublicURL},
		{"AWS_ACCESS_KEY_ID", &c.AccessKeyID, local.AccessKeyID},
		{"AWS_SECRET_ACCESS_KEY", &c.SecretAccessKey, local.SecretAccessKey},
	} {
		v, err := config.LocalDefault(getenv, env, s.name, s.local)
		if err != nil {
			return nil, err
		}
		*s.value = v
	}
	return New(c)
}

// Bucket is one bucket, by its Config.
type Bucket struct {
	client    *s3.Client
	presign   *s3.PresignClient
	name      string
	publicURL string
}

// New returns the bucket c names. It checks the settings' shapes, not that the bucket answers.
func New(c Config) (*Bucket, error) {
	for name, origin := range map[string]string{"AWS_ENDPOINT_URL_S3": c.Endpoint, "STORAGE_PUBLIC_URL": c.PublicURL} {
		if name == "STORAGE_PUBLIC_URL" && origin == "" {
			continue // a private bucket: nothing in it is published
		}
		if u, err := url.Parse(origin); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
			u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("%s is not an http(s) URL: it takes %s", name, config.Takes(name))
		}
	}
	if c.Bucket == "" || c.Region == "" || c.AccessKeyID == "" || c.SecretAccessKey == "" {
		return nil, errors.New("storage needs a bucket, a region and both credentials")
	}
	client := s3.New(s3.Options{
		BaseEndpoint: aws.String(strings.TrimSuffix(c.Endpoint, "/")),
		Region:       c.Region,
		Credentials:  credentials.NewStaticCredentialsProvider(c.AccessKeyID, c.SecretAccessKey, ""),
		// Path-style (endpoint/bucket/key): RustFS takes it, as Tigris does, and it needs no DNS per bucket.
		UsePathStyle: true,
		// Checksums only where S3 requires one: a presigned PUT carrying one the browser can't compute would fail.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
		HTTPClient:                 &http.Client{Timeout: 10 * time.Second},
	})
	return &Bucket{client: client, presign: s3.NewPresignClient(client), name: c.Bucket,
		publicURL: strings.TrimSuffix(c.PublicURL, "/")}, nil
}

// WithTimeout is the same bucket, its requests each given d instead of 10 seconds: for a command putting a file of
// tens of megabytes (`harbinger map-tiles upload`), never for a request a person waits on.
func (b *Bucket) WithTimeout(d time.Duration) *Bucket {
	client := s3.New(b.client.Options(), func(o *s3.Options) { o.HTTPClient = &http.Client{Timeout: d} })
	return &Bucket{client: client, presign: s3.NewPresignClient(client), name: b.name, publicURL: b.publicURL}
}

// Upload is a presigned PUT: the request a client makes to put one object, and nothing else, until it expires.
type Upload struct {
	URL       string
	Headers   map[string]string
	ExpiresAt time.Time
}

// PresignPut presigns putting the object at key: exactly size bytes of contentType, within ttl. The signature covers
// both, so the bucket refuses a body of another length or type. Headers are those the client must send, besides
// Content-Length, which it sends anyway.
func (b *Bucket) PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (Upload, error) {
	req, err := b.presign.PresignPutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(b.name), Key: aws.String(key),
		ContentType: aws.String(contentType), ContentLength: aws.Int64(size)}, s3.WithPresignExpires(ttl))
	if err != nil {
		return Upload{}, fmt.Errorf("presigning a put: %w", err)
	}
	headers := map[string]string{}
	for name, values := range req.SignedHeader {
		switch http.CanonicalHeaderKey(name) {
		case "Host", "Content-Length":
			continue // the client sets both itself, and a browser may not set either
		}
		headers[http.CanonicalHeaderKey(name)] = strings.Join(values, ",")
	}
	return Upload{URL: req.URL, Headers: headers, ExpiresAt: time.Now().Add(ttl).UTC().Truncate(time.Second)}, nil
}

// Put stores size bytes read from body at key, as contentType, the bucket staying private: what the API builds itself
// (a workspace's export), never what a client sends, which goes straight to the bucket by PresignPut. body seeks, so
// a retried request reads it again from its start.
func (b *Bucket) Put(ctx context.Context, key, contentType string, body io.ReadSeeker, size int64) error {
	if _, err := b.client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(b.name), Key: aws.String(key),
		ContentType: aws.String(contentType), ContentLength: aws.Int64(size), Body: body}); err != nil {
		return fmt.Errorf("putting an object: %w", err)
	}
	return nil
}

// Download is a presigned GET: a link that reads one object, and nothing else, until it expires.
type Download struct {
	URL       string
	ExpiresAt time.Time
}

// PresignGet presigns reading the object at key, private as it stays, within ttl: a link for one person to download
// it straight from the bucket, saved as filename. The signature covers the name, so the link can't be bent into
// serving the object as anything else.
func (b *Bucket) PresignGet(ctx context.Context, key, filename string, ttl time.Duration) (Download, error) {
	req, err := b.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(b.name), Key: aws.String(key),
		ResponseContentDisposition: aws.String(`attachment; filename="` + filename + `"`)},
		s3.WithPresignExpires(ttl))
	if err != nil {
		return Download{}, fmt.Errorf("presigning a get: %w", err)
	}
	return Download{URL: req.URL, ExpiresAt: time.Now().Add(ttl).UTC().Truncate(time.Second)}, nil
}

// Response is how a presigned GET answers: the content type to serve the object as, and whether a browser shows it
// (inline) or saves it (an attachment), under Filename.
type Response struct {
	ContentType string
	Inline      bool
	Filename    string
}

// PresignGetAs presigns reading the object at key within ttl, answered as r says, never cached. The signature covers
// the answer's headers, so the link can't be bent into serving the object as anything else.
func (b *Bucket) PresignGetAs(ctx context.Context, key string, r Response, ttl time.Duration) (Download, error) {
	disposition := "attachment"
	if r.Inline {
		disposition = "inline"
	}
	if r.Filename != "" {
		disposition += `; filename="` + asciiName(r.Filename) + `"; filename*=UTF-8''` + url.PathEscape(r.Filename)
	}
	req, err := b.presign.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(b.name), Key: aws.String(key),
		ResponseContentType: aws.String(r.ContentType), ResponseContentDisposition: aws.String(disposition),
		ResponseCacheControl: aws.String("private, no-store")}, s3.WithPresignExpires(ttl))
	if err != nil {
		return Download{}, fmt.Errorf("presigning a get: %w", err)
	}
	return Download{URL: req.URL, ExpiresAt: time.Now().Add(ttl).UTC().Truncate(time.Second)}, nil
}

// asciiName is a filename as a quoted string carries it: printable ASCII, without quotes or backslashes.
func asciiName(name string) string {
	out := []byte(name)
	for i, c := range out {
		if c < 0x20 || c > 0x7e || c == '"' || c == '\\' {
			out[i] = '_'
		}
	}
	return string(out)
}

// Object is what the bucket holds at a key.
type Object struct {
	Size        int64
	ContentType string
}

// ErrNoObject is a key the bucket holds nothing at.
var ErrNoObject = errors.New("no such object")

// Stat is what the bucket holds at key, or ErrNoObject.
func (b *Bucket) Stat(ctx context.Context, key string) (Object, error) {
	out, err := b.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(b.name), Key: aws.String(key)})
	if err != nil {
		return Object{}, notFound(err, "reading an object's size")
	}
	return Object{Size: aws.ToInt64(out.ContentLength), ContentType: aws.ToString(out.ContentType)}, nil
}

// Head is the first n bytes of the object at key (fewer if it's shorter), or ErrNoObject: enough to tell what kind
// of file it really is.
func (b *Bucket) Head(ctx context.Context, key string, n int) ([]byte, error) {
	out, err := b.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(b.name), Key: aws.String(key),
		Range: aws.String("bytes=0-" + strconv.Itoa(n-1))})
	if err != nil {
		return nil, notFound(err, "reading an object")
	}
	defer func() { _ = out.Body.Close() }()
	return io.ReadAll(io.LimitReader(out.Body, int64(n)))
}

// Get copies the object at key into w, or answers ErrNoObject, and says how many bytes it copied: an object a client
// uploaded (a workspace's import), read where the API works on it.
func (b *Bucket) Get(ctx context.Context, key string, w io.Writer) (int64, error) {
	out, err := b.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(b.name), Key: aws.String(key)})
	if err != nil {
		return 0, notFound(err, "reading an object")
	}
	defer func() { _ = out.Body.Close() }()
	n, err := io.Copy(w, out.Body)
	if err != nil {
		return n, fmt.Errorf("reading an object: %w", err)
	}
	return n, nil
}

// Delete removes the object at key; none there is no error.
func (b *Bucket) Delete(ctx context.Context, key string) error {
	if _, err := b.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(b.name),
		Key: aws.String(key)}); err != nil {
		return fmt.Errorf("deleting an object: %w", err)
	}
	return nil
}

// Publish lets anyone read the object at key, at its URL, and no other: a canned public-read ACL on it alone. The
// bucket stays private, so an upload is never public before the API has checked it and published it.
func (b *Bucket) Publish(ctx context.Context, key string) error {
	if _, err := b.client.PutObjectAcl(ctx, &s3.PutObjectAclInput{Bucket: aws.String(b.name), Key: aws.String(key),
		ACL: types.ObjectCannedACLPublicRead}); err != nil {
		return notFound(err, "publishing an object")
	}
	return nil
}

// URL is where anyone reads the object at key, once it's published.
func (b *Bucket) URL(key string) string { return b.publicURL + "/" + key }

// notFound is ErrNoObject for an answer saying there's nothing at the key, and err, as what failed, for any other.
func notFound(err error, what string) error {
	if api, ok := errors.AsType[smithy.APIError](err); ok {
		switch api.ErrorCode() {
		case "NotFound", "NoSuchKey":
			return ErrNoObject
		}
	}
	return fmt.Errorf("%s: %w", what, err)
}
