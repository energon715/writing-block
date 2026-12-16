package grpckit

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

const (
	HeaderInternalToken = "x-internal-token"
	HeaderRequestID     = "x-request-id"
)

type reqIDKey struct{}

// WithRequestID stores a correlation request ID inside ctx so outgoing gRPC
// calls forward it via metadata.
func WithRequestID(ctx context.Context, id string) context.Context {
	id = strings.TrimSpace(id)
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, reqIDKey{}, id)
}

// RequestIDFromContext returns the correlation ID attached to ctx (or empty).
func RequestIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(reqIDKey{}).(string); ok {
		return v
	}
	return ""
}

// NewServer constructs a gRPC server with standard unary interceptors
// (recovery, request-id, logging, optional constant-time token auth),
// grpc.health.v1 and reflection.
func NewServer(serviceName, internalToken string, extra ...grpc.ServerOption) (*grpc.Server, *health.Server) {
	opts := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(
			recoveryInterceptor(serviceName),
			requestIDServerInterceptor(),
			loggingServerInterceptor(serviceName),
			authServerInterceptor(internalToken),
		),
	}
	opts = append(opts, extra...)

	srv := grpc.NewServer(opts...)
	hs := health.NewServer()
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	hs.SetServingStatus(serviceName, healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, hs)
	reflection.Register(srv)
	return srv, hs
}

// ClientAuthAndTraceInterceptor appends x-internal-token and x-request-id
// outgoing metadata to every unary RPC.
func ClientAuthAndTraceInterceptor(internalToken string) grpc.UnaryClientInterceptor {
	token := strings.TrimSpace(internalToken)
	return func(
		ctx context.Context,
		method string,
		req, reply any,
		cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker,
		opts ...grpc.CallOption,
	) error {
		var pairs []string
		if token != "" {
			pairs = append(pairs, HeaderInternalToken, token)
		}
		if reqID := RequestIDFromContext(ctx); reqID != "" {
			pairs = append(pairs, HeaderRequestID, reqID)
		}
		if len(pairs) > 0 {
			ctx = metadata.AppendToOutgoingContext(ctx, pairs...)
		}
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

// RetryUnary retries idempotent RPCs on transient gRPC status codes with
// capped exponential backoff and jitter.
func RetryUnary(ctx context.Context, maxRetries int, baseDelay time.Duration, fn func(context.Context) error) error {
	if maxRetries < 0 {
		maxRetries = 0
	}
	if baseDelay <= 0 {
		baseDelay = 250 * time.Millisecond
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		lastErr = fn(ctx)
		if lastErr == nil || !isRetryable(lastErr) || attempt == maxRetries {
			return lastErr
		}
		delay := baseDelay << attempt
		if delay > 5*time.Second {
			delay = 5 * time.Second
		}
		// Add up to 25% jitter to avoid thundering herd.
		jitter := time.Duration(rand.Int64N(int64(delay/4 + 1)))
		timer := time.NewTimer(delay + jitter)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

func isRetryable(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	switch st.Code() {
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
		return true
	default:
		return false
	}
}

// CheckHealth performs a grpc.health.v1 Check RPC against conn within timeout.
func CheckHealth(ctx context.Context, conn *grpc.ClientConn, service string) error {
	if conn == nil {
		return errors.New("not configured")
	}
	c := healthpb.NewHealthClient(conn)
	resp, err := c.Check(ctx, &healthpb.HealthCheckRequest{Service: service})
	if err != nil {
		return err
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("status %s", resp.GetStatus().String())
	}
	return nil
}

// Serve runs the gRPC listener and an optional lightweight HTTP /health probe
// endpoint until ctx is cancelled, then shuts both down gracefully.
func Serve(ctx context.Context, serviceName, grpcAddr, healthAddr string, srv *grpc.Server, hs *health.Server) error {
	lis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		return fmt.Errorf("listen grpc %s: %w", grpcAddr, err)
	}

	var healthSrv *http.Server
	if strings.TrimSpace(healthAddr) != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprintf(w, `{"status":"ok","service":%q}`, serviceName)
		})
		healthSrv = &http.Server{
			Addr:              healthAddr,
			Handler:           mux,
			ReadHeaderTimeout: 3 * time.Second,
		}
		go func() {
			if err := healthSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("health http server failed", "service", serviceName, "addr", healthAddr, "error", err)
			}
		}()
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("grpc service started",
			"service", serviceName,
			"grpc_addr", grpcAddr,
			"health_addr", healthAddr,
		)
		errCh <- srv.Serve(lis)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down grpc service", "service", serviceName)
	if hs != nil {
		hs.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
		hs.SetServingStatus(serviceName, healthpb.HealthCheckResponse_NOT_SERVING)
	}

	if healthSrv != nil {
		hCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = healthSrv.Shutdown(hCtx)
		cancel()
	}

	stopped := make(chan struct{})
	go func() {
		srv.GracefulStop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		slog.Warn("forcing grpc stop after timeout", "service", serviceName)
		srv.Stop()
	}
	slog.Info("grpc service stopped", "service", serviceName)
	return nil
}

func requestIDServerInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if md, ok := metadata.FromIncomingContext(ctx); ok {
			if vals := md.Get(HeaderRequestID); len(vals) > 0 && vals[0] != "" {
				ctx = WithRequestID(ctx, vals[0])
			}
		}
		return handler(ctx, req)
	}
}

func authServerInterceptor(expected string) grpc.UnaryServerInterceptor {
	expected = strings.TrimSpace(expected)
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if expected == "" || strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") {
			return handler(ctx, req)
		}
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "missing metadata")
		}
		vals := md.Get(HeaderInternalToken)
		if len(vals) == 0 || subtle.ConstantTimeCompare([]byte(vals[0]), []byte(expected)) != 1 {
			return nil, status.Error(codes.Unauthenticated, "invalid internal token")
		}
		return handler(ctx, req)
	}
}

func loggingServerInterceptor(serviceName string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		if strings.HasPrefix(info.FullMethod, "/grpc.health.v1.Health/") && err == nil {
			return resp, nil
		}
		code := status.Code(err)
		attrs := []any{
			"service", serviceName,
			"method", info.FullMethod,
			"code", code.String(),
			"duration_ms", time.Since(start).Milliseconds(),
		}
		if reqID := RequestIDFromContext(ctx); reqID != "" {
			attrs = append(attrs, "request_id", reqID)
		}
		if err != nil {
			attrs = append(attrs, "error", err.Error())
			slog.Warn("grpc request failed", attrs...)
		} else {
			slog.Info("grpc request", attrs...)
		}
		return resp, err
	}
}

func recoveryInterceptor(serviceName string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("grpc handler panic",
					"service", serviceName,
					"method", info.FullMethod,
					"panic", fmt.Sprint(r),
				)
				err = status.Error(codes.Internal, "internal service error")
			}
		}()
		return handler(ctx, req)
	}
}
