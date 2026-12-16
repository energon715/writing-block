package crawler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	crawlerv1 "unblo-service/internal/gen/crawler/v1"
	"unblo-service/internal/grpckit"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const ServiceName = "unblo.crawler.v1.CrawlerService"

// SiteCrawler is implemented by both the local in-process Crawler and the
// remote gRPC GRPCClient.
type SiteCrawler interface {
	Crawl(ctx context.Context, baseURL string) ([]ParsedPage, error)
}

// GRPCServer exposes Crawler over gRPC.
type GRPCServer struct {
	crawlerv1.UnimplementedCrawlerServiceServer
	crawler *Crawler
}

func NewGRPCServer(c *Crawler) *GRPCServer {
	return &GRPCServer{crawler: c}
}

func (s *GRPCServer) Crawl(ctx context.Context, req *crawlerv1.CrawlRequest) (*crawlerv1.CrawlResponse, error) {
	rawURL := strings.TrimSpace(req.GetUrl())
	if rawURL == "" {
		return nil, status.Error(codes.InvalidArgument, "url is required")
	}

	pages, err := s.crawler.CrawlWithLimit(ctx, rawURL, int(req.GetMaxPages()))
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, "crawl cancelled")
		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, "crawl timed out")
		case strings.Contains(err.Error(), "invalid base url"):
			return nil, status.Error(codes.InvalidArgument, err.Error())
		default:
			return nil, status.Error(codes.Internal, err.Error())
		}
	}

	out := make([]*crawlerv1.ParsedPage, 0, len(pages))
	for _, p := range pages {
		out = append(out, &crawlerv1.ParsedPage{
			Url:         p.URL,
			StatusCode:  int32(p.StatusCode),
			Title:       p.Title,
			H1:          p.H1,
			Description: p.Description,
			Content:     p.Content,
			Links:       p.Links,
		})
	}
	return &crawlerv1.CrawlResponse{Pages: out}, nil
}

// GRPCClient calls a remote crawler-svc instance over gRPC.
type GRPCClient struct {
	conn       *grpc.ClientConn
	client     crawlerv1.CrawlerServiceClient
	maxPages   int
	timeout    time.Duration
	maxRetries int
}

func NewGRPCClient(addr, internalToken string, maxPages int, timeout time.Duration, maxRetries int, extra ...grpc.DialOption) (*GRPCClient, error) {
	if strings.TrimSpace(addr) == "" {
		return nil, errors.New("crawler grpc addr is required")
	}
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	const maxMsgBytes = 16 * 1024 * 1024
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(grpckit.ClientAuthAndTraceInterceptor(internalToken)),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(maxMsgBytes),
			grpc.MaxCallSendMsgSize(maxMsgBytes),
		),
	}
	opts = append(opts, extra...)

	conn, err := grpc.NewClient(addr, opts...)
	if err != nil {
		return nil, fmt.Errorf("dial crawler grpc %s: %w", addr, err)
	}
	return &GRPCClient{
		conn:       conn,
		client:     crawlerv1.NewCrawlerServiceClient(conn),
		maxPages:   maxPages,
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

func (c *GRPCClient) Crawl(ctx context.Context, baseURL string) ([]ParsedPage, error) {
	var resp *crawlerv1.CrawlResponse
	err := grpckit.RetryUnary(ctx, c.maxRetries, 300*time.Millisecond, func(callCtx context.Context) error {
		tCtx, cancel := context.WithTimeout(callCtx, c.timeout)
		defer cancel()
		r, err := c.client.Crawl(tCtx, &crawlerv1.CrawlRequest{
			Url:      baseURL,
			MaxPages: int32(c.maxPages),
		})
		if err != nil {
			return err
		}
		resp = r
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("crawler grpc call: %w", err)
	}

	pages := make([]ParsedPage, 0, len(resp.GetPages()))
	for _, p := range resp.GetPages() {
		pages = append(pages, ParsedPage{
			URL:         p.GetUrl(),
			StatusCode:  int(p.GetStatusCode()),
			Title:       p.GetTitle(),
			H1:          p.GetH1(),
			Description: p.GetDescription(),
			Content:     p.GetContent(),
			Links:       p.GetLinks(),
		})
	}
	return pages, nil
}
