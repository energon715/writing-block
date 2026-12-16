package qc

import (
	"strings"
	"testing"

	"unblo-service/internal/config"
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

func TestRunProgrammatic_PresetCanRaiseMinWords(t *testing.T) {
	checker := NewChecker(config.QCConfig{
		MinWords:          300,
		MaxWords:          3500,
		MaxMetaTitleLen:   60,
		MaxMetaDescLen:    160,
		MaxKeywordDensity: 0.10,
	}, nil)

	filler := strings.Repeat("слово ", 420)
	body := "# Главный ключ в заголовке\n\nГлавный ключ в первом абзаце. " + filler + "\n\n## Раздел\n\nЕщё немного текста."
	res := checker.RunProgrammatic(ArticleInput{
		MainKeyword:     "главный ключ",
		MinWords:        1200,
		MaxWords:        2800,
		MetaTitle:       "Главный ключ — статья",
		MetaDescription: "Описание статьи с главным ключом.",
		Body:            body,
	})
	if res.Passed {
		t.Fatalf("expected article with %d words to fail when preset min_words=1200", res.WordCount)
	}
	found := false
	for _, iss := range res.Issues {
		if strings.Contains(iss, "минимум 1200") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected min_words=1200 violation, got issues: %v", res.Issues)
	}
}
