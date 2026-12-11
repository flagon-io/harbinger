package files_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/services/files"
)

// fakeClamd answers one INSTREAM session per connection: it reads the chunks and answers with what answer says of
// the bytes it read.
func fakeClamd(t *testing.T, answer func([]byte) string) string {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				r := bufio.NewReader(conn)
				command, err := r.ReadString(0)
				if err != nil || command != "zINSTREAM\x00" {
					return
				}
				var got []byte
				for {
					size := make([]byte, 4)
					if _, err := io.ReadFull(r, size); err != nil {
						return
					}
					n := binary.BigEndian.Uint32(size)
					if n == 0 {
						break
					}
					chunk := make([]byte, n)
					if _, err := io.ReadFull(r, chunk); err != nil {
						return
					}
					got = append(got, chunk...)
				}
				_, _ = conn.Write([]byte(answer(got) + "\x00"))
			}()
		}
	}()
	return l.Addr().String()
}

func TestClamd(t *testing.T) {
	t.Parallel()
	addr := fakeClamd(t, func(b []byte) string {
		switch {
		case bytes.Contains(b, []byte("EICAR")):
			return "stream: Eicar-Test-Signature FOUND"
		case bytes.Contains(b, []byte("broken")):
			return "INSTREAM size limit exceeded. ERROR"
		}
		return "stream: OK"
	})
	scanner, err := files.ParseScanner("clamd://" + addr)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// More than one chunk, so the stream is sent in parts.
	clean := strings.Repeat("a quiet photo ", 10000)
	if infected, err := scanner.Scan(ctx, strings.NewReader(clean)); err != nil || infected {
		t.Errorf("clean bytes: infected %v, %v; want clean", infected, err)
	}
	if infected, err := scanner.Scan(ctx, strings.NewReader(clean+"EICAR")); err != nil || !infected {
		t.Errorf("infected bytes: infected %v, %v; want infected", infected, err)
	}
	if _, err := scanner.Scan(ctx, strings.NewReader("broken")); err == nil {
		t.Error("an answer that's neither OK nor FOUND: no error, want one so the scan is tried again")
	}
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gone := l.Addr().String()
	_ = l.Close()
	if _, err := (files.Clamd{Addr: gone}).Scan(ctx, strings.NewReader("x")); err == nil {
		t.Error("a scanner that isn't there: no error, want one")
	}
}

func TestParseScanner(t *testing.T) {
	t.Parallel()
	if s, err := files.ParseScanner("none"); err != nil || s != files.NoScanner {
		t.Errorf("none: %v, %v; want NoScanner", s, err)
	}
	for _, bad := range []string{"", "clamd://", "clamd://host", "tcp://host:3310", "clamd://host:3310/x",
		"clamd://u:p@host:3310", "clamd://host:3310?x=1"} {
		if _, err := files.ParseScanner(bad); err == nil {
			t.Errorf("%q: no error, want one", bad)
		}
	}
}
