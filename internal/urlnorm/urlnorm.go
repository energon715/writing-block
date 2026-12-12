package urlnorm

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/idna"
)

type Result struct {
	URL  string
	Host string
}

// IsBlockedIP reports whether ip is non-routable / private / loopback / link-local / multicast.
func IsBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

func Normalize(ctx context.Context, rawURL string) (*Result, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, fmt.Errorf("url is empty")
	}
	if strings.ContainsAny(rawURL, " \t\r\n") {
		return nil, fmt.Errorf("url contains whitespace")
	}

	// Reject explicit non-http(s) schemes without "://" such as javascript:, mailto:, data:
	if !strings.Contains(rawURL, "://") {
		if colonIdx := strings.IndexByte(rawURL, ':'); colonIdx > 0 {
			prefix := strings.ToLower(rawURL[:colonIdx])
			isScheme := true
			for i := 0; i < len(prefix); i++ {
				c := prefix[i]
				if !((c >= 'a' && c <= 'z') || (i > 0 && ((c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.'))) {
					isScheme = false
					break
				}
			}
			// If it looks like scheme:something and not host:port (where rest starts with digits)
			rest := rawURL[colonIdx+1:]
			isPort := len(rest) > 0 && rest[0] >= '0' && rest[0] <= '9'
			if isScheme && !isPort && !strings.HasPrefix(rawURL, "[") {
				return nil, fmt.Errorf("unsupported scheme: %s", prefix)
			}
		}
		rawURL = "https://" + rawURL
	}

	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse url error: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("unsupported scheme: %s", u.Scheme)
	}

	hostname := u.Hostname()
	if hostname == "" {
		return nil, fmt.Errorf("hostname is empty")
	}

	asciiHost, err := idna.Lookup.ToASCII(hostname)
	if err != nil {
		return nil, fmt.Errorf("host to ascii error: %w", err)
	}
	host := strings.ToLower(asciiHost)
	host = strings.TrimPrefix(host, "www.")

	iplist, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("dns lookup error: %w", err)
	}
	if len(iplist) == 0 {
		return nil, fmt.Errorf("no ip addresses found for host: %s", host)
	}

	for _, addr := range iplist {
		if IsBlockedIP(addr.IP) {
			return nil, fmt.Errorf("restricted address: %s", addr.IP)
		}
	}

	return &Result{
		URL:  scheme + "://" + host,
		Host: host,
	}, nil
}
