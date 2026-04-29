package relay

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"errors"
	"io"
	"strings"
)

// Decode returns body decompressed according to encoding.
// Supports gzip and deflate via stdlib. brotli/zstd are stubbed and return
// the body unchanged (they require external libs we keep optional).
func Decode(body []byte, encoding string) ([]byte, error) {
	enc := strings.ToLower(strings.TrimSpace(encoding))
	if enc == "" || enc == "identity" {
		return body, nil
	}
	switch enc {
	case "gzip":
		gr, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		defer gr.Close()
		return io.ReadAll(gr)
	case "deflate":
		fr := flate.NewReader(bytes.NewReader(body))
		defer fr.Close()
		return io.ReadAll(fr)
	case "br", "zstd":
		// Optional - require a third-party module to enable. We keep them
		// here for clarity but pass through. Most servers won't send these
		// to a client that didn't advertise them in Accept-Encoding.
		return body, nil
	default:
		return nil, errors.New("unsupported content encoding: " + enc)
	}
}
