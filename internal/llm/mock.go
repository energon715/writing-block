package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// MockLLM produces realistic deterministic responses for every pipeline step
// so the entire system can be tested end-to-end without external API calls.
type MockLLM struct{}

func NewMockLLM() *MockLLM {
	return &MockLLM{}
}

func (m *MockLLM) Generate(_ context.Context, req GenerateRequest) (GenerateResponse, error) {
	start := time.Now()
	var text string

	switch req.Step {
	case "extract_seeds":
		text = `{"seeds": ["имплантация зубов", "уход за зубными имплантами", "протезирование зубов", "гигиена полости рта", "лечение кариеса"]}`

	case "classify_intent":
		// Parse phrases from the user message if possible and classify cleanly.
		var items []map[string]string
		if len(req.Messages) > 0 {
			for _, line := range strings.Split(req.Messages[0].Content, "\n") {
				line = strings.TrimSpace(strings.TrimPrefix(line, "-"))
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "{") || strings.Contains(line, "Верни JSON") || strings.Contains(line, "Запросы:") {
					continue
				}
				intent := "informational"
				lower := strings.ToLower(line)
				if strings.Contains(lower, "цена") || strings.Contains(lower, "купить") || strings.Contains(lower, "заказать") || strings.Contains(lower, "стоимость") {
					intent = "commercial"
				} else if strings.Contains(lower, "адрес") || strings.Contains(lower, "телефон") || strings.Contains(lower, "официальный сайт") {
					intent = "navigational"
				}
				items = append(items, map[string]string{"phrase": line, "intent": intent})
			}
		}
		if len(items) == 0 {
			items = []map[string]string{{"phrase": "уход за зубными имплантами", "intent": "informational"}}
		}
		b, _ := json.Marshal(map[string]any{"items": items})
		text = string(b)

	case "brief":
		topic := "уход за зубными имплантами"
		if len(req.Messages) > 0 {
			for _, line := range strings.Split(req.Messages[0].Content, "\n") {
				if strings.HasPrefix(line, "Главный ключ:") {
					topic = strings.TrimSpace(strings.TrimPrefix(line, "Главный ключ:"))
					break
				}
			}
		}
		brief := map[string]any{
			"main_keyword":       topic,
			"secondary_keywords": []string{topic + " рекомендации", topic + " советы"},
			"intent":             "informational",
			"target_audience":    "Пользователи, ищущие подробное и понятное руководство по теме",
			"tone":               "Экспертный, доброжелательный, без канцеляризмов",
			"h1":                 fmt.Sprintf("%s: полное руководство", capitalizeFirst(topic)),
			"h2_sections": []string{
				"Основные правила и рекомендации",
				"Пошаговая инструкция",
				"Частые ошибки и как их избежать",
				"Ответы на частые вопросы",
			},
			"min_words":    400,
			"max_words":    1200,
			"site_facts":   []string{"Информация проверена специалистами сайта."},
			"restrictions": []string{"Не выдумывать цены, статистику и несуществующие исследования."},
			"extra_notes":  "",
		}
		b, _ := json.Marshal(brief)
		text = string(b)

	case "generate":
		topic := "уход за зубными имплантами"
		if len(req.Messages) > 0 {
			for _, line := range strings.Split(req.Messages[0].Content, "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "{") && strings.Contains(line, `"main_keyword"`) {
					var parsedBrief struct {
						MainKeyword string `json:"main_keyword"`
					}
					if err := json.Unmarshal([]byte(line), &parsedBrief); err == nil && parsedBrief.MainKeyword != "" {
						topic = parsedBrief.MainKeyword
						break
					}
				}
			}
		}
		h1 := fmt.Sprintf("%s: полное руководство", capitalizeFirst(topic))
		metaTitle := truncateString(h1, 58)
		metaDesc := truncateString(fmt.Sprintf("Узнайте всё про %s: практические советы, пошаговые рекомендации и разбор частых ошибок.", topic), 155)

		body := buildMockArticleBody(h1, topic)
		out := map[string]string{
			"title":            h1,
			"meta_title":       metaTitle,
			"meta_description": metaDesc,
			"body":             body,
		}
		b, _ := json.Marshal(out)
		text = string(b)

	case "qc":
		text = `{"score": 8.5, "passed": true, "issues": [], "summary": "Статья соответствует брифу, структура корректна, ключевые запросы вписаны естественно."}`

	default:
		text = `{"ok": true}`
	}

	return GenerateResponse{
		Text:             text,
		Provider:         "mock",
		Model:            "mock-v1",
		PromptTokens:     250,
		CompletionTokens: 450,
		CostUSD:          0,
		Duration:         time.Since(start),
	}, nil
}

func capitalizeFirst(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

func truncateString(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

func buildMockArticleBody(h1, mainKeyword string) string {
	return fmt.Sprintf(`# %s

Правильный подход к вопросу «%s» помогает получить предсказуемый результат и избежать лишних проблем в будущем. В этом материале мы подробно разберём ключевые принципы, практические шаги и рекомендации специалистов, опираясь только на проверенные данные.

## Основные правила и рекомендации

Чтобы тема раскрывалась максимально полезно, важно начинать с базовых принципов. Регулярность, последовательность действий и внимательное отношение к деталям формируют прочную основу для долгосрочного успеха. Специалисты советуют заранее составить понятный план действий и придерживаться его на каждом этапе работы.

Обратите внимание на условия, в которых вы выполняете основные процедуры. Подходящие инструменты, спокойная обстановка и соблюдение рекомендаций значительно снижают риски. Если возникают сомнения относительно конкретной ситуации, лучше заранее проконсультироваться с профильным экспертом.

## Пошаговая инструкция

Для удобства разделим весь процесс на несколько логичных этапов, которые легко воспроизвести на практике:

1. Подготовка: оцените текущее состояние и соберите всё необходимое заранее.
2. Основной этап: выполняйте действия аккуратно, без спешки, контролируя каждый шаг.
3. Проверка результата: убедитесь, что все ключевые требования соблюдены и нет явных недочётов.
4. Поддержка и профилактика: запланируйте регулярные проверки, чтобы сохранить достигнутый эффект надолго.

Такой структурированный подход экономит время и делает процесс прозрачным даже для тех, кто сталкивается с задачей впервые.

## Частые ошибки и как их избежать

На практике чаще всего встречаются три типовые ошибки. Первая — попытка пропустить подготовительный этап ради экономии времени. Вторая — использование неподходящих средств или методов без учёта индивидуальных особенностей. Третья — отсутствие регулярного контроля после завершения основного этапа.

Чтобы избежать этих сложностей, фиксируйте важные детали, следуйте рекомендациям из проверенных источников и не игнорируйте первые признаки проблем. Своевременная корректировка всегда проще и эффективнее, чем исправление запущенной ситуации.

## Ответы на частые вопросы

Многие читатели спрашивают, как быстро можно увидеть результат и как часто нужно возвращаться к профилактическим мерам. Сроки зависят от исходных условий и выбранного подхода, поэтому оптимальную периодичность стоит уточнять с учётом конкретных задач. Главное правило остаётся неизменным: системность и аккуратность всегда дают лучший результат, чем разовые хаотичные действия.

Ещё один распространённый вопрос касается подбора вспомогательных средств и инструментов на каждый день. На практике лучше ориентироваться на проверенные базовые решения, а не на избыточный набор сложных приборов. Постепенное внедрение полезных привычек позволяет спокойно оценить эффект, отследить изменения и при необходимости скорректировать план без лишних затрат времени и ресурсов.

## Практические итоги

Чтобы закрепить результат, держите под рукой короткий чек-лист: регулярный осмотр, аккуратное выполнение основных шагов, своевременное устранение мелких недочётов и фиксация важных наблюдений. Если вы работаете с комплексной задачей или планируете масштабировать подход на команду, заранее согласуйте единые критерии качества и возвращайтесь к ним после каждого завершённого этапа. Такой дисциплинированный ритм снижает вероятность случайных ошибок и обеспечивает стабильный, воспроизводимый уровень работы в любых условиях.
`, h1, mainKeyword)
}
