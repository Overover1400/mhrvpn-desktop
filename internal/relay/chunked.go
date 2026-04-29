package relay

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/masterking32/mhrvpn-desktop/internal/config"
)

// ChunkedDownloader fetches large files via parallel HTTP Range requests
// through the relay. It significantly improves throughput on big media
// because Apps Script invocations are rate-limited per request, not per byte.
type ChunkedDownloader struct {
	Client *Client
	Cfg    *config.Config
}

// ShouldChunk reports whether url's apparent extension qualifies for
// chunked download. The wildcard ".*" forces a probe on every GET.
func (d *ChunkedDownloader) ShouldChunk(url string) bool {
	if d.Cfg == nil {
		return false
	}
	exts := d.Cfg.ChunkedDownloadExtensions
	for _, e := range exts {
		if e == ".*" {
			return true
		}
		if hasExt(url, e) {
			return true
		}
	}
	return false
}

func hasExt(u, ext string) bool {
	// Strip query / fragment.
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	return strings.HasSuffix(strings.ToLower(u), strings.ToLower(ext))
}

// Probe issues a HEAD-like request via the relay to discover length and
// range support. Returns (length, supportsRange, error).
func (d *ChunkedDownloader) Probe(ctx context.Context, target string, hdr http.Header) (int64, bool, error) {
	h := hdr.Clone()
	if h == nil {
		h = http.Header{}
	}
	h.Set("Range", "bytes=0-0")
	resp, err := d.Client.Do(ctx, http.MethodGet, target, h, nil)
	if err != nil {
		return 0, false, err
	}
	defer resp.Body.Close()

	cr := resp.Header.Get("Content-Range")
	if cr == "" {
		return 0, false, nil
	}
	// Format: "bytes 0-0/12345"
	slash := strings.LastIndex(cr, "/")
	if slash < 0 {
		return 0, false, nil
	}
	total, err := strconv.ParseInt(strings.TrimSpace(cr[slash+1:]), 10, 64)
	if err != nil {
		return 0, false, nil
	}
	return total, true, nil
}

// Fetch downloads target in parallel chunks, writing the result to w.
func (d *ChunkedDownloader) Fetch(ctx context.Context, target string, hdr http.Header, w io.Writer) error {
	total, ok, err := d.Probe(ctx, target, hdr)
	if err != nil || !ok {
		// Fall back to single relay request.
		return d.fetchSingle(ctx, target, hdr, w)
	}
	if total < d.Cfg.ChunkedDownloadMinSize {
		return d.fetchSingle(ctx, target, hdr, w)
	}

	chunkSize := d.Cfg.ChunkedDownloadChunkSize
	maxChunks := int64(d.Cfg.ChunkedDownloadMaxChunks)
	if total/chunkSize+1 > maxChunks {
		// Auto-grow chunk size to stay within max chunk count.
		chunkSize = total/maxChunks + 1
	}

	parallel := d.Cfg.ChunkedDownloadMaxParallel
	if parallel <= 0 {
		parallel = 4
	}

	type chunk struct {
		idx        int64
		start, end int64
		data       []byte
		err        error
	}

	// Launch fetchers; collect in order with a buffered window.
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	results := make([]chunk, (total+chunkSize-1)/chunkSize)

	for i := int64(0); i < int64(len(results)); i++ {
		start := i * chunkSize
		end := start + chunkSize - 1
		if end >= total {
			end = total - 1
		}
		results[i] = chunk{idx: i, start: start, end: end}
	}

	for i := range results {
		wg.Add(1)
		sem <- struct{}{}
		go func(c *chunk) {
			defer wg.Done()
			defer func() { <-sem }()

			h := hdr.Clone()
			if h == nil {
				h = http.Header{}
			}
			h.Set("Range", fmt.Sprintf("bytes=%d-%d", c.start, c.end))
			resp, err := d.Client.Do(ctx, http.MethodGet, target, h, nil)
			if err != nil {
				c.err = err
				return
			}
			data, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err != nil {
				c.err = err
				return
			}
			c.data = data
		}(&results[i])
	}
	wg.Wait()

	for _, c := range results {
		if c.err != nil {
			return c.err
		}
		if _, err := w.Write(c.data); err != nil {
			return err
		}
	}
	return nil
}

func (d *ChunkedDownloader) fetchSingle(ctx context.Context, target string, hdr http.Header, w io.Writer) error {
	resp, err := d.Client.Do(ctx, http.MethodGet, target, hdr, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, err = io.Copy(w, resp.Body)
	return err
}
