package crawler

import (
	"io"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

const maxContentRunes = 15000

type ParsedPage struct {
	URL         string
	StatusCode  int
	Title       string
	H1          string
	Description string
	Content     string
	Links       []string
}

// ParseHTML extracts SEO metadata, cleaned main text, and same-host links from an HTML document.
func ParseHTML(pageURL string, r io.Reader) (*ParsedPage, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return nil, err
	}

	base, _ := url.Parse(pageURL)
	baseHost := ""
	if base != nil {
		baseHost = normalizeHost(base.Hostname())
	}

	title := cleanWhitespace(doc.Find("title").First().Text())
	h1 := cleanWhitespace(doc.Find("h1").First().Text())

	var desc string
	doc.Find("meta").Each(func(_ int, s *goquery.Selection) {
		if name, ok := s.Attr("name"); ok && strings.EqualFold(strings.TrimSpace(name), "description") {
			if content, ok := s.Attr("content"); ok && desc == "" {
				desc = cleanWhitespace(content)
			}
		}
	})

	// Collect same-host links before removing nav/footer so discovery works even when sitemap is missing.
	seen := make(map[string]struct{})
	var links []string
	if base != nil {
		doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
			href, ok := s.Attr("href")
			if !ok {
				return
			}
			href = strings.TrimSpace(href)
			if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(strings.ToLower(href), "javascript:") || strings.HasPrefix(strings.ToLower(href), "mailto:") || strings.HasPrefix(strings.ToLower(href), "tel:") {
				return
			}
			ref, err := url.Parse(href)
			if err != nil {
				return
			}
			resolved := base.ResolveReference(ref)
			if resolved.Scheme != "http" && resolved.Scheme != "https" {
				return
			}
			if normalizeHost(resolved.Hostname()) != baseHost {
				return
			}
			resolved.Fragment = ""
			resolved.RawQuery = ""
			cleanURL := resolved.String()
			if isSkippedAsset(resolved.Path) {
				return
			}
			if _, exists := seen[cleanURL]; !exists {
				seen[cleanURL] = struct{}{}
				links = append(links, cleanURL)
			}
		})
	}

	// Strip boilerplate elements before extracting main text content.
	doc.Find("script, style, noscript, iframe, svg, nav, footer, aside, form").Remove()

	var textSource *goquery.Selection
	if main := doc.Find("main, article").First(); main.Length() > 0 {
		textSource = main
	} else {
		textSource = doc.Find("body")
	}

	content := cleanWhitespace(textSource.Text())
	if content == "" {
		content = cleanWhitespace(doc.Text())
	}
	content = truncateRunes(content, maxContentRunes)

	return &ParsedPage{
		URL:         pageURL,
		Title:       title,
		H1:          h1,
		Description: desc,
		Content:     content,
		Links:       links,
	}, nil
}

func cleanWhitespace(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	return strings.Join(strings.Fields(s), " ")
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func normalizeHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	return strings.TrimPrefix(h, "www.")
}

func isSkippedAsset(path string) bool {
	lower := strings.ToLower(path)
	exts := []string{
		".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".ico",
		".pdf", ".doc", ".docx", ".xls", ".xlsx", ".zip", ".rar", ".tar", ".gz",
		".css", ".js", ".json", ".xml", ".mp3", ".mp4", ".avi", ".mov", ".woff", ".woff2", ".ttf",
	}
	for _, ext := range exts {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}
