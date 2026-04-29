//go:build windows

package certinstall

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type winInstaller struct{}

func newPlatformInstaller() (Installer, error) {
	return &winInstaller{}, nil
}

// InstallOSCert imports the cert into HKCU Root store. No admin needed
// for current-user-only install, which is exactly what we want.
func (winInstaller) InstallOSCert(certPath string) error {
	cmd := exec.Command("certutil", "-user", "-addstore", "-f", "Root", certPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("certutil add: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// IsOSTrusted checks whether a cert with the same SHA1 thumbprint is
// already present in the user's Root store.
func (winInstaller) IsOSTrusted(certPath string) (bool, error) {
	thumb, err := certThumbprint(certPath)
	if err != nil {
		return false, err
	}
	cmd := exec.Command("certutil", "-user", "-store", "Root")
	out, _ := cmd.CombinedOutput()
	return strings.Contains(strings.ToLower(string(out)), strings.ToLower(thumb)), nil
}

func (winInstaller) UninstallOSCert(certPath string) error {
	thumb, err := certThumbprint(certPath)
	if err != nil {
		return err
	}
	cmd := exec.Command("certutil", "-user", "-delstore", "Root", thumb)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("certutil del: %w (%s)", err, string(out))
	}
	return nil
}

// certThumbprint returns the SHA-1 fingerprint of the DER content from
// a PEM-encoded cert file.
func certThumbprint(path string) (string, error) {
	pemBytes, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	der, err := pemDecodeFirstCert(pemBytes)
	if err != nil {
		return "", err
	}
	h := sha1.Sum(der)
	return hex.EncodeToString(h[:]), nil
}

func pemDecodeFirstCert(pemBytes []byte) ([]byte, error) {
	idx := strings.Index(string(pemBytes), "-----BEGIN CERTIFICATE-----")
	if idx < 0 {
		return nil, errors.New("no CERTIFICATE block found")
	}
	end := strings.Index(string(pemBytes[idx:]), "-----END CERTIFICATE-----")
	if end < 0 {
		return nil, errors.New("no CERTIFICATE end marker")
	}
	body := string(pemBytes[idx+len("-----BEGIN CERTIFICATE-----") : idx+end])
	body = strings.ReplaceAll(body, "\n", "")
	body = strings.ReplaceAll(body, "\r", "")
	body = strings.ReplaceAll(body, " ", "")
	return base64DecodeStrict(body)
}
