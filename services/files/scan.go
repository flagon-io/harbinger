package files

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"time"
)

// Scanner scans a version's bytes for malware: the install's scanner, a provider contract with one adapter for an
// open-source scanning daemon run beside the API (FILES_SCANNER).
type Scanner interface {
	// Scan reads r to its end and says whether what it read is infected. An error says nothing either way: the scan
	// is tried again.
	Scan(ctx context.Context, r io.Reader) (infected bool, err error)
}

// NoScanner is an install's choice to scan nothing (FILES_SCANNER=none): every version is ready once its bytes are
// checked, and says its scan was skipped, so it's never silent.
var NoScanner Scanner = noScanner{}

type noScanner struct{}

func (noScanner) Scan(context.Context, io.Reader) (bool, error) { return false, nil }

// ParseScanner reads FILES_SCANNER: none, or clamd://host:port, a ClamAV daemon's TCP address.
func ParseScanner(setting string) (Scanner, error) {
	if setting == "none" {
		return NoScanner, nil
	}
	u, err := url.Parse(setting)
	if err != nil || u.Scheme != "clamd" || u.Host == "" || u.Port() == "" || u.Path != "" || u.RawQuery != "" ||
		u.User != nil {
		return nil, errors.New("FILES_SCANNER takes none, or clamd://host:port")
	}
	return Clamd{Addr: u.Host}, nil
}

// Clamd scans by a ClamAV daemon's INSTREAM command over TCP: the bytes in chunks, each after its length, then a
// zero length, and one line back saying OK or what was found.
type Clamd struct {
	Addr string
}

// clamdChunk is the most sent at once: well under the daemon's StreamMaxLength's chunk limit.
const clamdChunk = 64 << 10

// Scan implements Scanner.
func (c Clamd) Scan(ctx context.Context, r io.Reader) (bool, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", c.Addr)
	if err != nil {
		return false, fmt.Errorf("reaching the scanner: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(5 * time.Minute))
	}
	if _, err := conn.Write([]byte("zINSTREAM\x00")); err != nil {
		return false, fmt.Errorf("scanning: %w", err)
	}
	buf := make([]byte, clamdChunk)
	frame := make([]byte, 0, 4+clamdChunk)
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			frame = binary.BigEndian.AppendUint32(frame[:0], uint32(n)) //nolint:gosec // at most clamdChunk
			frame = append(frame, buf[:n]...)
			if _, err := conn.Write(frame); err != nil {
				return false, fmt.Errorf("scanning: %w", err)
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return false, rerr
		}
	}
	if _, err := conn.Write([]byte{0, 0, 0, 0}); err != nil {
		return false, fmt.Errorf("scanning: %w", err)
	}
	reply, err := io.ReadAll(io.LimitReader(conn, 4096))
	if err != nil {
		return false, fmt.Errorf("reading the scanner's answer: %w", err)
	}
	line := strings.TrimSpace(string(bytes.TrimRight(reply, "\x00")))
	switch {
	case strings.HasSuffix(line, " OK"):
		return false, nil
	case strings.HasSuffix(line, " FOUND"):
		return true, nil
	}
	return false, errors.New("the scanner couldn't scan the file") // its answer isn't logged: it may name the file
}
