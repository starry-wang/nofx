package security

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

// The administrator may bind one exact model base to one private LAN address.
// This is not a general hostname exception; no proxy, redirects or DNS re-resolution.
func ModelGateway(base string) *http.Transport {
	if base == "" || base != os.Getenv("STARRY_MODEL_BASE") {
		return nil
	}
	u, e := url.Parse(base)
	ip := net.ParseIP(os.Getenv("STARRY_MODEL_LAN_IP"))
	if e != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Host != u.Hostname() || net.ParseIP(u.Host) != nil || strings.ContainsAny(base, "?#%\\") || path.Clean(u.Path) != u.Path || ip.To4() == nil || !ip.IsPrivate() {
		return nil
	}
	host := net.JoinHostPort(u.Host, "443")
	dest := net.JoinHostPort(ip.String(), "443")
	return &http.Transport{DisableKeepAlives: true, TLSHandshakeTimeout: 10 * time.Second, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != host || network != "tcp" {
			return nil, errors.New("gateway address mismatch")
		}
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", dest)
	}}
}
