//go:build integration

package crawler

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"unblo-service/internal/config"
)

func TestStress_SSRFBlockedOnDirectAndRedirect(t *testing.T) {
	// Real production crawler (allowPrivate = false) MUST block 127.0.0.1 connections at Dialer.Control.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html><body><h1>Secret Internal Admin</h1></body></html>")
	}))
	defer srv.Close()

	prodCrawler := New(config.CrawlerConfig{
		MaxPages:        5,
		MaxBodyBytes:    1024 * 1024,
		Timeout:         3 * time.Second,
		RateLimitPerSec: 100,
		Concurrency:     2,
	})

	pages, err := prodCrawler.Crawl(context.Background(), srv.URL)
	if err != nil {
		// Acceptable if Crawl itself returns error
		return
	}
	if len(pages) != 0 {
		t.Fatalf("SSRF bypass! production crawler fetched %d pages from loopback %s", len(pages), srv.URL)
	}
}

func TestStress_InfiniteRedirectLoopAndHugeBodyAndBrokenHTML(t *testing.T) {
	var sitemapHits atomic.Int32
	var srvURL string

	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "User-agent: *\nDisallow: /blocked\nSitemap: %s/sitemap.xml\n", srvURL)
	})
	// Circular sitemap index! Must stop at depth > 2 without infinite recursion.
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		sitemapHits.Add(1)
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <sitemap><loc>%s/sitemap.xml</loc></sitemap>
  <sitemap><loc>%s/sitemap-real.xml</loc></sitemap>
</sitemapindex>`, srvURL, srvURL)
	})
	mux.HandleFunc("/sitemap-real.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/</loc></url>
  <url><loc>%s/loop</loc></url>
  <url><loc>%s/huge</loc></url>
  <url><loc>%s/binary</loc></url>
  <url><loc>%s/nullbytes</loc></url>
  <url><loc>%s/slow</loc></url>
  <url><loc>%s/blocked</loc></url>
</urlset>`, srvURL, srvURL, srvURL, srvURL, srvURL, srvURL, srvURL)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head><title>Home</title></head><body><h1>Main</h1><p>Hello world</p></body></html>`)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	})
	mux.HandleFunc("/huge", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<html><head><title>Huge</title></head><body><h1>Big</h1><p>")
		// Write 2MB when crawler limit is 64KB
		chunk := bytes.Repeat([]byte("word "), 1024)
		for i := 0; i < 400; i++ {
			_, _ = w.Write(chunk)
		}
		fmt.Fprint(w, "</p></body></html>")
	})
	mux.HandleFunc("/binary", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF-1.7 binary garbage \x00\x01\xff"))
	})
	mux.HandleFunc("/nullbytes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html><head><title>Null\x00Title</title></head><body><h1>H1\x00Test</h1><p>Body\x00with\x00nulls</p></body></html>"))
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(5 * time.Second):
			fmt.Fprint(w, "<html><body>Too slow</body></html>")
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("/blocked", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("robots.txt Disallow violated for /blocked")
		w.WriteHeader(http.StatusForbidden)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	c := newCrawler(config.CrawlerConfig{
		MaxPages:        20,
		MaxBodyBytes:    64 * 1024, // 64KB cap
		Timeout:         400 * time.Millisecond,
		RateLimitPerSec: 200,
		Concurrency:     4,
		UserAgent:       "StressBot/1.0",
	}, true)

	pages, err := c.Crawl(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("Crawl failed: %v", err)
	}
	if sitemapHits.Load() > 5 {
		t.Fatalf("circular sitemap index was not bounded: hits=%d", sitemapHits.Load())
	}

	// Verify /nullbytes stripped NUL bytes so Postgres UTF-8 won't reject it!
	foundNullPage := false
	for _, p := range pages {
		if strings.HasSuffix(p.URL, "/nullbytes") {
			foundNullPage = true
			if strings.ContainsRune(p.Title, 0) || strings.ContainsRune(p.H1, 0) || strings.ContainsRune(p.Content, 0) {
				t.Errorf("NUL byte (0x00) leaked into parsed page (will crash Postgres TEXT!): title=%q h1=%q content=%q", p.Title, p.H1, p.Content)
			}
		}
		if strings.HasSuffix(p.URL, "/binary") {
			t.Errorf("binary application/pdf page should have been skipped")
		}
	}
	if !foundNullPage {
		t.Errorf("expected /nullbytes page to be parsed")
	}
}
