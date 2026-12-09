package identity

import (
	"bufio"
	"context"
	"crypto/sha1" // Pwned Passwords is keyed by SHA-1: a lookup key here, never how a password is kept
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// PwnedPasswordsURL is Have I Been Pwned's Pwned Passwords API: hundreds of millions of passwords seen in breaches,
// by their SHA-1 hashes.
const PwnedPasswordsURL = "https://api.pwnedpasswords.com"

// breachCheckTimeout bounds one check: a slow answer is treated as no answer, so it can't hold a sign-up up.
const breachCheckTimeout = 2 * time.Second

// PwnedPasswords checks passwords against Pwned Passwords' range API, by k-anonymity: only the first five hex
// characters of a password's SHA-1 hash leave the API, the service answers every suffix it knows under that prefix,
// and the match is made here. Add-Padding asks it to pad every answer to a similar size with made-up suffixes (counted
// 0), so even the answer's length says nothing of which prefix was asked for.
type PwnedPasswords struct {
	// URL is the API's origin: PwnedPasswordsURL, or a test's server. Its ranges are at URL/range/{prefix}.
	URL string
	// Client makes the requests: nil is one with breachCheckTimeout.
	Client *http.Client
}

var errBreachCheck = errors.New("checking pwned passwords")

// Breached says whether the password is known from a breach. An error means the service couldn't say: it never
// quotes the request's URL, which carries the hash's prefix.
func (p PwnedPasswords) Breached(ctx context.Context, password string) (bool, error) {
	sum := sha1.Sum([]byte(password))
	digest := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := digest[:5], digest[5:]
	ctx, cancel := context.WithTimeout(ctx, breachCheckTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(p.URL, "/")+"/range/"+prefix, nil)
	if err != nil {
		return false, fmt.Errorf("%w: its URL isn't one", errBreachCheck) // the parser's error would quote it
	}
	req.Header.Set("Add-Padding", "true")
	req.Header.Set("User-Agent", "harbinger")
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: breachCheckTimeout}
	}
	res, err := client.Do(req)
	if err != nil {
		if u, ok := errors.AsType[*url.Error](err); ok {
			err = u.Err // the cause alone, without the URL
		}
		return false, fmt.Errorf("%w: %w", errBreachCheck, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("%w: %s", errBreachCheck, res.Status)
	}
	// Each line is SUFFIX:COUNT; a padding line's count is 0, and it was never in a breach.
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		got, count, ok := strings.Cut(strings.TrimSpace(lines.Text()), ":")
		if !ok {
			return false, fmt.Errorf("%w: an answer that isn't SUFFIX:COUNT", errBreachCheck)
		}
		n, err := strconv.Atoi(count)
		if err != nil {
			return false, fmt.Errorf("%w: an answer that isn't SUFFIX:COUNT", errBreachCheck)
		}
		if n > 0 && strings.EqualFold(got, suffix) {
			return true, nil
		}
	}
	if err := lines.Err(); err != nil {
		return false, fmt.Errorf("%w: %w", errBreachCheck, err)
	}
	return false, nil
}
