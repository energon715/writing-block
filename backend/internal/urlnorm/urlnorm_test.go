package urlnorm_test

import (
	"context"
	"testing"
	"time"

	"unblo-service/internal/urlnorm"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantURL  string
		wantHost string
		wantErr  bool
	}{
		// Позитивные сценарии нормализации
		{
			name:     "add default https scheme",
			input:    "example.com",
			wantURL:  "https://example.com",
			wantHost: "example.com",
			wantErr:  false,
		},
		{
			name:     "lowercase host and trim trailing slash",
			input:    "HTTPS://Example.COM/",
			wantURL:  "https://example.com",
			wantHost: "example.com",
			wantErr:  false,
		},
		{
			name:     "strip www prefix",
			input:    "www.example.com",
			wantURL:  "https://example.com",
			wantHost: "example.com",
			wantErr:  false,
		},
		{
			name:     "strip www with scheme and path",
			input:    "https://www.example.com/",
			wantURL:  "https://example.com",
			wantHost: "example.com",
			wantErr:  false,
		},
		{
			name:     "preserve http scheme if explicitly specified",
			input:    "http://example.com",
			wantURL:  "http://example.com",
			wantHost: "example.com",
			wantErr:  false,
		},
		{
			name:     "cyrillic domain to punycode",
			input:    "пример.рф",
			wantURL:  "https://xn--e1afmkfd.xn--p1ai",
			wantHost: "xn--e1afmkfd.xn--p1ai",
			wantErr:  false,
		},
		{
			name:     "cyrillic domain with scheme and www",
			input:    "https://www.пример.рф/",
			wantURL:  "https://xn--e1afmkfd.xn--p1ai",
			wantHost: "xn--e1afmkfd.xn--p1ai",
			wantErr:  false,
		},

		// Невалидный ввод и неподдерживаемые схемы
		{
			name:    "empty string",
			input:   "",
			wantErr: true,
		},
		{
			name:    "whitespace string",
			input:   "   ",
			wantErr: true,
		},
		{
			name:    "ftp scheme not allowed",
			input:   "ftp://example.com",
			wantErr: true,
		},
		{
			name:    "javascript scheme not allowed",
			input:   "javascript:alert(1)",
			wantErr: true,
		},

		// SSRF проверки: loopback, private, link-local, unspecified
		{
			name:    "ssrf localhost",
			input:   "http://localhost",
			wantErr: true,
		},
		{
			name:    "ssrf 127.0.0.1",
			input:   "http://127.0.0.1",
			wantErr: true,
		},
		{
			name:    "ssrf 10.0.0.1 private",
			input:   "http://10.0.0.1",
			wantErr: true,
		},
		{
			name:    "ssrf 192.168.1.1 private",
			input:   "http://192.168.1.1",
			wantErr: true,
		},
		{
			name:    "ssrf 172.16.0.1 private",
			input:   "http://172.16.0.1",
			wantErr: true,
		},
		{
			name:    "ssrf 169.254.169.254 link-local",
			input:   "http://169.254.169.254",
			wantErr: true,
		},
		{
			name:    "ssrf [::1] ipv6 loopback",
			input:   "http://[::1]",
			wantErr: true,
		},
		{
			name:    "ssrf 0.0.0.0 unspecified",
			input:   "http://0.0.0.0",
			wantErr: true,
		},
		{
			name:    "ssrf 100.64.0.1 cgnat",
			input:   "http://100.64.0.1",
			wantErr: true,
		},
		{
			name:    "ssrf 192.0.2.1 test-net",
			input:   "http://192.0.2.1",
			wantErr: true,
		},
		{
			name:    "ssrf 198.18.0.1 benchmark",
			input:   "http://198.18.0.1",
			wantErr: true,
		},
		{
			name:    "ssrf [::ffff:127.0.0.1] ipv4-mapped loopback",
			input:   "http://[::ffff:127.0.0.1]",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()

			res, err := urlnorm.Normalize(ctx, tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Normalize(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if res == nil {
				t.Fatalf("Normalize(%q) returned nil result without error", tt.input)
			}
			if res.URL != tt.wantURL {
				t.Errorf("Normalize(%q).URL = %q, want %q", tt.input, res.URL, tt.wantURL)
			}
			if res.Host != tt.wantHost {
				t.Errorf("Normalize(%q).Host = %q, want %q", tt.input, res.Host, tt.wantHost)
			}
		})
	}
}
