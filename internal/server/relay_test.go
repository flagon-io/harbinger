package server

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// flushes is a ResponseWriter that hands over what's been written each time it's flushed.
type flushes struct {
	header  http.Header
	written strings.Builder
	flushed chan string
}

func (f *flushes) Header() http.Header         { return f.header }
func (f *flushes) WriteHeader(int)             {}
func (f *flushes) Write(b []byte) (int, error) { return f.written.Write(b) }
func (f *flushes) Flush()                      { f.flushed <- f.written.String() }

// A stream of server-sent events reaches the caller an event at a time, each flushed as it comes, not when the
// stream ends; any other answer is copied whole.
func TestRelayFlushesEachEvent(t *testing.T) {
	t.Parallel()
	body, events := io.Pipe()
	w := &flushes{header: http.Header{}, flushed: make(chan string, 4)}
	done := make(chan error, 1)
	go func() {
		done <- relay(w, &http.Response{Header: http.Header{"Content-Type": {"text/event-stream; charset=utf-8"}},
			Body: body})
	}()
	first := "event: text\ndata: \"Hello\"\n\n"
	if _, err := events.Write([]byte(first)); err != nil {
		t.Fatal(err)
	}
	if got := <-w.flushed; got != first {
		t.Fatalf("flushed %q before the stream went on, want %q", got, first)
	}
	if _, err := events.Write([]byte("event: done\ndata: {}\n\n")); err != nil {
		t.Fatal(err)
	}
	<-w.flushed
	_ = events.Close()
	if err := <-done; err != nil {
		t.Fatalf("relay: %v", err)
	}

	whole := &flushes{header: http.Header{}, flushed: make(chan string, 1)}
	err := relay(whole, &http.Response{Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{"a":1}`))})
	if err != nil || whole.written.String() != `{"a":1}` || len(whole.flushed) != 0 {
		t.Errorf("a JSON answer: %v, %q, flushed %d times", err, whole.written.String(), len(whole.flushed))
	}
}
