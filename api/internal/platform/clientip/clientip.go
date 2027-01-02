// Package clientip says which address a request comes from, for the rate
// limits and the sign-in log.
package clientip

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Resolver reads the client's address. Behind a reverse proxy (Caddy, nginx)
// every request comes from the proxy, so the real address is the last one the
// proxy added to X-Forwarded-For. That header is only trusted with TrustProxy:
// without a proxy in front, anyone could write it and pass for someone else.
type Resolver struct {
	TrustProxy bool
}

// IP returns the client's address, without the port. An IPv6 address is cut
// to its /64 network, since one device usually holds a whole /64 and would
// otherwise get a new limit for every address.
func (r Resolver) IP(req *http.Request) string {
	if r.TrustProxy {
		if fwd := req.Header.Values("X-Forwarded-For"); len(fwd) > 0 {
			last := fwd[len(fwd)-1]
			if i := strings.LastIndexByte(last, ','); i >= 0 {
				last = last[i+1:]
			}
			if ip := normalize(strings.TrimSpace(last)); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		host = req.RemoteAddr
	}
	if ip := normalize(host); ip != "" {
		return ip
	}
	return "unknown"
}

func normalize(s string) string {
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if addr.Is6() {
		p, err := addr.Prefix(64)
		if err == nil {
			return p.String()
		}
	}
	return addr.String()
}
