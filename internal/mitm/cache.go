package mitm

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"net"
	"sync"
	"time"
)

const (
	leafKeyBits = 2048
	leafTTL     = 24 * 30 * time.Hour // 30 days
)

// LeafCache mints and caches per-host TLS certs signed by the root CA.
type LeafCache struct {
	ca     *CA
	mu     sync.RWMutex
	certs  map[string]*tls.Certificate
	leafKey *rsa.PrivateKey
}

// NewLeafCache returns an empty cache backed by ca.
func NewLeafCache(ca *CA) (*LeafCache, error) {
	if ca == nil {
		return nil, errors.New("nil CA")
	}
	// Reuse a single leaf RSA key for speed; signing is what matters for trust.
	key, err := rsa.GenerateKey(rand.Reader, leafKeyBits)
	if err != nil {
		return nil, err
	}
	return &LeafCache{
		ca:      ca,
		certs:   make(map[string]*tls.Certificate),
		leafKey: key,
	}, nil
}

// Get returns a tls.Certificate valid for serverName. If serverName is an
// IP address, a SAN with that IP is included.
func (lc *LeafCache) Get(serverName string) (*tls.Certificate, error) {
	if serverName == "" {
		return nil, errors.New("empty serverName")
	}
	key := normalize(serverName)

	lc.mu.RLock()
	if c, ok := lc.certs[key]; ok {
		lc.mu.RUnlock()
		return c, nil
	}
	lc.mu.RUnlock()

	lc.mu.Lock()
	defer lc.mu.Unlock()
	if c, ok := lc.certs[key]; ok {
		return c, nil
	}

	cert, err := lc.mint(serverName)
	if err != nil {
		return nil, err
	}
	lc.certs[key] = cert
	return cert, nil
}

func (lc *LeafCache) mint(serverName string) (*tls.Certificate, error) {
	serial, err := randomSerial()
	if err != nil {
		return nil, err
	}
	now := time.Now()

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName: serverName,
		},
		NotBefore:   now.Add(-1 * time.Hour),
		NotAfter:    now.Add(leafTTL),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	if ip := net.ParseIP(serverName); ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	} else {
		tmpl.DNSNames = []string{serverName}
		// Also add the wildcard parent for *.example.com style hosts.
		if parent := wildcardParent(serverName); parent != "" {
			tmpl.DNSNames = append(tmpl.DNSNames, parent)
		}
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, lc.ca.Cert, &lc.leafKey.PublicKey, lc.ca.Key)
	if err != nil {
		return nil, err
	}

	return &tls.Certificate{
		Certificate: [][]byte{der, lc.ca.Cert.Raw},
		PrivateKey:  lc.leafKey,
	}, nil
}

func normalize(s string) string {
	// Lowercase. We do not strip ports; callers should pass hostname only.
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 32
		}
		b[i] = c
	}
	return string(b)
}

func wildcardParent(host string) string {
	// foo.bar.example.com -> *.bar.example.com
	for i := 0; i < len(host); i++ {
		if host[i] == '.' && i+1 < len(host) {
			return "*." + host[i+1:]
		}
	}
	return ""
}
