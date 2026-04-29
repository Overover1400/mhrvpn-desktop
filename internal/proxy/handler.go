package proxy

import (
	"strings"

	"github.com/masterking32/mhrvpn-desktop/internal/config"
)

// RouteKind enumerates the four routing decisions.
type RouteKind int

const (
	RouteRelay      RouteKind = iota // MITM + relay through Apps Script
	RouteDirect                       // raw TCP tunnel
	RouteSNIRewrite                   // TCP tunnel with SNI rewritten to front_domain
	RouteBlock                        // 403 Forbidden
)

// Decision is the routing outcome for a host.
type Decision struct {
	Kind     RouteKind
	FrontIP  string // for SNI-rewrite path
	FrontSNI string
}

func (d Decision) String() string {
	switch d.Kind {
	case RouteRelay:
		return "relay"
	case RouteDirect:
		return "direct"
	case RouteSNIRewrite:
		return "sni-rewrite"
	case RouteBlock:
		return "block"
	default:
		return "unknown"
	}
}

// Router decides per-host routing based on config.
type Router struct {
	block       []hostMatcher
	bypass      []hostMatcher
	excludeFromDirectGoogle []hostMatcher
	youtubeViaRelay bool
	frontIP     string
	frontSNI    string
}

// NewRouter compiles host matchers from the config.
func NewRouter(cfg *config.Config) *Router {
	return &Router{
		block:                   compileMatchers(cfg.BlockHosts),
		bypass:                  compileMatchers(cfg.BypassHosts),
		excludeFromDirectGoogle: compileMatchers(cfg.DirectGoogleExclude),
		youtubeViaRelay:         cfg.YoutubeViaRelay,
		frontIP:                 cfg.GoogleIP,
		frontSNI:                cfg.FrontDomain,
	}
}

// Decide returns the route to use for host.
func (r *Router) Decide(host string) Decision {
	h := strings.ToLower(host)

	if matches(h, r.block) {
		return Decision{Kind: RouteBlock}
	}
	if matches(h, r.bypass) {
		return Decision{Kind: RouteDirect}
	}

	// Google services: by default we tunnel directly via SNI rewrite
	// (cheap, doesn't burn Apps Script quota). Some apps need MITM/relay
	// because they can't tolerate the front IP (e.g. Drive download URLs
	// that 403 from googleusercontent.com via the front).
	if isGoogleHost(h) && !matches(h, r.excludeFromDirectGoogle) {
		// YouTube special case: SafeSearch enforcement on the front IP
		// breaks playback unless explicitly relayed.
		if isYouTubeHost(h) {
			if r.youtubeViaRelay {
				return Decision{Kind: RouteRelay}
			}
		}
		return Decision{
			Kind:     RouteSNIRewrite,
			FrontIP:  r.frontIP,
			FrontSNI: r.frontSNI,
		}
	}

	return Decision{Kind: RouteRelay}
}

// --- host matching ---

type hostMatcher struct {
	exact  string
	suffix string // leading dot indicates suffix match
}

func compileMatchers(patterns []string) []hostMatcher {
	out := make([]hostMatcher, 0, len(patterns))
	for _, p := range patterns {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, ".") {
			out = append(out, hostMatcher{suffix: p})
		} else {
			out = append(out, hostMatcher{exact: p})
		}
	}
	return out
}

func matches(host string, ms []hostMatcher) bool {
	for _, m := range ms {
		if m.exact != "" && host == m.exact {
			return true
		}
		if m.suffix != "" && strings.HasSuffix(host, m.suffix) {
			return true
		}
		if m.suffix != "" && host == m.suffix[1:] {
			return true
		}
	}
	return false
}

// isGoogleHost reports whether h is a Google-owned domain we can front.
func isGoogleHost(h string) bool {
	googleDomains := []string{
		".google.com", ".gstatic.com", ".googleusercontent.com",
		".googleapis.com", ".youtube.com", ".ytimg.com",
		".googlevideo.com", ".ggpht.com", ".youtu.be",
		".doubleclick.net", ".googletagmanager.com",
		".android.com", ".chromium.org", ".chrome.com",
		".youtube-nocookie.com",
	}
	for _, d := range googleDomains {
		if strings.HasSuffix(h, d) || h == d[1:] {
			return true
		}
	}
	return false
}

func isYouTubeHost(h string) bool {
	for _, d := range []string{".youtube.com", "youtube.com", ".youtu.be", "youtu.be", ".youtube-nocookie.com"} {
		if h == strings.TrimPrefix(d, ".") || strings.HasSuffix(h, d) {
			return true
		}
	}
	return false
}
