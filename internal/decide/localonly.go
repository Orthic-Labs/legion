package decide

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLocalURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return isLoopbackHost(u.Hostname())
}

func urlHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	return u.Host
}

func truthyEnv(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func (c *Client) localOnly(s Settings) bool {
	return s.LocalOnly || truthyEnv(c.env.get("LEGION_DECIDE_LOCAL_ONLY"))
}

func (c *Client) checkEndpoint(localOnly bool, backend, endpoint string) error {
	if localOnly && (backend != "systemone" || !isLocalURL(endpoint)) {
		return decideErrorf("decision model is in local-only mode: backend %q at %q is not a loopback address; no request was sent", backend, urlHost(endpoint))
	}
	return nil
}

func (c *Client) dialLoopback(ctx context.Context, network, addr string) (net.Conn, error) {
	if c.onDial != nil {
		c.onDial(addr)
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if !isLoopbackHost(host) {
		return nil, fmt.Errorf("local-only mode refuses to dial %s", addr)
	}
	candidates := []string{host}
	if strings.EqualFold(host, "localhost") {
		candidates = []string{"127.0.0.1", "::1"}
	}
	var d net.Dialer
	var last error
	for _, h := range candidates {
		conn, derr := d.DialContext(ctx, network, net.JoinHostPort(h, port))
		if derr == nil {
			return conn, nil
		}
		last = derr
	}
	return nil, last
}

func (c *Client) localOnlyHTTP() HTTPDoer {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:               nil,
			DialContext:         c.dialLoopback,
			DisableKeepAlives:   true,
			TLSHandshakeTimeout: 10 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			if !isLocalURL(req.URL.String()) {
				return fmt.Errorf("local-only mode refuses a redirect to %s", req.URL.Host)
			}
			return nil
		},
	}
}
