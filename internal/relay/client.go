// Package relay implements the Apps Script relay client. It posts an
// envelope describing the user's intended request to the deployed
// Code.gs endpoint, fronted via a Google IP, and returns the response.
package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/masterking32/mhrvpn-desktop/internal/config"
)

// Client posts envelopes to one or more Apps Script deployments.
type Client struct {
	cfg     *config.Config
	scripts []string
	rr      atomic.Uint64 // round-robin counter
	hc      *http.Client
}

// New constructs a Client and warms the underlying transport.
func New(cfg *config.Config) (*Client, error) {
	scripts := cfg.AllScriptIDs()
	if len(scripts) == 0 {
		return nil, errors.New("no script IDs configured")
	}

	tr := newFrontedTransport(cfg)
	hc := &http.Client{
		Transport: tr,
		Timeout:   time.Duration(cfg.RelayTimeout) * time.Second,
	}

	return &Client{
		cfg:     cfg,
		scripts: scripts,
		hc:      hc,
	}, nil
}

// Envelope is the payload format that Code.gs expects.
// Mirrors the upstream Python project's protocol.
type Envelope struct {
	Auth    string            `json:"auth"`
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`     // base64
	BodyEnc string            `json:"body_enc,omitempty"` // "base64"
}

// Reply is what Code.gs returns.
type Reply struct {
	OK         bool                `json:"ok"`
	Status     int                 `json:"status"`
	StatusText string              `json:"statusText,omitempty"`
	Headers    map[string][]string `json:"headers,omitempty"`
	Body       string              `json:"body,omitempty"`     // base64
	BodyEnc    string              `json:"body_enc,omitempty"` // "base64"
	Error      string              `json:"error,omitempty"`
}

// Do executes a single relayed request.
func (c *Client) Do(ctx context.Context, method, target string, hdr http.Header, body []byte) (*http.Response, error) {
	env := &Envelope{
		Auth:   c.cfg.AuthKey,
		Method: method,
		URL:    target,
		Headers: flattenHeaders(hdr),
	}
	if len(body) > 0 {
		env.Body = base64.StdEncoding.EncodeToString(body)
		env.BodyEnc = "base64"
	}

	payload, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("marshal envelope: %w", err)
	}

	endpoint := c.pickEndpoint()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	// The Host header is the front domain; the dialer routes via google_ip.
	req.Host = "script.google.com"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; MasterHttpRelay/1.0)")
	req.Header.Set("X-Request-ID", randHex(8))

	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("relay POST: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("relay status %d", resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, c.cfg.MaxResponseBodyBytes+1024)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read relay body: %w", err)
	}

	// Apps Script can return HTML (quota / 404 / consent screens) instead of
	// our JSON envelope. Surface a clear error when that happens.
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		preview := string(trimmed)
		if len(preview) > 120 {
			preview = preview[:120] + "..."
		}
		return nil, fmt.Errorf("502 Bad JSON from relay: %s", preview)
	}

	var rep Reply
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, fmt.Errorf("decode reply: %w", err)
	}
	if !rep.OK && rep.Error != "" {
		return nil, fmt.Errorf("relay error: %s", rep.Error)
	}

	var bodyBytes []byte
	if rep.Body != "" {
		if rep.BodyEnc == "base64" {
			bodyBytes, err = base64.StdEncoding.DecodeString(rep.Body)
			if err != nil {
				return nil, fmt.Errorf("decode body: %w", err)
			}
		} else {
			bodyBytes = []byte(rep.Body)
		}
	}

	hdrOut := make(http.Header, len(rep.Headers))
	for k, vs := range rep.Headers {
		for _, v := range vs {
			hdrOut.Add(k, v)
		}
	}

	return &http.Response{
		Status:        fmt.Sprintf("%d %s", rep.Status, rep.StatusText),
		StatusCode:    rep.Status,
		Header:        hdrOut,
		Body:          io.NopCloser(bytes.NewReader(bodyBytes)),
		ContentLength: int64(len(bodyBytes)),
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
	}, nil
}

func (c *Client) pickEndpoint() string {
	n := c.rr.Add(1) - 1
	id := c.scripts[int(n%uint64(len(c.scripts)))]
	return fmt.Sprintf("https://script.google.com/macros/s/%s/exec", url.PathEscape(id))
}

func flattenHeaders(h http.Header) map[string]string {
	if len(h) == 0 {
		return nil
	}
	out := make(map[string]string, len(h))
	for k, vs := range h {
		// Skip hop-by-hop headers; the relay rebuilds the request.
		switch strings.ToLower(k) {
		case "proxy-connection", "connection", "keep-alive", "te", "trailer",
			"transfer-encoding", "upgrade", "host":
			continue
		}
		out[k] = strings.Join(vs, ", ")
	}
	return out
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	const hexdigits = "0123456789abcdef"
	out := make([]byte, n*2)
	for i, v := range b {
		out[i*2] = hexdigits[v>>4]
		out[i*2+1] = hexdigits[v&0x0f]
	}
	return string(out)
}
