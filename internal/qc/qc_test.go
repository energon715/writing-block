package qc

import (
	"strings"
	"testing"

	"writing-block/internal/config"
)

func TestRunProgrammatic_ValidArticle(t *testing.T) {
	checker := NewChecker(config.QCConfig{
		MinWords:          40,
		MaxWords:          500,
		MaxMetaTitleLen:   60,
		MaxMetaDescLen:    160,
		MaxKeywordDensity: 0.15,
	}, nil)

	body := `# Уход за зубными имплантами: полное руководство

Правильный уход за зубными имплантами помогает сохранить здоровье десен и продлить срок службы конструкции на многие годы вперед.

## Ежедневная гигиена

Используйте мягкую зубную щетку, низкоабразивную пасту и ирригатор дважды в день. Регулярно очищайте труднодоступные зоны между коронками и десной.

## Профилактические осмотры

Посещайте стоматолога раз в полгода для профессиональной гигиены и контроля состояния тканей вокруг установленных конструкций.`

	res := checker.RunProgrammatic(ArticleInput{
		MainKeyword:     "уход за зубными имплантами",
		MetaTitle:       "Уход за зубными имплантами — подробное руководство",
		MetaDescription: "Узнайте, как правильно организовать уход за зубными имплантами дома и когда нужно обращаться к стоматологу.",
		Body:            body,
	})

	if !res.Passed {
		t.Fatalf("expected valid article to pass QC, issues: %v", res.Issues)
	}
}

func TestRunProgrammatic_DetectsViolations(t *testing.T) {
	checker := NewChecker(config.QCConfig{
		MinWords:          100,
		MaxWords:          500,
		MaxMetaTitleLen:   60,
		MaxMetaDescLen:    160,
		MaxKeywordDensity: 0.05,
	}, nil)

	body := "# Первый заголовок\n\n# Второй заголовок\n\nКороткий абзац без ключа."

	res := checker.RunProgrammatic(ArticleInput{
		MainKeyword:     "имплантация зубов",
		MetaTitle:       strings.Repeat("Очень длинный мета заголовок ", 4),
		MetaDescription: "",
		Body:            body,
	})

	if res.Passed {
		t.Fatal("expected invalid article to fail QC")
	}
	if len(res.Issues) < 5 {
		t.Fatalf("expected multiple QC issues, got %d: %v", len(res.Issues), res.Issues)
	}
}
