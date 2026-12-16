package qc

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"unblo-service/internal/config"
	"unblo-service/internal/llm"
	"unblo-service/prompts"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

type ArticleInput struct {
	MainKeyword     string
	BriefJSON       string
	BrandContext    string
	Provider        string
	Model           string
	EnableLLMJudge  *bool
	MinWords        int
	MaxWords        int
	Title           string
	MetaTitle       string
	MetaDescription string
	Body            string
}

type ProgrammaticResult struct {
	Passed         bool     `json:"passed"`
	WordCount      int      `json:"word_count"`
	H1Count        int      `json:"h1_count"`
	H2Count        int      `json:"h2_count"`
	MetaTitleLen   int      `json:"meta_title_len"`
	MetaDescLen    int      `json:"meta_description_len"`
	KeywordDensity float64  `json:"keyword_density"`
	Issues         []string `json:"issues"`
}

type JudgeResult struct {
	Score   float64  `json:"score"`
	Passed  bool     `json:"passed"`
	Issues  []string `json:"issues"`
	Summary string   `json:"summary"`
}

type Report struct {
	Passed       bool               `json:"passed"`
	Programmatic ProgrammaticResult `json:"programmatic"`
	Judge        *JudgeResult       `json:"judge,omitempty"`
	AllIssues    []string           `json:"all_issues"`
}

type Checker struct {
	cfg config.QCConfig
	llm llm.LLM
}

func NewChecker(cfg config.QCConfig, provider llm.LLM) *Checker {
	if cfg.MinWords <= 0 {
		cfg.MinWords = 300
	}
	if cfg.MaxWords <= 0 {
		cfg.MaxWords = 3500
	}
	if cfg.MaxMetaTitleLen <= 0 {
		cfg.MaxMetaTitleLen = 60
	}
	if cfg.MaxMetaDescLen <= 0 {
		cfg.MaxMetaDescLen = 160
	}
	if cfg.MaxKeywordDensity <= 0 {
		cfg.MaxKeywordDensity = 0.06
	}
	if cfg.MinJudgeScore <= 0 {
		cfg.MinJudgeScore = 6.5
	}
	return &Checker{
		cfg: cfg,
		llm: provider,
	}
}

func (c *Checker) Evaluate(ctx context.Context, in ArticleInput) (Report, error) {
	prog := c.RunProgrammatic(in)
	report := Report{
		Passed:       prog.Passed,
		Programmatic: prog,
		AllIssues:    append([]string(nil), prog.Issues...),
	}

	useJudge := c.cfg.EnableLLMJudge
	if in.EnableLLMJudge != nil {
		useJudge = *in.EnableLLMJudge
	}

	if useJudge && c.llm != nil {
		judge, err := c.runLLMJudge(ctx, in)
		if err != nil {
			return report, err
		}
		report.Judge = &judge
		if !judge.Passed || judge.Score < c.cfg.MinJudgeScore {
			report.Passed = false
		}
		report.AllIssues = append(report.AllIssues, judge.Issues...)
	}

	return report, nil
}

func (c *Checker) RunProgrammatic(in ArticleInput) ProgrammaticResult {
	source := []byte(in.Body)
	doc := goldmark.DefaultParser().Parse(text.NewReader(source))

	var (
		h1Texts        []string
		h2Texts        []string
		firstParagraph string
		plainParts     []string
	)

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Heading:
			headingText := extractNodeText(node, source)
			if node.Level == 1 {
				h1Texts = append(h1Texts, headingText)
			} else if node.Level == 2 {
				h2Texts = append(h2Texts, headingText)
			}
			plainParts = append(plainParts, headingText)
			return ast.WalkSkipChildren, nil
		case *ast.Paragraph:
			pText := extractNodeText(node, source)
			if firstParagraph == "" && strings.TrimSpace(pText) != "" {
				firstParagraph = pText
			}
			plainParts = append(plainParts, pText)
			return ast.WalkSkipChildren, nil
		case *ast.ListItem:
			plainParts = append(plainParts, extractNodeText(node, source))
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})

	plainText := strings.Join(plainParts, " ")
	words := tokenizeWords(plainText)
	wordCount := len(words)

	metaTitleLen := len([]rune(strings.TrimSpace(in.MetaTitle)))
	metaDescLen := len([]rune(strings.TrimSpace(in.MetaDescription)))

	minWords := c.cfg.MinWords
	if in.MinWords > 0 {
		minWords = in.MinWords
	}
	maxWords := c.cfg.MaxWords
	if in.MaxWords > 0 {
		maxWords = in.MaxWords
	}
	if maxWords > 0 && maxWords < minWords {
		maxWords = minWords
	}

	var issues []string

	if len(h1Texts) == 0 {
		issues = append(issues, "отсутствует заголовок H1 (# ...)")
	} else if len(h1Texts) > 1 {
		issues = append(issues, fmt.Sprintf("должен быть ровно один H1, найдено %d", len(h1Texts)))
	}

	if len(h2Texts) == 0 {
		issues = append(issues, "отсутствуют подзаголовки H2 (## ...)")
	}

	if metaTitleLen == 0 {
		issues = append(issues, "пустой meta_title")
	} else if metaTitleLen > c.cfg.MaxMetaTitleLen {
		issues = append(issues, fmt.Sprintf("meta_title слишком длинный: %d символов (максимум %d)", metaTitleLen, c.cfg.MaxMetaTitleLen))
	}

	if metaDescLen == 0 {
		issues = append(issues, "пустой meta_description")
	} else if metaDescLen > c.cfg.MaxMetaDescLen {
		issues = append(issues, fmt.Sprintf("meta_description слишком длинный: %d символов (максимум %d)", metaDescLen, c.cfg.MaxMetaDescLen))
	}

	if wordCount < minWords {
		issues = append(issues, fmt.Sprintf("слишком короткий текст: %d слов (минимум %d)", wordCount, minWords))
	} else if wordCount > maxWords {
		issues = append(issues, fmt.Sprintf("слишком длинный текст: %d слов (максимум %d)", wordCount, maxWords))
	}

	var density float64
	mainKW := strings.TrimSpace(in.MainKeyword)
	if mainKW != "" {
		if len(h1Texts) > 0 && !containsKeywordFuzzy(h1Texts[0], mainKW) {
			issues = append(issues, fmt.Sprintf("главный ключ %q отсутствует в H1", mainKW))
		}
		if firstParagraph != "" && !containsKeywordFuzzy(firstParagraph, mainKW) {
			issues = append(issues, fmt.Sprintf("главный ключ %q отсутствует в первом абзаце", mainKW))
		}

		kwWords := tokenizeWords(mainKW)
		if wordCount > 0 && len(kwWords) > 0 {
			occurrences := strings.Count(strings.ToLower(plainText), strings.ToLower(mainKW))
			density = float64(occurrences*len(kwWords)) / float64(wordCount)
			if density > c.cfg.MaxKeywordDensity {
				issues = append(issues, fmt.Sprintf("переспам главным ключом: плотность %.2f%% (максимум %.2f%%)", density*100, c.cfg.MaxKeywordDensity*100))
			}
		}
	}

	return ProgrammaticResult{
		Passed:         len(issues) == 0,
		WordCount:      wordCount,
		H1Count:        len(h1Texts),
		H2Count:        len(h2Texts),
		MetaTitleLen:   metaTitleLen,
		MetaDescLen:    metaDescLen,
		KeywordDensity: density,
		Issues:         issues,
	}
}

func (c *Checker) runLLMJudge(ctx context.Context, in ArticleInput) (JudgeResult, error) {
	promptText, err := prompts.RenderQCJudge(prompts.QCJudgeData{
		BriefJSON:       in.BriefJSON,
		BrandContext:    in.BrandContext,
		MetaTitle:       in.MetaTitle,
		MetaDescription: in.MetaDescription,
		ArticleBody:     in.Body,
	})
	if err != nil {
		return JudgeResult{}, err
	}

	resp, err := c.llm.Generate(ctx, llm.GenerateRequest{
		Step:         "qc",
		Provider:     in.Provider,
		Model:        in.Model,
		SystemPrompt: "Ты строгий SEO-редактор. Отвечай только валидным JSON.",
		Messages:     []llm.Message{{Role: "user", Content: promptText}},
		MaxTokens:    2000,
		Temperature:  0.2,
		JSONMode:     true,
	})
	if err != nil {
		return JudgeResult{}, err
	}

	var result JudgeResult
	rawJSON := llm.ExtractJSON(resp.Text)
	if err := json.Unmarshal([]byte(rawJSON), &result); err != nil {
		return JudgeResult{}, fmt.Errorf("parse qc judge json: %w (raw: %s)", err, rawJSON)
	}
	return result, nil
}

func extractNodeText(n ast.Node, source []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(cur ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if t, ok := cur.(*ast.Text); ok {
			b.Write(t.Segment.Value(source))
			if t.SoftLineBreak() {
				b.WriteByte(' ')
			}
		} else if s, ok := cur.(*ast.String); ok {
			b.Write(s.Value)
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(b.String())
}

func tokenizeWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// containsKeywordFuzzy checks exact case-insensitive substring match first, then falls back
// to matching at least 70% of significant keyword stems (handles Russian inflections).
func containsKeywordFuzzy(textStr, keyword string) bool {
	lowerText := strings.ToLower(textStr)
	lowerKW := strings.ToLower(strings.TrimSpace(keyword))
	if lowerKW == "" {
		return true
	}
	if strings.Contains(lowerText, lowerKW) {
		return true
	}

	kwTokens := tokenizeWords(lowerKW)
	textTokens := tokenizeWords(lowerText)
	if len(kwTokens) == 0 || len(textTokens) == 0 {
		return false
	}

	significant := 0
	matched := 0
	for _, kt := range kwTokens {
		kr := []rune(kt)
		if len(kr) <= 2 {
			continue
		}
		significant++
		stemLen := len(kr)
		if stemLen > 5 {
			stemLen = 5
		}
		stem := string(kr[:stemLen])
		for _, tt := range textTokens {
			if strings.HasPrefix(tt, stem) {
				matched++
				break
			}
		}
	}
	if significant == 0 {
		return true
	}
	return float64(matched)/float64(significant) >= 0.7
}
