package database

import (
	"net"
	"net/url"
	"strings"
)

// The kinds of host a database URL can name, by Managed Postgres's names for them: its pooler's
// (pgbouncer.<cluster>.flympg.net), in transaction mode, or Postgres itself (direct.<cluster>.flympg.net).
const (
	HostPooled  = "pooled"
	HostDirect  = "direct"
	HostLocal   = "local"   // this machine: compose.yml's Postgres, or its pooler
	HostOther   = "other"   // a host named neither way
	HostUnknown = "unknown" // no URL, or none that parses
)

// HostKind says which kind of host url names, without saying anything else about it: what a log line or a check may
// show of a connection string, which is a secret. The API's own connections are pooled, once the cluster has a
// pooler; migrations need a session of their own, so the owner's are always direct.
func HostKind(u string) string {
	parsed, err := url.Parse(u)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") || parsed.Hostname() == "" {
		return HostUnknown
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "localhost" {
		return HostLocal
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() {
			return HostLocal
		}
		return HostOther
	}
	switch label, _, _ := strings.Cut(host, "."); label {
	case "pgbouncer":
		return HostPooled
	case "direct":
		return HostDirect
	}
	return HostOther
}
