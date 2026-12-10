package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

// validated gives every GET's 200 a strong ETag, a hash of its body, and answers 304 Not Modified, with no body, to a
// request whose If-None-Match names it: a client revalidating what it has (Cache-Control: private, no-cache, the
// server's default) gets a few bytes instead of the whole answer again. The hash is over the bytes sent, so equal
// bodies, and only equal bodies, share an ETag; Vary (Api-Version) keeps one version's from standing for another's.
//
// An operation answering one record sets its own ETag, the record's version (`"3"`), and it stands: If-Match on the
// record's writes names it. The operation still runs: this saves the transfer, not the work.
func validated(ctx huma.Context, next func(huma.Context)) {
	if ctx.Method() != http.MethodGet {
		next(ctx)
		return
	}
	buf := &buffered{hctx: ctx}
	next(buf)
	status := buf.Status()
	if status != http.StatusOK {
		ctx.SetStatus(status)
		_, _ = ctx.BodyWriter().Write(buf.body.Bytes())
		return
	}
	// A record's ETag is its version (VersionTag), which its operation set and If-Match on its writes names: kept.
	_, w := humago.Unwrap(ctx)
	etag := w.Header().Get("ETag")
	if etag == "" {
		sum := sha256.Sum256(buf.body.Bytes())
		etag = `"` + base64.RawURLEncoding.EncodeToString(sum[:18]) + `"`
		ctx.SetHeader("ETag", etag)
	}
	if matches(ctx.Header("If-None-Match"), etag) {
		w.Header().Del("Content-Type")
		w.Header().Del("Content-Length")
		ctx.SetStatus(http.StatusNotModified)
		return
	}
	ctx.SetStatus(status)
	_, _ = ctx.BodyWriter().Write(buf.body.Bytes())
}

// matches reports whether an If-None-Match header names etag, or is "*". It compares weakly, as RFC 9110 has
// If-None-Match do: W/"x" matches "x".
func matches(ifNoneMatch, etag string) bool {
	for tag := range strings.SplitSeq(ifNoneMatch, ",") {
		tag = strings.TrimPrefix(strings.TrimSpace(tag), "W/")
		if tag == "*" || tag == etag {
			return true
		}
	}
	return false
}

// buffered holds an operation's status and body until it's done, so its ETag can be worked out and set before
// either is sent. Headers pass straight through: none is sent until the status is.
type buffered struct {
	hctx
	status int
	body   bytes.Buffer
}

// hctx is huma.Context under a name of its own, so a wrapper can embed it beside its Context method.
type hctx = huma.Context

func (b *buffered) Unwrap() huma.Context { return b.hctx }
func (b *buffered) SetStatus(code int)   { b.status = code }
func (b *buffered) BodyWriter() io.Writer {
	return &b.body
}

func (b *buffered) Status() int {
	if b.status == 0 {
		return http.StatusOK
	}
	return b.status
}
