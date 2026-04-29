package relay

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"time"

	"github.com/masterking32/mhrvpn-desktop/internal/config"
	"golang.org/x/net/http2"
)

// newFrontedTransport returns an http.RoundTripper that:
//   1. Dials TCP to cfg.GoogleIP:443 directly (bypassing DNS).
//   2. Performs the TLS handshake using cfg.FrontDomain as SNI.
//   3. Speaks HTTP/2 to script.google.com (Host header set by caller).
//
// The fronting trick: blocking middleboxes only see the SNI, which is
// www.google.com and uncontroversial. Inside the encrypted tunnel we
// actually request paths under script.google.com.
func newFrontedTransport(cfg *config.Config) http.RoundTripper {
	tlsCfg := &tls.Config{
		ServerName:         cfg.FrontDomain,
		InsecureSkipVerify: !cfg.VerifySSL,
		NextProtos:         []string{"h2", "http/1.1"},
		MinVersion:         tls.VersionTLS12,
	}

	tcpDialer := &net.Dialer{
		Timeout:   time.Duration(cfg.TCPConnectTimeout) * time.Second,
		KeepAlive: 30 * time.Second,
	}
	tlsTimeout := time.Duration(cfg.TLSConnectTimeout) * time.Second

	dialContext := func(ctx context.Context, network, addr string) (net.Conn, error) {
		// Always go to the configured Google IP regardless of `addr`.
		target := net.JoinHostPort(cfg.GoogleIP, "443")
		return tcpDialer.DialContext(ctx, "tcp", target)
	}

	// dialTLS3 has the http.Transport.DialTLSContext signature (3 args).
	dialTLS3 := func(ctx context.Context, network, addr string) (net.Conn, error) {
		raw, err := dialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		if tlsTimeout > 0 {
			_ = raw.SetDeadline(time.Now().Add(tlsTimeout))
		}
		conn := tls.Client(raw, tlsCfg)
		if err := conn.HandshakeContext(ctx); err != nil {
			_ = raw.Close()
			return nil, err
		}
		_ = raw.SetDeadline(time.Time{})
		return conn, nil
	}

	// dialTLS4 has the http2.Transport.DialTLSContext signature (4 args).
	// We ignore the *tls.Config arg and use our pre-built tlsCfg with the
	// fronted SNI.
	dialTLS4 := func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
		return dialTLS3(ctx, network, addr)
	}

	// Try HTTP/2 first; fall back to HTTP/1.1 if the negotiated proto isn't h2.
	h2 := &http2.Transport{
		TLSClientConfig: tlsCfg,
		AllowHTTP:       false,
		DialTLSContext:  dialTLS4,
	}
	h1 := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialContext,
		DialTLSContext:        dialTLS3,
		TLSHandshakeTimeout:   tlsTimeout,
		ResponseHeaderTimeout: time.Duration(cfg.RelayTimeout) * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     false,
		TLSClientConfig:       tlsCfg,
	}

	return &fallbackTransport{primary: h2, fallback: h1}
}

// fallbackTransport tries the primary transport (H2) and on a connection-level
// error falls back to H1. Logical/HTTP errors from the primary are returned
// as-is.
type fallbackTransport struct {
	primary  http.RoundTripper
	fallback http.RoundTripper
}

func (t *fallbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Need to ensure the body can be replayed; relay payloads are small.
	resp, err := t.primary.RoundTrip(req)
	if err == nil {
		return resp, nil
	}
	if isTransportError(err) {
		return t.fallback.RoundTrip(req)
	}
	return nil, err
}

func isTransportError(err error) bool {
	if err == nil {
		return false
	}
	// Heuristic: anything that smells like "couldn't speak h2" qualifies.
	s := err.Error()
	for _, k := range []string{
		"http2", "tls", "EOF", "connection reset",
		"broken pipe", "no such host", "network is unreachable",
	} {
		if contains(s, k) {
			return true
		}
	}
	return false
}

func contains(s, sub string) bool {
	return len(sub) > 0 && len(s) >= len(sub) && (indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
