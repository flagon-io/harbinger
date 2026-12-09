package server

import (
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/flagon-io/harbinger/internal/config"
)

// composeDefault is a compose file's ${NAME:-default}, its default kept: what the file says with nothing in .env.
var composeDefault = regexp.MustCompile(`\$\{[A-Z_]+:-([^}]*)\}`)

// The self-hosting example (.deploy/compose/compose.yml) trusts only the address its reverse proxy's requests really
// come from: never a whole private range, which a client on the operator's own network has an address in. Behind the
// proxy, X-Forwarded-For is "<what the client wrote>, <the client>", and the client must be the one believed, wherever
// it is, a LAN included.
func TestSelfHostingExampleTrustsOnlyItsProxy(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(filepath.Join("..", "..", ".deploy", "compose", "compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?m)^\s*TRUSTED_PROXIES:\s*(\S+)\s*$`).FindAllStringSubmatch(string(src), -1)
	if len(found) != 2 {
		t.Fatalf("%d TRUSTED_PROXIES in the compose file, want the API's and the app's", len(found))
	}
	api, app := composeDefault.ReplaceAllString(found[0][1], "$1"), composeDefault.ReplaceAllString(found[1][1], "$1")
	if app != "127.0.0.1,::1" {
		t.Errorf("the app trusts %q, want this machine's loopback alone", app)
	}
	for entry := range strings.SplitSeq(api+","+app, ",") {
		if p, err := netip.ParsePrefix(entry); err == nil && !p.IsSingleIP() {
			t.Errorf("%s is a range: trust the proxy's own address", entry)
		}
	}

	gateway := netip.MustParseAddr(api)
	subnet := regexp.MustCompile(`(?m)^\s*-\s*subnet:\s*(\S+)\s*$`).FindStringSubmatch(string(src))
	if subnet == nil {
		t.Fatal("the compose file fixes no subnet for its network")
	}
	if p := netip.MustParsePrefix(composeDefault.ReplaceAllString(subnet[1], "$1")); !p.Contains(gateway) {
		t.Errorf("the API trusts %s, outside its network's subnet %s", gateway, p)
	}

	c := clientsFrom(t, map[string]string{"CLIENT_IP_HEADER": "X-Forwarded-For", "TRUSTED_PROXIES": api})
	for _, lan := range []string{"192.168.1.50", "10.1.2.3", "172.16.5.5", "172.31.83.20"} {
		r := request(gateway.String(), map[string][]string{"X-Forwarded-For": {forged + ", " + lan}})
		if got := c.clientIP(r, false); got.String() != lan {
			t.Errorf("a client at %s naming itself %s is %v, want %s", lan, forged, got, lan)
		}
	}
	// Another container on the network, the app among them, is no proxy: what it writes is ignored.
	r := request("172.31.83.5", map[string][]string{"X-Forwarded-For": {forged}})
	if got := c.clientIP(r, false); got.String() != "172.31.83.5" {
		t.Errorf("a container naming %s is %v, want its own address", forged, got)
	}
	if _, err := config.LoadClientIP(func(k string) string {
		return map[string]string{"CLIENT_IP_HEADER": "X-Forwarded-For", "TRUSTED_PROXIES": app}[k]
	}, config.EnvProduction); err != nil {
		t.Errorf("the app's TRUSTED_PROXIES: %v", err)
	}
}
