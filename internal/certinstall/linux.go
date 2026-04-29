//go:build linux

package certinstall

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type linuxInstaller struct{}

func newPlatformInstaller() (Installer, error) {
	return &linuxInstaller{}, nil
}

// InstallOSCert installs into the system trust store. This requires sudo.
// Detects Debian/Ubuntu (update-ca-certificates) vs RHEL/Fedora (update-ca-trust)
// vs Arch (trust anchor).
func (linuxInstaller) InstallOSCert(certPath string) error {
	switch detectFamily() {
	case "debian":
		dest := "/usr/local/share/ca-certificates/MasterHttpRelayVPN.crt"
		if err := sudoCopy(certPath, dest); err != nil {
			return err
		}
		return sudoRun("update-ca-certificates")
	case "rhel":
		dest := "/etc/pki/ca-trust/source/anchors/MasterHttpRelayVPN.crt"
		if err := sudoCopy(certPath, dest); err != nil {
			return err
		}
		return sudoRun("update-ca-trust", "extract")
	case "arch":
		return sudoRun("trust", "anchor", "--store", certPath)
	default:
		return errors.New("unsupported Linux distribution; install ca.crt manually")
	}
}

func (linuxInstaller) IsOSTrusted(certPath string) (bool, error) {
	thumb, err := certThumbprint(certPath)
	if err != nil {
		return false, err
	}
	// Search common locations.
	for _, path := range []string{
		"/etc/ssl/certs/ca-certificates.crt",
		"/etc/pki/tls/certs/ca-bundle.crt",
		"/etc/ssl/cert.pem",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		// Walk certificates and compute thumbprints.
		for _, b := range allCertDERs(data) {
			h := sha1.Sum(b)
			if strings.EqualFold(hex.EncodeToString(h[:]), thumb) {
				return true, nil
			}
		}
	}
	return false, nil
}

func (linuxInstaller) UninstallOSCert(certPath string) error {
	switch detectFamily() {
	case "debian":
		_ = sudoRun("rm", "-f", "/usr/local/share/ca-certificates/MasterHttpRelayVPN.crt")
		return sudoRun("update-ca-certificates", "--fresh")
	case "rhel":
		_ = sudoRun("rm", "-f", "/etc/pki/ca-trust/source/anchors/MasterHttpRelayVPN.crt")
		return sudoRun("update-ca-trust", "extract")
	}
	return nil
}

func detectFamily() string {
	if _, err := os.Stat("/etc/debian_version"); err == nil {
		return "debian"
	}
	if _, err := os.Stat("/etc/redhat-release"); err == nil {
		return "rhel"
	}
	if _, err := os.Stat("/etc/arch-release"); err == nil {
		return "arch"
	}
	// Check os-release.
	if data, err := os.ReadFile("/etc/os-release"); err == nil {
		s := strings.ToLower(string(data))
		switch {
		case strings.Contains(s, "ubuntu") || strings.Contains(s, "debian"):
			return "debian"
		case strings.Contains(s, "fedora") || strings.Contains(s, "rhel") || strings.Contains(s, "centos"):
			return "rhel"
		case strings.Contains(s, "arch"):
			return "arch"
		}
	}
	return "unknown"
}

func sudoCopy(src, dst string) error {
	abs, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	return sudoRun("install", "-m", "0644", abs, dst)
}

func sudoRun(args ...string) error {
	if len(args) == 0 {
		return errors.New("empty command")
	}
	cmd := exec.Command("sudo", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sudo %s: %w", strings.Join(args, " "), err)
	}
	return nil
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
	all := allCertDERs(pemBytes)
	if len(all) == 0 {
		return nil, errors.New("no CERTIFICATE block found")
	}
	return all[0], nil
}

func allCertDERs(pemBytes []byte) [][]byte {
	var out [][]byte
	rest := string(pemBytes)
	for {
		idx := strings.Index(rest, "-----BEGIN CERTIFICATE-----")
		if idx < 0 {
			break
		}
		end := strings.Index(rest[idx:], "-----END CERTIFICATE-----")
		if end < 0 {
			break
		}
		body := rest[idx+len("-----BEGIN CERTIFICATE-----") : idx+end]
		body = strings.ReplaceAll(body, "\n", "")
		body = strings.ReplaceAll(body, "\r", "")
		body = strings.ReplaceAll(body, " ", "")
		der, err := base64DecodeStrict(body)
		if err == nil {
			out = append(out, der)
		}
		rest = rest[idx+end+len("-----END CERTIFICATE-----"):]
	}
	return out
}
