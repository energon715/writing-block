package crawler

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"unblo-service/internal/config"
	"unblo-service/internal/urlnorm"

	"github.com/temoto/robotstxt"
	"golang.org/x/time/rate"
)

type Crawler struct {
	cfg          config.CrawlerConfig
	client       *http.Client
	allowPrivate bool
}

func New(cfg config.CrawlerConfig) *Crawler {
	return newCrawler(cfg, false)
}

func newCrawler(cfg config.CrawlerConfig, allowPrivate bool) *Crawler {
	if cfg.MaxPages <= 0 {
		cfg.MaxPages = 30
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = 5 * 1024 * 1024
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.RateLimitPerSec <= 0 {
		cfg.RateLimitPerSec = 2
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 3
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "WritingBlockBot/1.0"
	}

	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	if !allowPrivate {
		dialer.Control = func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil {
				return fmt.Errorf("invalid resolved ip: %s", host)
			}
			if urlnorm.IsBlockedIP(ip) {
				return fmt.Errorf("ssrf blocked connection to %s", ip.String())
			}
			return nil
		}
	}

	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		MaxIdleConns:          20,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   cfg.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("stopped after 5 redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("redirect to disallowed scheme: %s", req.URL.Scheme)
			}
			return nil
		},
	}

	return &Crawler{
		cfg:          cfg,
		client:       client,
		allowPrivate: allowPrivate,
	}
}

type xmlURLSet struct {
	URLs []struct {
		Loc string `xml:"loc"`
	} `xml:"url"`
}

type xmlSitemapIndex struct {
	Sitemaps []struct {
		Loc string `xml:"loc"`
	} `xml:"sitemap"`
}

// Crawl fetches robots.txt, discovers pages via sitemap.xml and homepage links,
// and parses up to cfg.MaxPages HTML pages politely.
func (c *Crawler) Crawl(ctx context.Context, baseURL string) ([]ParsedPage, error) {
	return c.CrawlWithLimit(ctx, baseURL, 0)
}

// CrawlWithLimit runs Crawl while optionally overriding MaxPages for a single
// request (values <= 0 or larger than the configured default use cfg.MaxPages).
func (c *Crawler) CrawlWithLimit(ctx context.Context, baseURL string, maxPages int) ([]ParsedPage, error) {
	if maxPages > 0 && maxPages < c.cfg.MaxPages {
		cp := *c
		cp.cfg.MaxPages = maxPages
		return cp.crawl(ctx, baseURL)
	}
	return c.crawl(ctx, baseURL)
}

func (c *Crawler) crawl(ctx context.Context, baseURL string) ([]ParsedPage, error) {
	parsedBase, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base url: %w", err)
	}
	baseHost := normalizeHost(parsedBase.Hostname())
	limiter := rate.NewLimiter(rate.Limit(c.cfg.RateLimitPerSec), 1)

	robots, sitemapURLs := c.fetchRobots(ctx, parsedBase, limiter)
	allowed := func(rawURL string) bool {
		if robots == nil {
			return true
		}
		u, err := url.Parse(rawURL)
		if err != nil {
			return false
		}
		return robots.TestAgent(u.RequestURI(), c.cfg.UserAgent)
	}

	// Collect candidate URLs starting with homepage + sitemaps.
	queue := make([]string, 0, c.cfg.MaxPages)
	seen := make(map[string]struct{})
	addCandidate := func(raw string) {
		if len(queue) >= c.cfg.MaxPages {
			return
		}
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return
		}
		if normalizeHost(u.Hostname()) != baseHost {
			return
		}
		u.Fragment = ""
		if u.Path == "" {
			u.Path = "/"
		}
		if isSkippedAsset(u.Path) {
			return
		}
		clean := u.String()
		if _, ok := seen[clean]; ok {
			return
		}
		if !allowed(clean) {
			return
		}
		seen[clean] = struct{}{}
		queue = append(queue, clean)
	}

	// Always include homepage first.
	addCandidate(baseURL)

	if len(sitemapURLs) == 0 {
		root := parsedBase.Scheme + "://" + parsedBase.Host
		sitemapURLs = []string{root + "/sitemap.xml"}
	}
	for _, sm := range sitemapURLs {
		if len(queue) >= c.cfg.MaxPages {
			break
		}
		urls := c.fetchSitemap(ctx, sm, limiter, 0)
		for _, u := range urls {
			addCandidate(u)
		}
	}

	var (
		mu      sync.Mutex
		results []ParsedPage
	)

	// Fetch homepage first so if sitemap is missing/small we can enqueue homepage links.
	if len(queue) > 0 {
		homeURL := queue[0]
		page, err := c.fetchPage(ctx, homeURL, limiter)
		if err != nil {
			slog.Warn("failed to fetch homepage", "url", homeURL, "error", err)
		} else if page != nil {
			results = append(results, *page)
			for _, link := range page.Links {
				addCandidate(link)
			}
		}
	}

	remaining := queue
	if len(remaining) > 0 {
		remaining = remaining[1:]
	}

	if len(remaining) == 0 {
		return results, nil
	}

	sem := make(chan struct{}, c.cfg.Concurrency)
	var wg sync.WaitGroup

	for _, targetURL := range remaining {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(u string) {
			defer wg.Done()
			defer func() { <-sem }()

			page, err := c.fetchPage(ctx, u, limiter)
			if err != nil {
				slog.Debug("crawler page fetch skipped", "url", u, "error", err)
				return
			}
			if page == nil {
				return
			}
			mu.Lock()
			results = append(results, *page)
			mu.Unlock()
		}(targetURL)
	}

	wg.Wait()
	return results, nil
}

func (c *Crawler) fetchRobots(ctx context.Context, base *url.URL, limiter *rate.Limiter) (*robotstxt.RobotsData, []string) {
	robotsURL := fmt.Sprintf("%s://%s/robots.txt", base.Scheme, base.Host)
	body, status, _, err := c.doGet(ctx, robotsURL, limiter)
	if err != nil || status >= 400 {
		return nil, nil
	}
	data, err := robotstxt.FromBytes(body)
	if err != nil {
		return nil, nil
	}
	return data, data.Sitemaps
}

func (c *Crawler) fetchSitemap(ctx context.Context, sitemapURL string, limiter *rate.Limiter, depth int) []string {
	if depth > 2 {
		return nil
	}
	body, status, _, err := c.doGet(ctx, sitemapURL, limiter)
	if err != nil || status >= 400 {
		return nil
	}

	// Try sitemap index first.
	var idx xmlSitemapIndex
	if err := xml.Unmarshal(body, &idx); err == nil && len(idx.Sitemaps) > 0 {
		var out []string
		for _, sm := range idx.Sitemaps {
			if len(out) >= c.cfg.MaxPages*2 {
				break
			}
			out = append(out, c.fetchSitemap(ctx, strings.TrimSpace(sm.Loc), limiter, depth+1)...)
		}
		return out
	}

	var urlSet xmlURLSet
	if err := xml.Unmarshal(body, &urlSet); err == nil && len(urlSet.URLs) > 0 {
		out := make([]string, 0, len(urlSet.URLs))
		for _, u := range urlSet.URLs {
			if loc := strings.TrimSpace(u.Loc); loc != "" {
				out = append(out, loc)
			}
		}
		return out
	}

	return nil
}

func (c *Crawler) fetchPage(ctx context.Context, targetURL string, limiter *rate.Limiter) (*ParsedPage, error) {
	body, status, contentType, err := c.doGet(ctx, targetURL, limiter)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("http status %d", status)
	}
	if contentType != "" && !strings.Contains(strings.ToLower(contentType), "text/html") && !strings.Contains(strings.ToLower(contentType), "application/xhtml") {
		return nil, nil
	}

	page, err := ParseHTML(targetURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	page.StatusCode = status
	return page, nil
}

func (c *Crawler) doGet(ctx context.Context, targetURL string, limiter *rate.Limiter) ([]byte, int, string, error) {
	if err := limiter.Wait(ctx); err != nil {
		return nil, 0, "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, "", err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, 0, "", err
	}
	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, c.cfg.MaxBodyBytes)
	body, err := io.ReadAll(limited)
	if err != nil {
		return nil, resp.StatusCode, resp.Header.Get("Content-Type"), err
	}

	return body, resp.StatusCode, resp.Header.Get("Content-Type"), nil
}
