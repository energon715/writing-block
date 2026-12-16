package keywords

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	keywordsv1 "unblo-service/internal/gen/keywords/v1"
	"unblo-service/internal/grpckit"

	"golang.org/x/sync/singleflight"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const ServiceName = "unblo.keywords.v1.KeywordsService"

// GRPCServer exposes KeywordSource over gRPC and uses singleflight to coalesce
// concurrent identical expansion requests so external Wordstat quota is not
// spent twice when multiple workers ask for the same seeds.
type GRPCServer struct {
	keywordsv1.UnimplementedKeywordsServiceServer
	source     KeywordSource
	sourceName string
	sf         singleflight.Group
}

func NewGRPCServer(source KeywordSource, sourceName string) *GRPCServer {
	if sourceName == "" {
		sourceName = "unknown"
	}
	return &GRPCServer{
		source:     source,
		sourceName: sourceName,
	}
}

func (s *GRPCServer) Expand(ctx context.Context, req *keywordsv1.ExpandRequest) (*keywordsv1.ExpandResponse, error) {
	cleaned := make([]string, 0, len(req.GetSeeds()))
	seen := make(map[string]struct{}, len(req.GetSeeds()))
	for _, raw := range req.GetSeeds() {
		p := normalizePhrase(raw)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		cleaned = append(cleaned, p)
	}
	if len(cleaned) == 0 {
		return nil, status.Error(codes.InvalidArgument, "at least one seed is required")
	}

	sfKey := buildSingleflightKey(cleaned, req.GetRegions())

	// Detach caller cancellation from the shared upstream call so one impatient
	// caller does not abort an in-flight request shared by other callers.
	ch := s.sf.DoChan(sfKey, func() (any, error) {
		sharedCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
		defer cancel()
		return s.source.Expand(sharedCtx, cleaned)
	})

	var res singleflight.Result
	select {
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, status.Error(codes.DeadlineExceeded, "keywords expand timed out")
		}
		return nil, status.Error(codes.Canceled, "keywords expand cancelled")
	case res = <-ch:
	}

	if res.Err != nil {
		if strings.Contains(res.Err.Error(), "status 429") {
			return nil, status.Error(codes.ResourceExhausted, res.Err.Error())
		}
		return nil, status.Error(codes.Unavailable, res.Err.Error())
	}

	kws, _ := res.Val.([]Keyword)
	out := make([]*keywordsv1.Keyword, 0, len(kws))
	for _, kw := range kws {
		out = append(out, &keywordsv1.Keyword{
			Phrase: kw.Phrase,
			Shows:  int32(kw.Shows),
		})
	}
	return &keywordsv1.ExpandResponse{
		Keywords: out,
		Source:   s.sourceName,
	}, nil
}

func buildSingleflightKey(seeds []string, regions []int32) string {
	ss := append([]string(nil), seeds...)
	slices.Sort(ss)
	var b strings.Builder
	b.WriteString(strings.Join(ss, "\x1f"))
	if len(regions) > 0 {
		rr := append([]int32(nil), regions...)
		slices.Sort(rr)
		b.WriteString("|r=")
		for i, r := range rr {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.Itoa(int(r)))
		}
	}
	return b.String()
}

// GRPCClient calls a remote keywords-svc instance over gRPC.
type GRPCClient struct {
	conn       *grpc.ClientConn
	client     keywordsv1.KeywordsServiceClient
	timeout    time.Duration
	maxRetries int
}

func NewGRPCClient(addr, internalToken string, timeout time.Duration, maxRetries int, extra ...grpc.DialOption) (*GRPCClient, error) {
	if strings.TrimSpace(addr) == "" {
		return nil, errors.New("keywords grpc addr is required")
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(grpckit.ClientAuthAndTraceInterceptor(internalToken)),
	}
	opts = append(opts, extra...)

	conn, err := grpc.NewClient(addr, opts...)
	if err != nil {
		return nil, fmt.Errorf("dial keywords grpc %s: %w", addr, err)
	}
	return &GRPCClient{
		conn:       conn,
		client:     keywordsv1.NewKeywordsServiceClient(conn),
		timeout:    timeout,
		maxRetries: maxRetries,
	}, nil
}

func (c *GRPCClient) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *GRPCClient) Conn() *grpc.ClientConn {
	if c == nil {
		return nil
	}
	return c.conn
}

func (c *GRPCClient) Expand(ctx context.Context, seeds []string) ([]Keyword, error) {
	var resp *keywordsv1.ExpandResponse
	err := grpckit.RetryUnary(ctx, c.maxRetries, 300*time.Millisecond, func(callCtx context.Context) error {
		tCtx, cancel := context.WithTimeout(callCtx, c.timeout)
		defer cancel()
		r, err := c.client.Expand(tCtx, &keywordsv1.ExpandRequest{Seeds: seeds})
		if err != nil {
			return err
		}
		resp = r
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("keywords grpc call: %w", err)
	}

	out := make([]Keyword, 0, len(resp.GetKeywords()))
	for _, kw := range resp.GetKeywords() {
		out = append(out, Keyword{
			Phrase: kw.GetPhrase(),
			Shows:  int(kw.GetShows()),
		})
	}
	return out, nil
}
