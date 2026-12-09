package config

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// ForwardedFor is the one list-valued header CLIENT_IP_HEADER may name: each proxy appends the address it took the
// request from, so the client is the right-most address that isn't a trusted proxy's.
const ForwardedFor = "X-Forwarded-For"

// ReservedClientIPHeader is the header the app forwards the address of the person it calls the API for in, believed
// only with the internal token (internal/server). It can't also be the header a proxy in front sets.
const ReservedClientIPHeader = "Harbinger-Client-Ip"

// ClientIP is where a request's client address comes from: the connection's own address, or a header that the proxy
// in front of the process sets. A header is believed only from a trusted proxy, so a client can't name itself.
type ClientIP struct {
	// Header is the header the proxy in front names the client in, in canonical form, or "" for none: the
	// connection's address is the client's.
	Header string
	// TrustedProxies are the networks the proxies in front connect from. Header is believed only when the connection
	// comes from one; with X-Forwarded-For, the addresses in them are skipped from the right.
	TrustedProxies []netip.Prefix
}

// Trusts reports whether addr is a trusted proxy's.
func (c ClientIP) Trusts(addr netip.Addr) bool {
	for _, p := range c.TrustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// LoadClientIP reads CLIENT_IP_HEADER and TRUSTED_PROXIES. It fails closed: outside local, CLIENT_IP_HEADER must say
// where the client's address is, a header's name or none (the connection's own address), so it's never a guess; and a
// header needs TRUSTED_PROXIES, the networks allowed to set it. Locally, unset is none.
func LoadClientIP(getenv func(string) string, env Env) (ClientIP, error) {
	header, err := LocalDefault(getenv, env, "CLIENT_IP_HEADER", "none")
	if err != nil {
		return ClientIP{}, errors.New("CLIENT_IP_HEADER is not set: none (the connection's address), or the header the " +
			"proxy in front names the client in, such as X-Forwarded-For, X-Real-IP or CF-Connecting-IP")
	}
	proxies := strings.TrimSpace(getenv("TRUSTED_PROXIES"))
	if strings.EqualFold(strings.TrimSpace(header), "none") {
		if proxies != "" {
			return ClientIP{}, errors.New("TRUSTED_PROXIES is set, but CLIENT_IP_HEADER is none: name the header the " +
				"proxies set, or leave TRUSTED_PROXIES unset")
		}
		return ClientIP{}, nil
	}
	if !validHeaderName(header) {
		return ClientIP{}, fmt.Errorf("CLIENT_IP_HEADER %q is not a header name: none, or a name such as X-Forwarded-For",
			header)
	}
	header = http.CanonicalHeaderKey(header)
	if header == ReservedClientIPHeader {
		return ClientIP{}, errors.New("CLIENT_IP_HEADER can't be Harbinger-Client-IP: the app forwards people's " +
			"addresses in it, believed only with INTERNAL_TOKEN")
	}
	if proxies == "" {
		return ClientIP{}, fmt.Errorf("TRUSTED_PROXIES is not set: the networks the proxies that set %s connect from, "+
			"comma-separated CIDRs (10.0.0.0/8,192.168.1.10/32), or 0.0.0.0/0,::/0 when nothing but the proxy can reach "+
			"this process", header)
	}
	c := ClientIP{Header: header}
	for entry := range strings.SplitSeq(proxies, ",") {
		entry = strings.TrimSpace(entry)
		p, err := netip.ParsePrefix(entry)
		if err != nil {
			a, aerr := netip.ParseAddr(entry)
			if aerr != nil {
				return ClientIP{}, fmt.Errorf("TRUSTED_PROXIES entry %q is neither a CIDR (10.0.0.0/8) nor an address",
					entry)
			}
			p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
		}
		c.TrustedProxies = append(c.TrustedProxies, p.Masked())
	}
	return c, nil
}

// validHeaderName reports whether s is an HTTP field name: one or more of RFC 9110's token characters.
func validHeaderName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r > 0x7e || r <= ' ' || strings.ContainsRune(`"(),/:;<=>?@[\]{}`, r) {
			return false
		}
	}
	return true
}
