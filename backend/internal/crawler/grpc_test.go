package crawler

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"unblo-service/internal/config"
	crawlerv1 "unblo-service/internal/gen/crawler/v1"
	"unblo-service/internal/grpckit"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCrawlerGRPC_EndToEndAndAuth(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			_, _ = w.Write([]byte("User-agent: *\nAllow: /\n"))
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><head><title>Home Title</title><meta name="description" content="Home desc"></head><body><h1>Main H1</h1><p>Hello world content</p><a href="/about">About</a></body></html>`))
		case "/about":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><head><title>About</title></head><body><h1>About H1</h1><p>About body</p></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer site.Close()

	const token = "crawler-secret"
	srv, _ := grpckit.NewServer(ServiceName, token)
	c := newCrawler(config.CrawlerConfig{MaxPages: 5, RateLimitPerSec: 100, Concurrency: 2, Timeout: 5 * time.Second}, true)
	crawlerv1.RegisterCrawlerServiceServer(srv, NewGRPCServer(c))

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	client, err := NewGRPCClient(lis.Addr().String(), token, 5, 10*time.Second, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	// Health check succeeds.
	if err := grpckit.CheckHealth(context.Background(), client.Conn(), ServiceName); err != nil {
		t.Fatalf("health check failed: %v", err)
	}

	// Crawl succeeds and preserves parsed fields.
	ctx := grpckit.WithRequestID(context.Background(), "job-7-crawling")
	pages, err := client.Crawl(ctx, site.URL)
	if err != nil {
		t.Fatalf("crawl failed: %v", err)
	}
	if len(pages) != 2 {
		t.Fatalf("expected 2 pages, got %d", len(pages))
	}
	if pages[0].Title != "Home Title" || pages[0].H1 != "Main H1" {
		t.Fatalf("unexpected homepage metadata: %+v", pages[0])
	}

	// Empty URL returns InvalidArgument.
	if _, err := client.Crawl(ctx, "   "); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument for empty url, got %v", err)
	}

	// Wrong token is rejected with Unauthenticated.
	badClient, err := NewGRPCClient(lis.Addr().String(), "wrong-token", 5, 5*time.Second, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer badClient.Close()
	if _, err := badClient.Crawl(ctx, site.URL); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated for wrong token, got %v", err)
	}
}
