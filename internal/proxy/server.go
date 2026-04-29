// Package proxy implements the HTTP CONNECT and SOCKS5 listeners and
// dispatches each accepted connection to the appropriate handler.
package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/masterking32/mhrvpn-desktop/internal/config"
	"github.com/masterking32/mhrvpn-desktop/internal/mitm"
	"github.com/masterking32/mhrvpn-desktop/internal/relay"
)

// Server runs the HTTP-style proxy on cfg.ListenHost:cfg.ListenPort.
type Server struct {
	cfg     *config.Config
	logger  *slog.Logger
	relay   *relay.Client
	leaf    *mitm.LeafCache
	router  *Router
	ln      net.Listener
	stopCh  chan struct{}
	wg      sync.WaitGroup
}

// NewServer constructs a Server but does not start it.
func NewServer(cfg *config.Config, logger *slog.Logger, rc *relay.Client, leaf *mitm.LeafCache, router *Router) *Server {
	return &Server{
		cfg:    cfg,
		logger: logger,
		relay:  rc,
		leaf:   leaf,
		router: router,
		stopCh: make(chan struct{}),
	}
}

// Run blocks until ctx is cancelled or the listener errors.
func (s *Server) Run(ctx context.Context) error {
	addr := net.JoinHostPort(s.cfg.ListenHost, itoa(s.cfg.ListenPort))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.ln = ln
	s.logger.Info("HTTP proxy listening", "addr", addr)

	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				break
			}
			s.logger.Warn("accept error", "err", err)
			continue
		}
		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			s.handle(ctx, c)
		}(conn)
	}
	s.wg.Wait()
	return nil
}

// Addr returns the actual bound address (useful when port=0).
func (s *Server) Addr() net.Addr {
	if s.ln != nil {
		return s.ln.Addr()
	}
	return nil
}

func (s *Server) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))

	br := bufio.NewReader(conn)
	req, err := http.ReadRequest(br)
	if err != nil {
		if !errors.Is(err, io.EOF) {
			s.logger.Debug("read request failed", "err", err)
		}
		return
	}
	_ = conn.SetDeadline(time.Time{})

	if req.Method == http.MethodConnect {
		s.handleConnect(ctx, conn, br, req)
		return
	}
	s.handlePlainHTTP(ctx, conn, req)
}

// handleConnect handles the HTTPS tunnel setup. Depending on routing it
// either MITMs the connection (relay path) or direct-tunnels the bytes.
func (s *Server) handleConnect(ctx context.Context, conn net.Conn, br *bufio.Reader, req *http.Request) {
	host, port := splitHostPort(req.Host, "443")

	decision := s.router.Decide(host)
	s.logger.Debug("CONNECT", "host", host, "port", port, "decision", decision.String())

	switch decision.Kind {
	case RouteBlock:
		writeStatus(conn, "HTTP/1.1 403 Forbidden")
		return
	case RouteDirect, RouteSNIRewrite:
		writeStatus(conn, "HTTP/1.1 200 Connection established")
		// For SNI-rewrite, the dialer in direct.go redirects to Google IP
		// and rewrites SNI on first ClientHello bytes. Both use raw TCP
		// passthrough beyond that.
		s.tunnelRaw(ctx, conn, br, host, port, decision)
		return
	case RouteRelay:
		writeStatus(conn, "HTTP/1.1 200 Connection established")
		s.mitmAndRelay(ctx, conn, br, host, port)
		return
	}
}

// mitmAndRelay performs a TLS handshake with the client using a per-host
// minted leaf cert, then reads HTTPS requests and forwards each through
// the Apps Script relay.
func (s *Server) mitmAndRelay(ctx context.Context, conn net.Conn, br *bufio.Reader, host, port string) {
	tlsCfg := &tls.Config{
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			name := hello.ServerName
			if name == "" {
				name = host
			}
			return s.leaf.Get(name)
		},
		MinVersion: tls.VersionTLS12,
	}

	// Drain anything already buffered from br before handing the conn over.
	pre := bufferedBytes(br)
	wrapped := &prefixConn{Conn: conn, pre: pre}

	tlsConn := tls.Server(wrapped, tlsCfg)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		s.logger.Debug("MITM handshake failed", "host", host, "err", err)
		return
	}
	defer tlsConn.Close()

	scheme := "https"
	tlsBR := bufio.NewReader(tlsConn)

	// Loop: keep-alive per-connection requests.
	for {
		_ = tlsConn.SetDeadline(time.Now().Add(120 * time.Second))
		req, err := http.ReadRequest(tlsBR)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				s.logger.Debug("MITM read request", "err", err)
			}
			return
		}
		_ = tlsConn.SetDeadline(time.Time{})

		target := scheme + "://" + req.Host + req.URL.RequestURI()
		var bodyBytes []byte
		if req.Body != nil {
			bodyBytes, _ = io.ReadAll(req.Body)
			_ = req.Body.Close()
		}

		resp, err := s.relay.Do(ctx, req.Method, target, req.Header, bodyBytes)
		if err != nil {
			s.logger.Warn("relay failed", "url", target, "err", err)
			writeStatus(tlsConn, "HTTP/1.1 502 Bad Gateway")
			tlsConn.Write([]byte("\r\nrelay error: " + err.Error()))
			return
		}
		if err := writeResponse(tlsConn, resp); err != nil {
			s.logger.Debug("write response", "err", err)
			return
		}

		// Honor Connection: close for HTTP/1.0 clients.
		if strings.EqualFold(req.Header.Get("Connection"), "close") || req.ProtoMajor == 1 && req.ProtoMinor == 0 {
			return
		}
	}
}

// handlePlainHTTP handles non-CONNECT (i.e. plain http://) requests.
func (s *Server) handlePlainHTTP(ctx context.Context, conn net.Conn, req *http.Request) {
	host, _ := splitHostPort(req.Host, "80")
	decision := s.router.Decide(host)
	s.logger.Debug("HTTP", "host", host, "method", req.Method, "decision", decision.String())

	switch decision.Kind {
	case RouteBlock:
		writeStatus(conn, "HTTP/1.1 403 Forbidden")
		return
	case RouteDirect, RouteSNIRewrite:
		s.directHTTP(ctx, conn, req, decision)
		return
	case RouteRelay:
		target := req.URL.String()
		if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
			target = "http://" + req.Host + req.URL.RequestURI()
		}
		var bodyBytes []byte
		if req.Body != nil {
			bodyBytes, _ = io.ReadAll(req.Body)
		}
		resp, err := s.relay.Do(ctx, req.Method, target, req.Header, bodyBytes)
		if err != nil {
			s.logger.Warn("relay failed", "url", target, "err", err)
			writeStatus(conn, "HTTP/1.1 502 Bad Gateway")
			return
		}
		_ = writeResponse(conn, resp)
	}
}

// directHTTP forwards a plain http:// request without going through the relay.
func (s *Server) directHTTP(ctx context.Context, conn net.Conn, req *http.Request, decision Decision) {
	host, port := splitHostPort(req.Host, "80")
	dialAddr := net.JoinHostPort(host, port)

	d := &net.Dialer{Timeout: time.Duration(s.cfg.TCPConnectTimeout) * time.Second}
	upstream, err := d.DialContext(ctx, "tcp", dialAddr)
	if err != nil {
		writeStatus(conn, "HTTP/1.1 502 Bad Gateway")
		return
	}
	defer upstream.Close()

	// Strip Proxy-* headers and re-issue the request.
	req.Header.Del("Proxy-Connection")
	req.Header.Del("Proxy-Authorization")
	req.RequestURI = ""

	if err := req.Write(upstream); err != nil {
		return
	}
	pipe(conn, upstream)
}

// --- helpers ---

func writeStatus(w io.Writer, line string) {
	_, _ = io.WriteString(w, line+"\r\n\r\n")
}

func writeResponse(w io.Writer, resp *http.Response) error {
	if resp.Header == nil {
		resp.Header = http.Header{}
	}
	// Stable response framing.
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	var sb strings.Builder
	proto := resp.Proto
	if proto == "" {
		proto = "HTTP/1.1"
	}
	sb.WriteString(proto)
	sb.WriteString(" ")
	sb.WriteString(itoa(resp.StatusCode))
	sb.WriteString(" ")
	sb.WriteString(http.StatusText(resp.StatusCode))
	sb.WriteString("\r\n")

	resp.Header.Del("Transfer-Encoding")
	resp.Header.Set("Content-Length", itoa(len(body)))
	for k, vs := range resp.Header {
		for _, v := range vs {
			sb.WriteString(k)
			sb.WriteString(": ")
			sb.WriteString(v)
			sb.WriteString("\r\n")
		}
	}
	sb.WriteString("\r\n")

	if _, err := io.WriteString(w, sb.String()); err != nil {
		return err
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	return nil
}

func splitHostPort(addr, defaultPort string) (string, string) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, defaultPort
	}
	if port == "" {
		port = defaultPort
	}
	return host, port
}

func itoa(n int) string {
	// Avoid strconv import noise in this file.
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// prefixConn lets us prepend bytes already read from a bufio.Reader
// back into the conn before further reads.
type prefixConn struct {
	net.Conn
	pre []byte
}

func (p *prefixConn) Read(b []byte) (int, error) {
	if len(p.pre) > 0 {
		n := copy(b, p.pre)
		p.pre = p.pre[n:]
		return n, nil
	}
	return p.Conn.Read(b)
}

func bufferedBytes(br *bufio.Reader) []byte {
	n := br.Buffered()
	if n == 0 {
		return nil
	}
	b, _ := br.Peek(n)
	out := make([]byte, len(b))
	copy(out, b)
	_, _ = br.Discard(n)
	return out
}

func pipe(a, b io.ReadWriteCloser) {
	done := make(chan struct{}, 2)
	cp := func(dst io.Writer, src io.Reader) {
		_, _ = io.Copy(dst, src)
		done <- struct{}{}
	}
	go cp(a, b)
	go cp(b, a)
	<-done
}
