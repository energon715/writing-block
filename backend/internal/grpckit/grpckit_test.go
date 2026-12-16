package grpckit

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestAuthServerInterceptor(t *testing.T) {
	inter := authServerInterceptor("secret-123")
	okHandler := func(ctx context.Context, req any) (any, error) { return "ok", nil }

	// Missing metadata -> Unauthenticated.
	if _, err := inter(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/unblo.crawler.v1.CrawlerService/Crawl"}, okHandler); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated without metadata, got %v", err)
	}

	// Wrong token -> Unauthenticated.
	badCtx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(HeaderInternalToken, "wrong"))
	if _, err := inter(badCtx, nil, &grpc.UnaryServerInfo{FullMethod: "/unblo.crawler.v1.CrawlerService/Crawl"}, okHandler); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated with wrong token, got %v", err)
	}

	// Correct token -> OK.
	goodCtx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(HeaderInternalToken, "secret-123"))
	if resp, err := inter(goodCtx, nil, &grpc.UnaryServerInfo{FullMethod: "/unblo.crawler.v1.CrawlerService/Crawl"}, okHandler); err != nil || resp != "ok" {
		t.Fatalf("expected ok, got resp=%v err=%v", resp, err)
	}

	// Health check bypasses auth.
	if _, err := inter(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/grpc.health.v1.Health/Check"}, okHandler); err != nil {
		t.Fatalf("expected health check bypass, got %v", err)
	}
}

func TestRequestIDServerInterceptor(t *testing.T) {
	inter := requestIDServerInterceptor()
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(HeaderRequestID, "job-42-crawl"))
	var got string
	_, err := inter(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test"}, func(c context.Context, _ any) (any, error) {
		got = RequestIDFromContext(c)
		return nil, nil
	})
	if err != nil || got != "job-42-crawl" {
		t.Fatalf("expected job-42-crawl, got %q (err=%v)", got, err)
	}
}

func TestRecoveryInterceptor(t *testing.T) {
	inter := recoveryInterceptor("test-svc")
	_, err := inter(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/boom"}, func(context.Context, any) (any, error) {
		panic("kaboom")
	})
	if status.Code(err) != codes.Internal {
		t.Fatalf("expected Internal after panic, got %v", err)
	}
}

func TestRetryUnary(t *testing.T) {
	var attempts atomic.Int32
	err := RetryUnary(context.Background(), 3, 5*time.Millisecond, func(context.Context) error {
		if attempts.Add(1) < 3 {
			return status.Error(codes.Unavailable, "transient")
		}
		return nil
	})
	if err != nil || attempts.Load() != 3 {
		t.Fatalf("expected success on 3rd attempt, got attempts=%d err=%v", attempts.Load(), err)
	}

	// Non-retryable error stops immediately.
	attempts.Store(0)
	err = RetryUnary(context.Background(), 3, 5*time.Millisecond, func(context.Context) error {
		attempts.Add(1)
		return status.Error(codes.InvalidArgument, "bad input")
	})
	if status.Code(err) != codes.InvalidArgument || attempts.Load() != 1 {
		t.Fatalf("expected 1 attempt for InvalidArgument, got attempts=%d err=%v", attempts.Load(), err)
	}
}
