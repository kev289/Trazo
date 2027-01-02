package clientip

import (
	"net/http/httptest"
	"testing"
)

func TestIP(t *testing.T) {
	cases := []struct {
		name   string
		trust  bool
		remote string
		fwd    []string
		want   string
	}{
		{"remote address", false, "203.0.113.7:5555", nil, "203.0.113.7"},
		{"forwarded header ignored without a proxy", false, "203.0.113.7:5555", []string{"198.51.100.1"}, "203.0.113.7"},
		{"last address the proxy added", true, "10.0.0.2:80", []string{"1.1.1.1, 198.51.100.9"}, "198.51.100.9"},
		{"last of several headers", true, "10.0.0.2:80", []string{"1.1.1.1", "198.51.100.9"}, "198.51.100.9"},
		{"garbage falls back to the remote address", true, "10.0.0.2:80", []string{"nope"}, "10.0.0.2"},
		{"IPv6 is cut to its /64", false, "[2001:db8:1:2:3:4:5:6]:443", nil, "2001:db8:1:2::/64"},
		{"IPv4 inside IPv6", false, "[::ffff:192.0.2.1]:443", nil, "192.0.2.1"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		for _, v := range c.fwd {
			r.Header.Add("X-Forwarded-For", v)
		}
		if got := (Resolver{TrustProxy: c.trust}).IP(r); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
