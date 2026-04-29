package proxy

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/masterking32/mhrvpn-desktop/internal/config"
)

// Socks5Server implements a minimal SOCKS5 CONNECT listener that forwards
// to the same routing logic as the HTTP proxy.
type Socks5Server struct {
	cfg    *config.Config
	logger *slog.Logger
	srv    *Server // reuse handlers
	ln     net.Listener
	wg     sync.WaitGroup
}

// NewSocks5Server returns a SOCKS5 listener that routes through the given
// HTTP-style Server (for relay/MITM/direct decisions).
func NewSocks5Server(cfg *config.Config, logger *slog.Logger, srv *Server) *Socks5Server {
	return &Socks5Server{cfg: cfg, logger: logger, srv: srv}
}

// Run blocks until ctx is cancelled.
func (s *Socks5Server) Run(ctx context.Context) error {
	addr := net.JoinHostPort(s.cfg.ListenHost, strconv.Itoa(s.cfg.Socks5Port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	s.ln = ln
	s.logger.Info("SOCKS5 listening", "addr", addr)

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
			s.logger.Warn("socks5 accept error", "err", err)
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

func (s *Socks5Server) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

	// Greeting: VER NMETHODS METHODS...
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(conn, hdr); err != nil {
		return
	}
	if hdr[0] != 0x05 {
		return
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(conn, methods); err != nil {
		return
	}
	// Reply: VER METHOD (no auth)
	if _, err := conn.Write([]byte{0x05, 0x00}); err != nil {
		return
	}

	// Request: VER CMD RSV ATYP DST.ADDR DST.PORT
	req := make([]byte, 4)
	if _, err := io.ReadFull(conn, req); err != nil {
		return
	}
	if req[0] != 0x05 || req[1] != 0x01 {
		// Only CONNECT is supported.
		conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	var host string
	switch req[3] {
	case 0x01: // IPv4
		buf := make([]byte, 4)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return
		}
		host = net.IP(buf).String()
	case 0x03: // domain
		ln := make([]byte, 1)
		if _, err := io.ReadFull(conn, ln); err != nil {
			return
		}
		buf := make([]byte, ln[0])
		if _, err := io.ReadFull(conn, buf); err != nil {
			return
		}
		host = string(buf)
	case 0x04: // IPv6
		buf := make([]byte, 16)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return
		}
		host = net.IP(buf).String()
	default:
		conn.Write([]byte{0x05, 0x08, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	portBuf := make([]byte, 2)
	if _, err := io.ReadFull(conn, portBuf); err != nil {
		return
	}
	port := int(portBuf[0])<<8 | int(portBuf[1])

	// Reply: success.
	if _, err := conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	_ = conn.SetDeadline(time.Time{})

	// Hand off to the HTTP-side router by faking a CONNECT decision.
	// Note: SOCKS5 clients often pre-resolve domains to IPs (e.g. Telegram).
	// In that case we can't MITM and can only direct-tunnel, which means
	// IP-blocked endpoints won't work over SOCKS5. The README documents this.
	decision := s.srv.router.Decide(host)
	switch decision.Kind {
	case RouteBlock:
		return
	case RouteRelay:
		// SOCKS5 + relay is not generally feasible because relay needs HTTP
		// semantics. Fall through to direct or sni-rewrite when possible.
		if isIP(host) {
			s.tunnelDirect(ctx, conn, host, port)
			return
		}
		// For hostnames, MITM by intercepting TLS like the HTTP proxy.
		s.srv.mitmAndRelay(ctx, conn, nil, host, strconv.Itoa(port))
	case RouteSNIRewrite:
		s.tunnelSNI(ctx, conn, decision.FrontIP, port, decision.FrontSNI)
	case RouteDirect:
		s.tunnelDirect(ctx, conn, host, port)
	}
}

func (s *Socks5Server) tunnelDirect(ctx context.Context, conn net.Conn, host string, port int) {
	d := &net.Dialer{Timeout: time.Duration(s.cfg.TCPConnectTimeout) * time.Second}
	upstream, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return
	}
	defer upstream.Close()
	pipe(conn, upstream)
}

func (s *Socks5Server) tunnelSNI(ctx context.Context, conn net.Conn, frontIP string, port int, frontSNI string) {
	d := &net.Dialer{Timeout: time.Duration(s.cfg.TCPConnectTimeout) * time.Second}
	upstream, err := d.DialContext(ctx, "tcp", net.JoinHostPort(frontIP, strconv.Itoa(port)))
	if err != nil {
		return
	}
	defer upstream.Close()

	first, err := readClientHello(conn, nil, 4096)
	if err == nil {
		if rewritten, ok := rewriteSNI(first, frontSNI); ok {
			if _, werr := upstream.Write(rewritten); werr != nil {
				return
			}
			pipe(conn, upstream)
			return
		}
	}
	pipe(conn, upstream)
}

func isIP(s string) bool {
	return net.ParseIP(s) != nil
}
