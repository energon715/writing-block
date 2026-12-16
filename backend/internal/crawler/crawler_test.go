package crawler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"unblo-service/internal/config"
)

func TestParseHTMLFixture(t *testing.T) {
	f, err := os.Open("../../testdata/sample_page.html")
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer f.Close()

	page, err := ParseHTML("https://smile-dent.ru/", f)
	if err != nil {
		t.Fatalf("ParseHTML error: %v", err)
	}

	if page.Title != "Стоматология Смайл-Дент — Имплантация зубов в Москве" {
		t.Errorf("unexpected title: %q", page.Title)
	}
	if page.H1 != "Имплантация зубов под ключ" {
		t.Errorf("unexpected h1: %q", page.H1)
	}
	if !strings.Contains(page.Description, "Гарантия 10 лет") {
		t.Errorf("unexpected description: %q", page.Description)
	}
	if strings.Contains(page.Content, "should not appear") {
		t.Errorf("script text leaked into content: %q", page.Content)
	}
	if !strings.Contains(page.Content, "Straumann и Osstem") {
		t.Errorf("main content missing: %q", page.Content)
	}
	for _, link := range page.Links {
		if strings.Contains(link, "external.example.org") {
			t.Errorf("external link should not be included: %q", link)
		}
	}
}

func TestCrawlerRespectsRobotsAndSitemap(t *testing.T) {
	var srvURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "User-agent: *\nDisallow: /admin\nSitemap: %s/sitemap.xml\n", srvURL)
	})
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/</loc></url>
  <url><loc>%s/services</loc></url>
  <url><loc>%s/admin</loc></url>
</urlset>`, srvURL, srvURL, srvURL)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><head><title>Главная</title></head><body><h1>Главная клиники</h1><a href="/about">О нас</a></body></html>`)
	})
	mux.HandleFunc("/services", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><head><title>Услуги</title></head><body><h1>Наши услуги</h1><p>Имплантация и лечение.</p></body></html>`)
	})
	mux.HandleFunc("/about", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<html><head><title>О нас</title></head><body><h1>О клинике</h1><p>Работаем с 2015 года.</p></body></html>`)
	})
	mux.HandleFunc("/admin", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("crawler should not request disallowed /admin")
		w.WriteHeader(http.StatusForbidden)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	c := newCrawler(config.CrawlerConfig{
		MaxPages:        10,
		MaxBodyBytes:    1024 * 1024,
		Timeout:         5 * time.Second,
		RateLimitPerSec: 100,
		Concurrency:     2,
		UserAgent:       "TestBot/1.0",
	}, true)

	pages, err := c.Crawl(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("Crawl failed: %v", err)
	}
	if len(pages) != 3 {
		t.Fatalf("expected 3 pages (home, services, about), got %d", len(pages))
	}
}
