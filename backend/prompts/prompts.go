package prompts

import (
	"bytes"
	"embed"
	"fmt"
	"text/template"
)

//go:embed *.tmpl
var templateFS embed.FS

var templates = template.Must(template.ParseFS(templateFS, "*.tmpl"))

type ExtractSeedsData struct {
	SiteURL      string
	Requirements string
	BrandContext string
	PagesSummary string
}

type ClassifyIntentData struct {
	Phrases []string
}

type BriefData struct {
	SiteURL           string
	MainKeyword       string
	SecondaryKeywords []string
	Intent            string
	SiteFacts         string
	BrandContext      string
	Requirements      string
	Tone              string
	TargetAudience    string
	MinWords          int
	MaxWords          int
	ExtraInstructions string
	Restrictions      string
}

type ArticleData struct {
	BriefJSON      string
	BrandContext   string
	PreviousIssues []string
	EditorFeedback string
}

type QCJudgeData struct {
	BriefJSON       string
	BrandContext    string
	MetaTitle       string
	MetaDescription string
	ArticleBody     string
}

func render(name string, data any) (string, error) {
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, name, data); err != nil {
		return "", fmt.Errorf("render template %s: %w", name, err)
	}
	return buf.String(), nil
}

func RenderExtractSeeds(data ExtractSeedsData) (string, error) {
	return render("extract_seeds.tmpl", data)
}

func RenderClassifyIntent(data ClassifyIntentData) (string, error) {
	return render("classify_intent.tmpl", data)
}

func RenderBrief(data BriefData) (string, error) {
	return render("brief.tmpl", data)
}

func RenderArticle(data ArticleData) (string, error) {
	return render("article.tmpl", data)
}

func RenderQCJudge(data QCJudgeData) (string, error) {
	return render("qc_judge.tmpl", data)
}
