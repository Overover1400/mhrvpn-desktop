//go:build darwin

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

type macInstaller struct{}

func newPlatformInstaller() (Installer, error) {
	return &macInstaller{}, nil
}

// InstallOSCert adds the cert to the user's login keychain and marks it as
// trusted for SSL. Per-user install needs no admin.
//
// `security add-trusted-cert -d -r trustRoot -k <keychain> <cert>` requires
// admin to write to System keychain. We use the user's login keychain plus
// a per-user trust setting which works without elevation on modern macOS.
func (macInstaller) InstallOSCert(certPath string) error {
	keychain, err := loginKeychain()
	if err != nil {
		return err
	}

	// Add to keychain (idempotent: ignore "already exists" errors).
	addCmd := exec.Command("security", "add-certificates", "-k", keychain, certPath)
	if out, err := addCmd.CombinedOutput(); err != nil {
		s := strings.ToLower(string(out))
		if !strings.Contains(s, "already") {
			return fmt.Errorf("add-certificates: %w (%s)", err, string(out))
		}
	}

	// Mark trusted for SSL in user trust settings (no -d => user domain).
	trustCmd := exec.Command("security", "add-trusted-cert", "-r", "trustRoot",
		"-p", "ssl", "-k", keychain, certPath)
	if out, err := trustCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("add-trusted-cert: %w (%s)", err, string(out))
	}
	return nil
}

func (macInstaller) IsOSTrusted(certPath string) (bool, error) {
	thumb, err := certThumbprint(certPath)
	if err != nil {
		return false, err
	}
	keychain, err := loginKeychain()
	if err != nil {
		return false, err
	}
	cmd := exec.Command("security", "find-certificate", "-Z", "-a", keychain)
	out, _ := cmd.CombinedOutput()
	return strings.Contains(strings.ToLower(string(out)), strings.ToLower(thumb)), nil
}

func (macInstaller) UninstallOSCert(certPath string) error {
	cmd := exec.Command("security", "remove-trusted-cert", certPath)
	out, _ := cmd.CombinedOutput()
	if strings.Contains(string(out), "not in trust list") {
		return nil
	}
	delCmd := exec.Command("security", "delete-certificate", "-c",
		"MasterHttpRelayVPN Local CA")
	_, _ = delCmd.CombinedOutput()
	return nil
}

func loginKeychain() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return home + "/Library/Keychains/login.keychain-db", nil
}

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
