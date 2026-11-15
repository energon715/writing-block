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

func Normalize(ctx context.Context, rawURL string) (*Result, error) {

	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, fmt.Errorf("Url is empty")
	}
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse url error: %v", err)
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
		return nil, fmt.Errorf("host to ascii error: %v", err)
	}
	host := strings.ToLower(asciiHost)
	host = strings.TrimPrefix(host, "www.")

	iplist, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("lookup is error: %w", err)
	}
	if len(iplist) == 0 {
		return nil, fmt.Errorf("no ip addresses found for host: %s", host)
	}

	for _, addr := range iplist {
		ip := addr.IP
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			return nil, fmt.Errorf("restricted to address: %s", ip)
		}
	}

	return &Result{
		URL:  scheme + "://" + host,
		Host: host,
	}, nil
}
