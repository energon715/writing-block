package httpapi

import (
	"crypto/subtle"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// SecurityHeaders adds baseline HTTP security headers to all responses.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// CORS configures Access-Control headers based on a comma-separated whitelist (or "*").
func CORS(allowedOrigins string) func(http.Handler) http.Handler {
	allowed := strings.TrimSpace(allowedOrigins)
	if allowed == "" {
		allowed = "*"
	}
	allowAll := allowed == "*"
	originSet := make(map[string]struct{})
	if !allowAll {
		for _, o := range strings.Split(allowed, ",") {
			if t := strings.TrimSpace(o); t != "" {
				originSet[t] = struct{}{}
			}
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if allowAll {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else if _, ok := originSet[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
			}

			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key, Idempotency-Key")
			w.Header().Set("Access-Control-Expose-Headers", "Retry-After, Content-Disposition")

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// APIKeyAuth protects routes with a static API key passed via X-API-Key or Authorization: Bearer.
// If apiKey is empty, authentication is bypassed (convenient for local dev).
func APIKeyAuth(apiKey string) func(http.Handler) http.Handler {
	expected := []byte(strings.TrimSpace(apiKey))
	return func(next http.Handler) http.Handler {
		if len(expected) == 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := strings.TrimSpace(r.Header.Get("X-API-Key"))
			if token == "" {
				auth := strings.TrimSpace(r.Header.Get("Authorization"))
				if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
					token = strings.TrimSpace(auth[7:])
				}
			}
			// Allow SSE EventSource clients to pass ?api_key=... when headers aren't supported.
			if token == "" && strings.HasSuffix(r.URL.Path, "/stream") {
				token = strings.TrimSpace(r.URL.Query().Get("api_key"))
			}

			if len(token) == 0 || subtle.ConstantTimeCompare([]byte(token), expected) != 1 {
				RespondError(w, http.StatusUnauthorized, "unauthorized: invalid or missing API key")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type clientBucket struct {
	writeLimiter *rate.Limiter
	readLimiter  *rate.Limiter
	lastSeen     time.Time
}

// RateLimiter enforces per-IP separate read and write request-per-minute limits.
type RateLimiter struct {
	mu       sync.Mutex
	clients  map[string]*clientBucket
	writeRPM int
	readRPM  int
	stopCh   chan struct{}
	stopOnce sync.Once
}

func NewRateLimiter(writeRPM, readRPM int) *RateLimiter {
	if writeRPM <= 0 {
		writeRPM = 15
	}
	if readRPM <= 0 {
		readRPM = 120
	}
	rl := &RateLimiter{
		clients:  make(map[string]*clientBucket),
		writeRPM: writeRPM,
		readRPM:  readRPM,
		stopCh:   make(chan struct{}),
	}
	go rl.cleanupLoop()
	return rl
}

// Close stops the background cleanup goroutine cleanly on shutdown.
func (rl *RateLimiter) Close() {
	rl.stopOnce.Do(func() {
		close(rl.stopCh)
	})
}

func (rl *RateLimiter) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-rl.stopCh:
			return
		case <-ticker.C:
			cutoff := time.Now().Add(-10 * time.Minute)
			rl.mu.Lock()
			for k, b := range rl.clients {
				if b.lastSeen.Before(cutoff) {
					delete(rl.clients, k)
				}
			}
			rl.mu.Unlock()
		}
	}
}

const maxRateLimitClients = 10000

func (rl *RateLimiter) getBucket(key string) *clientBucket {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	if b, ok := rl.clients[key]; ok {
		b.lastSeen = now
		return b
	}

	if len(rl.clients) >= maxRateLimitClients {
		cutoff := now.Add(-10 * time.Minute)
		for k, b := range rl.clients {
			if b.lastSeen.Before(cutoff) {
				delete(rl.clients, k)
			}
		}
		if len(rl.clients) >= maxRateLimitClients {
			var oldestKey string
			var oldestTime time.Time
			for k, b := range rl.clients {
				if oldestKey == "" || b.lastSeen.Before(oldestTime) {
					oldestKey = k
					oldestTime = b.lastSeen
				}
			}
			if oldestKey != "" {
				delete(rl.clients, oldestKey)
			}
		}
	}

	writeBurst := rl.writeRPM / 3
	if writeBurst < 3 {
		writeBurst = 3
	}
	readBurst := rl.readRPM / 4
	if readBurst < 10 {
		readBurst = 10
	}

	b := &clientBucket{
		writeLimiter: rate.NewLimiter(rate.Limit(float64(rl.writeRPM)/60.0), writeBurst),
		readLimiter:  rate.NewLimiter(rate.Limit(float64(rl.readRPM)/60.0), readBurst),
		lastSeen:     now,
	}
	rl.clients[key] = b
	return b
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := clientIP(r)
		b := rl.getBucket(key)

		isWrite := r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete
		var allowed bool
		if isWrite {
			allowed = b.writeLimiter.Allow()
		} else {
			allowed = b.readLimiter.Allow()
		}

		if !allowed {
			w.Header().Set("Retry-After", "60")
			RespondError(w, http.StatusTooManyRequests, "rate limit exceeded, please retry later")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
