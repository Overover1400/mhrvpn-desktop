package proxy

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"time"
)

// tunnelRaw forwards bytes between the client and the upstream. For
// RouteSNIRewrite, the upstream is the configured Google front IP and the
// first ClientHello is rewritten to use FrontSNI.
func (s *Server) tunnelRaw(ctx context.Context, conn net.Conn, br *bufio.Reader, host, port string, decision Decision) {
	d := &net.Dialer{Timeout: time.Duration(s.cfg.TCPConnectTimeout) * time.Second}

	var dialAddr string
	if decision.Kind == RouteSNIRewrite {
		dialAddr = net.JoinHostPort(decision.FrontIP, port)
	} else {
		dialAddr = net.JoinHostPort(host, port)
	}

	upstream, err := d.DialContext(ctx, "tcp", dialAddr)
	if err != nil {
		s.logger.Debug("dial upstream failed", "addr", dialAddr, "err", err)
		return
	}
	defer upstream.Close()

	// Anything already in the bufio.Reader (rare for CONNECT but possible).
	pre := bufferedBytes(br)

	if decision.Kind == RouteSNIRewrite {
		// Read the first client hello so we can rewrite SNI.
		// We need to peek enough bytes to find/replace the SNI extension
		// in-place. If rewriting fails, fall back to a passthrough that
		// still goes to the front IP (the real SNI may match the front
		// already, which is fine).
		first, err := readClientHello(conn, pre, 4096)
		if err == nil {
			rewritten, ok := rewriteSNI(first, decision.FrontSNI)
			if ok {
				if _, werr := upstream.Write(rewritten); werr != nil {
					return
				}
				pipe(conn, upstream)
				return
			}
		}
		if len(pre) > 0 {
			if _, werr := upstream.Write(pre); werr != nil {
				return
			}
		}
		pipe(conn, upstream)
		return
	}

	// RouteDirect
	if len(pre) > 0 {
		if _, err := upstream.Write(pre); err != nil {
			return
		}
	}
	pipe(conn, upstream)
}

// readClientHello reads up to maxBytes from c (after consuming pre) so we
// can rewrite the SNI in-place. It returns the bytes read INCLUDING pre.
func readClientHello(c net.Conn, pre []byte, maxBytes int) ([]byte, error) {
	if maxBytes <= 0 {
		return pre, nil
	}
	buf := make([]byte, maxBytes)
	n := copy(buf, pre)

	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer c.SetReadDeadline(time.Time{})

	for n < maxBytes {
		k, err := c.Read(buf[n:])
		if k > 0 {
			n += k
			// TLS record header at byte 0..4 lets us know expected length.
			if n >= 5 && buf[0] == 0x16 {
				recLen := int(buf[3])<<8 | int(buf[4])
				if n >= 5+recLen {
					return buf[:n], nil
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) || n > 0 {
				break
			}
			return nil, err
		}
	}
	return buf[:n], nil
}

// rewriteSNI parses a TLS ClientHello and replaces the server_name
// extension's hostname with newName. Returns the new buffer and true if
// rewrite succeeded.
//
// Layout (RFC 5246 + RFC 6066):
//   record:  type(1) ver(2) len(2) handshake(...)
//   handshake: type(1) len(3) version(2) random(32) sid_len(1) sid(...)
//              cipher_len(2) ciphers(...) comp_len(1) comps(...) ext_len(2) exts(...)
//   server_name extension: type(2)=0x0000 len(2) list_len(2) entry: name_type(1)=0 name_len(2) name(...)
func rewriteSNI(buf []byte, newName string) ([]byte, bool) {
	if len(buf) < 5+4+34 || buf[0] != 0x16 { // not a TLS handshake record
		return buf, false
	}
	if buf[5] != 0x01 { // not ClientHello
		return buf, false
	}

	pos := 5 + 4 + 2 + 32 // skip record, hs hdr, version, random
	if pos >= len(buf) {
		return buf, false
	}

	// Session ID
	sidLen := int(buf[pos])
	pos += 1 + sidLen
	if pos+2 > len(buf) {
		return buf, false
	}

	// Cipher suites
	cipherLen := int(buf[pos])<<8 | int(buf[pos+1])
	pos += 2 + cipherLen
	if pos+1 > len(buf) {
		return buf, false
	}

	// Compression methods
	compLen := int(buf[pos])
	pos += 1 + compLen
	if pos+2 > len(buf) {
		return buf, false
	}

	// Extensions
	extTotal := int(buf[pos])<<8 | int(buf[pos+1])
	pos += 2
	end := pos + extTotal
	if end > len(buf) {
		return buf, false
	}

	for pos+4 <= end {
		extType := int(buf[pos])<<8 | int(buf[pos+1])
		extLen := int(buf[pos+2])<<8 | int(buf[pos+3])
		extStart := pos + 4
		extEnd := extStart + extLen

		if extType == 0x0000 { // server_name
			if extStart+5 > extEnd {
				return buf, false
			}
			// list_len(2) name_type(1)=0 name_len(2) name(...)
			listLen := int(buf[extStart])<<8 | int(buf[extStart+1])
			if extStart+2+listLen > extEnd {
				return buf, false
			}
			nameType := buf[extStart+2]
			if nameType != 0x00 {
				return buf, false
			}
			nameLen := int(buf[extStart+3])<<8 | int(buf[extStart+4])
			if extStart+5+nameLen > extEnd {
				return buf, false
			}
			nb := []byte(newName)
			if len(nb) == nameLen {
				// Same length: in-place rewrite.
				copy(buf[extStart+5:extStart+5+nameLen], nb)
				return buf, true
			}
			// Different length: rebuild the buffer with adjusted length fields.
			return rebuildWithSNI(buf, pos, extStart, extEnd, nb)
		}

		pos = extEnd
	}
	return buf, false
}

// rebuildWithSNI reassembles the TLS record after substituting a different
// length SNI. It updates record length, handshake length, ext list length,
// individual extension length, and SNI length fields accordingly.
func rebuildWithSNI(buf []byte, extPos, extStart, extEnd int, newName []byte) ([]byte, bool) {
	oldNameLen := int(buf[extStart+3])<<8 | int(buf[extStart+4])
	delta := len(newName) - oldNameLen
	if delta == 0 {
		return buf, true
	}

	// Build the new server_name extension body.
	newExt := make([]byte, 5+len(newName))
	listLen := 3 + len(newName)
	newExt[0] = byte(listLen >> 8)
	newExt[1] = byte(listLen)
	newExt[2] = 0x00 // name_type host_name
	newExt[3] = byte(len(newName) >> 8)
	newExt[4] = byte(len(newName))
	copy(newExt[5:], newName)

	out := make([]byte, 0, len(buf)+delta)
	out = append(out, buf[:extPos]...)             // up to extension header
	// extension type
	out = append(out, 0x00, 0x00)
	// new extension length
	newExtLen := len(newExt)
	out = append(out, byte(newExtLen>>8), byte(newExtLen))
	out = append(out, newExt...)
	out = append(out, buf[extEnd:]...)

	// Patch record length (offset 3..5)
	recLen := len(out) - 5
	out[3] = byte(recLen >> 8)
	out[4] = byte(recLen)

	// Patch handshake length (offset 6..9, 24-bit)
	hsLen := recLen - 4
	out[6] = byte(hsLen >> 16)
	out[7] = byte(hsLen >> 8)
	out[8] = byte(hsLen)

	// Patch ext_total at original ext-list start. We need to recompute it.
	// Find the ext_total location: handshake(...) ext_len(2) exts(...).
	// We need to walk past version/random/sid/ciphers/comps to it.
	pos := 5 + 4 + 2 + 32
	if pos >= len(out) {
		return buf, false
	}
	sidLen := int(out[pos])
	pos += 1 + sidLen
	if pos+2 > len(out) {
		return buf, false
	}
	cipherLen := int(out[pos])<<8 | int(out[pos+1])
	pos += 2 + cipherLen
	if pos+1 > len(out) {
		return buf, false
	}
	compLen := int(out[pos])
	pos += 1 + compLen
	if pos+2 > len(out) {
		return buf, false
	}
	extTotal := (len(out) - pos - 2)
	out[pos] = byte(extTotal >> 8)
	out[pos+1] = byte(extTotal)

	return out, true
}
