package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	Env       string `env:"APP_ENV" envDefault:"development"`
	HTTP      HTTPConfig
	Security  SecurityConfig
	Services  ServicesConfig
	DB        DBConfig
	Worker    WorkerConfig
	Crawler   CrawlerConfig
	LLM       LLMConfig
	Keywords  KeywordsConfig
	Semantic  SemanticConfig
	QC        QCConfig
	Publisher PublisherConfig
}

// ServicesConfig holds addresses and settings for optional remote gRPC
// microservices. When an address is empty, core falls back to the in-process
// implementation so standalone local runs and unit tests keep working.
type ServicesConfig struct {
	CrawlerGRPCAddr     string        `env:"CRAWLER_GRPC_ADDR" envDefault:""`
	KeywordsGRPCAddr    string        `env:"KEYWORDS_GRPC_ADDR" envDefault:""`
	InternalAuthToken   string        `env:"INTERNAL_AUTH_TOKEN" envDefault:""`
	CrawlCallTimeout    time.Duration `env:"GRPC_CRAWL_TIMEOUT" envDefault:"120s"`
	KeywordsCallTimeout time.Duration `env:"GRPC_KEYWORDS_TIMEOUT" envDefault:"60s"`
	MaxRetries          int           `env:"GRPC_MAX_RETRIES" envDefault:"2"`
}

// CrawlerServiceConfig configures the standalone cmd/crawler gRPC microservice
// (no database URL or external API keys required).
type CrawlerServiceConfig struct {
	Env               string `env:"APP_ENV" envDefault:"development"`
	GRPCAddr          string `env:"CRAWLER_GRPC_ADDR_LISTEN" envDefault:":9091"`
	HealthAddr        string `env:"CRAWLER_HEALTH_ADDR" envDefault:":9191"`
	InternalAuthToken string `env:"INTERNAL_AUTH_TOKEN" envDefault:""`
	Crawler           CrawlerConfig
}

// KeywordsServiceConfig configures the standalone cmd/keywords gRPC microservice
// (owns Wordstat credentials and local cache; no core database URL required).
type KeywordsServiceConfig struct {
	Env               string `env:"APP_ENV" envDefault:"development"`
	GRPCAddr          string `env:"KEYWORDS_GRPC_ADDR_LISTEN" envDefault:":9092"`
	HealthAddr        string `env:"KEYWORDS_HEALTH_ADDR" envDefault:":9192"`
	InternalAuthToken string `env:"INTERNAL_AUTH_TOKEN" envDefault:""`
	Keywords          KeywordsConfig
}

type SecurityConfig struct {
	APIKey             string        `env:"API_KEY" envDefault:""`
	CORSAllowedOrigins string        `env:"CORS_ALLOWED_ORIGINS" envDefault:"*"`
	TrustProxy         bool          `env:"TRUST_PROXY" envDefault:"false"`
	WriteRPM           int           `env:"RATE_LIMIT_WRITE_RPM" envDefault:"15"`
	ReadRPM            int           `env:"RATE_LIMIT_READ_RPM" envDefault:"120"`
	MaxActiveJobs      int           `env:"MAX_ACTIVE_JOBS" envDefault:"20"`
	DefaultUndoDelay   time.Duration `env:"JOB_UNDO_DELAY" envDefault:"0s"`
}

type HTTPConfig struct {
	Port            string        `env:"HTTP_PORT" envDefault:"8080"`
	ReadTimeout     time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"10s"`
	WriteTimeout    time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"30s"`
	IdleTimeout     time.Duration `env:"HTTP_IDLE_TIMEOUT" envDefault:"60s"`
	FrontendDistDir string        `env:"FRONTEND_DIST_DIR" envDefault:""`
	SwaggerEnabled  bool          `env:"SWAGGER_ENABLED" envDefault:"true"`
}

type DBConfig struct {
	URL      string `env:"DATABASE_URL,required"`
	MaxConns int32  `env:"DB_MAX_CONNS" envDefault:"15"`
	MinConns int32  `env:"DB_MIN_CONNS" envDefault:"2"`
}

type WorkerConfig struct {
	GoroutineNumber    int           `env:"WORKER_CONCURRENCY" envDefault:"2"`
	BaseCheckDelay     time.Duration `env:"WORKER_POLL_INTERVAL" envDefault:"2s"`
	LockDuration       time.Duration `env:"WORKER_LOCK_DURATION" envDefault:"5m"`
	LeaseRenewInterval time.Duration `env:"WORKER_LEASE_RENEW_INTERVAL" envDefault:"1m"`
	MaxTries           int           `env:"WORKER_MAX_ATTEMPTS" envDefault:"3"`
	HealthAddr         string        `env:"WORKER_HEALTH_ADDR" envDefault:":9190"`
}

type CrawlerConfig struct {
	MaxPages        int           `env:"CRAWLER_MAX_PAGES" envDefault:"30"`
	MaxBodyBytes    int64         `env:"CRAWLER_MAX_BODY_BYTES" envDefault:"5242880"`
	Timeout         time.Duration `env:"CRAWLER_TIMEOUT" envDefault:"15s"`
	RateLimitPerSec float64       `env:"CRAWLER_RATE_LIMIT" envDefault:"2"`
	Concurrency     int           `env:"CRAWLER_CONCURRENCY" envDefault:"3"`
	FreshnessDays   int           `env:"CRAWLER_FRESHNESS_DAYS" envDefault:"30"`
	UserAgent       string        `env:"CRAWLER_USER_AGENT" envDefault:"WritingBlockBot/1.0 (+https://github.com/writing-block)"`
}

type LLMConfig struct {
	// Primary provider: ollama | openai | codex_cli | mock
	Provider string `env:"LLM_PROVIDER" envDefault:"ollama"`
	// Comma-separated fallback provider names, e.g. "openai,codex_cli"
	FallbackProviders string `env:"LLM_FALLBACK_PROVIDERS" envDefault:""`

	// Local Ollama settings
	OllamaBaseURL    string `env:"OLLAMA_BASE_URL" envDefault:"http://localhost:11434"`
	OllamaModel      string `env:"OLLAMA_MODEL" envDefault:"qwen2.5:7b"`
	OllamaCheapModel string `env:"OLLAMA_CHEAP_MODEL" envDefault:"qwen2.5:7b"`
	OllamaEmbedModel string `env:"OLLAMA_EMBED_MODEL" envDefault:"nomic-embed-text"`

	// External OpenAI-compatible API settings (OpenAI, OpenRouter, DeepSeek, Gemini OpenAI-compat, etc.)
	OpenAIBaseURL            string `env:"OPENAI_BASE_URL" envDefault:"https://api.openai.com/v1"`
	OpenAIAPIKey             string `env:"OPENAI_API_KEY" envDefault:""`
	OpenAIModel              string `env:"OPENAI_MODEL" envDefault:"gpt-4o-mini"`
	OpenAICheapModel         string `env:"OPENAI_CHEAP_MODEL" envDefault:"gpt-4o-mini"`
	OpenAIEmbedModel         string `env:"OPENAI_EMBED_MODEL" envDefault:"text-embedding-3-small"`
	OpenAIReasoningEffort    string `env:"OPENAI_REASONING_EFFORT" envDefault:""`
	OpenAIReasoningMaxTokens int    `env:"OPENAI_REASONING_MAX_TOKENS" envDefault:"0"`

	// Codex CLI settings
	CodexBin   string `env:"CODEX_BIN" envDefault:"codex"`
	CodexModel string `env:"CODEX_MODEL" envDefault:""`

	// Embedding provider: auto | ollama | openai | local_hash
	EmbedProvider string `env:"EMBED_PROVIDER" envDefault:"auto"`

	// Reliability & Budget
	RequestTimeout          time.Duration `env:"LLM_REQUEST_TIMEOUT" envDefault:"120s"`
	MaxRetries              int           `env:"LLM_MAX_RETRIES" envDefault:"3"`
	RetryBaseDelay          time.Duration `env:"LLM_RETRY_BASE_DELAY" envDefault:"1s"`
	JobBudgetUSD            float64       `env:"LLM_JOB_BUDGET_USD" envDefault:"2.0"`
	DailyBudgetUSD          float64       `env:"LLM_DAILY_BUDGET_USD" envDefault:"10.0"`
	EstimatedCostPerArticle float64       `env:"LLM_ESTIMATED_COST_PER_ARTICLE_USD" envDefault:"0.03"`
	OpenAIInputPricePer1M   float64       `env:"OPENAI_INPUT_PRICE_PER_1M" envDefault:"0.15"`
	OpenAIOutputPricePer1M  float64       `env:"OPENAI_OUTPUT_PRICE_PER_1M" envDefault:"0.60"`
}

func (c LLMConfig) FallbackList() []string {
	if strings.TrimSpace(c.FallbackProviders) == "" {
		return nil
	}
	parts := strings.Split(c.FallbackProviders, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(strings.ToLower(p))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

type KeywordsConfig struct {
	// Source: mock | wordstat
	Source           string        `env:"KEYWORDS_SOURCE" envDefault:"mock"`
	WordstatAPIURL   string        `env:"WORDSTAT_API_URL" envDefault:"https://searchapi.api.cloud.yandex.net/v2/wordstat/topRequests"`
	WordstatToken    string        `env:"WORDSTAT_TOKEN" envDefault:""`
	WordstatFolderID string        `env:"WORDSTAT_FOLDER_ID" envDefault:""`
	WordstatRegions  string        `env:"WORDSTAT_REGIONS" envDefault:""`
	WordstatTimeout  time.Duration `env:"WORDSTAT_TIMEOUT" envDefault:"20s"`
	CacheTTLHours    int           `env:"WORDSTAT_CACHE_TTL_HOURS" envDefault:"168"`
	CacheFilePath    string        `env:"KEYWORDS_CACHE_FILE" envDefault:""`
	MockFixturesPath string        `env:"KEYWORDS_MOCK_FIXTURES" envDefault:"testdata/wordstat_mock.json"`
}

type SemanticConfig struct {
	HighFreqThreshold          int     `env:"SEMANTIC_HIGH_FREQ_THRESHOLD" envDefault:"1000"`
	MidFreqThreshold           int     `env:"SEMANTIC_MID_FREQ_THRESHOLD" envDefault:"100"`
	MinScore                   float64 `env:"SEMANTIC_MIN_SCORE" envDefault:"0.20"`
	ClusterSimilarityThreshold float64 `env:"SEMANTIC_CLUSTER_THRESHOLD" envDefault:"0.55"`
	DedupSimilarityThreshold   float64 `env:"SEMANTIC_DEDUP_THRESHOLD" envDefault:"0.85"`
}

type QCConfig struct {
	MinWords          int     `env:"QC_MIN_WORDS" envDefault:"300"`
	MaxWords          int     `env:"QC_MAX_WORDS" envDefault:"3500"`
	MaxMetaTitleLen   int     `env:"QC_MAX_META_TITLE_LEN" envDefault:"60"`
	MaxMetaDescLen    int     `env:"QC_MAX_META_DESC_LEN" envDefault:"160"`
	MaxKeywordDensity float64 `env:"QC_MAX_KEYWORD_DENSITY" envDefault:"0.06"`
	MinJudgeScore     float64 `env:"QC_MIN_JUDGE_SCORE" envDefault:"6.5"`
	EnableLLMJudge    bool    `env:"QC_ENABLE_LLM_JUDGE" envDefault:"true"`
}

type PublisherConfig struct {
	WebhookURL   string        `env:"PUBLISHER_WEBHOOK_URL" envDefault:""`
	WebhookToken string        `env:"PUBLISHER_WEBHOOK_TOKEN" envDefault:""`
	Timeout      time.Duration `env:"PUBLISHER_TIMEOUT" envDefault:"15s"`
	MaxRetries   int           `env:"PUBLISHER_MAX_RETRIES" envDefault:"3"`
}

func Load() (*Config, error) {
	_ = godotenv.Load(".env", "../.env")

	cfg := Config{}
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parsing config error: %w", err)
	}

	return &cfg, nil
}

func LoadCrawlerService() (*CrawlerServiceConfig, error) {
	_ = godotenv.Load(".env", "../.env")

	cfg := CrawlerServiceConfig{}
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parsing crawler service config: %w", err)
	}
	return &cfg, nil
}

func LoadKeywordsService() (*KeywordsServiceConfig, error) {
	_ = godotenv.Load(".env", "../.env")

	cfg := KeywordsServiceConfig{}
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parsing keywords service config: %w", err)
	}
	return &cfg, nil
}
