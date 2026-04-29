// Package scanner probes a list of Google front-end IPs for TLS reachability
// and latency, then recommends the fastest one.
package scanner

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"sort"
	"sync"
	"time"

	"github.com/masterking32/mhrvpn-desktop/internal/config"
)

// CandidateIPs is the set of well-known Google frontend addresses we probe.
// These mirror the upstream Python project's list.
var CandidateIPs = []string{
	"216.239.32.120", "216.239.34.120", "216.239.36.120", "216.239.38.120",
	"142.250.80.142", "142.250.81.142", "142.250.179.142", "142.250.180.142",
	"142.250.181.142", "142.250.182.142", "142.250.183.142", "142.250.184.142",
	"142.250.185.142", "142.250.186.142", "142.250.187.142", "142.250.188.142",
	"142.250.189.142", "142.250.190.142", "142.250.191.142", "142.250.192.142",
	"142.250.193.142", "142.250.194.142", "142.250.195.142", "142.250.196.142",
	"142.250.197.142", "142.250.198.142", "142.250.199.142",
}

// Result is a single probe outcome.
type Result struct {
	IP        string        `json:"ip"`
	Latency   time.Duration `json:"latency"`
	OK        bool          `json:"ok"`
	Error     string        `json:"error,omitempty"`
}

// Scan probes all CandidateIPs concurrently with the given SNI. Returns
// results sorted by latency (failures last).
func Scan(ctx context.Context, sni string, perIPTimeout time.Duration, parallel int) []Result {
	if parallel <= 0 {
		parallel = 8
	}
	if perIPTimeout <= 0 {
		perIPTimeout = 4 * time.Second
	}

	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	results := make([]Result, len(CandidateIPs))

	for i, ip := range CandidateIPs {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, ip string) {
			defer wg.Done()
			defer func() { <-sem }()

			subCtx, cancel := context.WithTimeout(ctx, perIPTimeout)
			defer cancel()

			start := time.Now()
			err := probe(subCtx, ip, sni, perIPTimeout)
			elapsed := time.Since(start)

			r := Result{IP: ip, Latency: elapsed}
			if err != nil {
				r.OK = false
				r.Error = err.Error()
			} else {
				r.OK = true
			}
			results[idx] = r
		}(i, ip)
	}
	wg.Wait()

	sort.SliceStable(results, func(a, b int) bool {
		if results[a].OK != results[b].OK {
			return results[a].OK
		}
		return results[a].Latency < results[b].Latency
	})
	return results
}

func probe(ctx context.Context, ip, sni string, timeout time.Duration) error {
	d := &net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, "443"))
	if err != nil {
		return err
	}
	defer conn.Close()

	tlsConn := tls.Client(conn, &tls.Config{
		ServerName: sni,
		MinVersion: tls.VersionTLS12,
	})
	_ = tlsConn.SetDeadline(time.Now().Add(timeout))
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		return err
	}
	_ = tlsConn.Close()
	return nil
}

// RunCLI prints scan results to stdout in the same format as the upstream
// Python CLI, then exits with code 0 if at least one IP is reachable.
func RunCLI(ctx context.Context, cfg *config.Config) error {
	fmt.Printf("Scanning %d Google frontend IPs\n", len(CandidateIPs))
	fmt.Printf("  SNI: %s\n", cfg.FrontDomain)
	fmt.Printf("  Timeout: 4s per IP\n")
	fmt.Printf("  Concurrency: 8 parallel probes\n\n")

	results := Scan(ctx, cfg.FrontDomain, 4*time.Second, 8)

	fmt.Printf("%-20s %-12s %s\n", "IP", "LATENCY", "STATUS")
	fmt.Println("-------------------- ------------ -------------------------")

	reachable := 0
	for _, r := range results {
		if r.OK {
			reachable++
			fmt.Printf("%-20s %8dms   OK\n", r.IP, r.Latency.Milliseconds())
		} else {
			fmt.Printf("%-20s %12s   %s\n", r.IP, "timeout", "timeout")
		}
	}
	fmt.Printf("\nResult: %d / %d reachable\n", reachable, len(results))
	if reachable == 0 {
		return fmt.Errorf("no reachable IPs")
	}

	fmt.Println("\nTop 3 fastest IPs:")
	count := 0
	for _, r := range results {
		if !r.OK {
			continue
		}
		count++
		fmt.Printf("  %d. %s (%dms)\n", count, r.IP, r.Latency.Milliseconds())
		if count >= 3 {
			break
		}
	}

	for _, r := range results {
		if r.OK {
			fmt.Printf("\nRecommended: Set \"google_ip\": \"%s\" in config.json\n", r.IP)
			break
		}
	}
	return nil
}
