import React, { useState, useRef, useEffect, useCallback } from "react"
import { createPortal } from "react-dom"
import { HelpCircle } from "lucide-react"
import { cn } from "@/lib/utils"

export interface TooltipDetail {
  label: string
  value: string
  accent?: "gold" | "coral" | "emerald" | "violet"
}

export interface InfoTooltipProps {
  title: string
  description: string
  badge?: string
  details?: TooltipDetail[]
  side?: "top" | "bottom"
  children: React.ReactNode
  className?: string
  delayMs?: number
}

export function InfoTooltip({
  title,
  description,
  badge,
  details,
  side = "top",
  children,
  className,
  delayMs = 110,
}: InfoTooltipProps) {
  const triggerRef = useRef<HTMLSpanElement>(null)
  const timerRef = useRef<number | null>(null)
  const [open, setOpen] = useState(false)
  const [coords, setCoords] = useState<{
    top: number
    left: number
    placement: "top" | "bottom"
  } | null>(null)

  const updatePosition = useCallback(() => {
    const el = triggerRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    const tooltipWidth = 288
    const estimatedHeight = 140
    const margin = 12

    let placement: "top" | "bottom" = side
    if (side === "top" && rect.top < estimatedHeight + margin) {
      placement = "bottom"
    } else if (
      side === "bottom" &&
      window.innerHeight - rect.bottom < estimatedHeight + margin
    ) {
      placement = "top"
    }

    const centerX = rect.left + rect.width / 2
    const clampedLeft = Math.max(
      margin + tooltipWidth / 2,
      Math.min(window.innerWidth - margin - tooltipWidth / 2, centerX)
    )

    const top = placement === "top" ? rect.top - 10 : rect.bottom + 10
    setCoords({ top, left: clampedLeft, placement })
  }, [side])

  const show = () => {
    if (timerRef.current) window.clearTimeout(timerRef.current)
    timerRef.current = window.setTimeout(() => {
      updatePosition()
      setOpen(true)
    }, delayMs)
  }

  const hide = () => {
    if (timerRef.current) window.clearTimeout(timerRef.current)
    timerRef.current = null
    setOpen(false)
  }

  useEffect(() => {
    return () => {
      if (timerRef.current) window.clearTimeout(timerRef.current)
    }
  }, [])

  useEffect(() => {
    if (!open) return
    const onScrollOrResize = () => updatePosition()
    window.addEventListener("scroll", onScrollOrResize, true)
    window.addEventListener("resize", onScrollOrResize)
    return () => {
      window.removeEventListener("scroll", onScrollOrResize, true)
      window.removeEventListener("resize", onScrollOrResize)
    }
  }, [open, updatePosition])

  const accentCls = (accent?: TooltipDetail["accent"]) => {
    switch (accent) {
      case "gold":
        return "text-[#F8C630]"
      case "coral":
        return "text-[#FF9DB0]"
      case "emerald":
        return "text-emerald-300"
      case "violet":
        return "text-[#C5B4FF]"
      default:
        return "text-white"
    }
  }

  return (
    <>
      <span
        ref={triggerRef}
        onMouseEnter={show}
        onMouseLeave={hide}
        onFocus={show}
        onBlur={hide}
        className={cn("inline-flex items-center", className)}
      >
        {children}
      </span>

      {open &&
        coords &&
        typeof document !== "undefined" &&
        createPortal(
          <div
            role="tooltip"
            style={{
              position: "fixed",
              top: coords.top,
              left: coords.left,
              transform:
                coords.placement === "top"
                  ? "translate(-50%, -100%)"
                  : "translate(-50%, 0)",
            }}
            className="pointer-events-none z-[120] w-[288px] animate-[tooltipFade_140ms_cubic-bezier(0.22,1,0.36,1)] rounded-2xl border border-white/18 bg-[#190D25]/96 p-3.5 text-left shadow-[0_20px_50px_rgba(4,1,10,0.88),inset_0_1px_0_rgba(255,255,255,0.12)] backdrop-blur-2xl"
          >
            <div className="flex items-start justify-between gap-2">
              <div className="text-xs font-bold leading-snug text-white">
                {title}
              </div>
              {badge && (
                <span className="shrink-0 rounded-full border border-[#F8C630]/35 bg-[#F8C630]/12 px-2 py-0.5 font-mono text-[9px] font-semibold uppercase tracking-wide text-[#F8C630]">
                  {badge}
                </span>
              )}
            </div>

            <p className="mt-1.5 text-[11px] leading-relaxed text-[#D5C6E3]">
              {description}
            </p>

            {details && details.length > 0 && (
              <div className="mt-2.5 space-y-1 border-t border-white/10 pt-2 font-mono text-[10px]">
                {details.map((d, idx) => (
                  <div
                    key={idx}
                    className="flex items-center justify-between gap-2"
                  >
                    <span className="text-[#9E8AB5]">{d.label}</span>
                    <span className={cn("font-semibold", accentCls(d.accent))}>
                      {d.value}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>,
          document.body
        )}
    </>
  )
}

interface InfoLabelProps {
  label: React.ReactNode
  title: string
  description: string
  badge?: string
  details?: TooltipDetail[]
  side?: "top" | "bottom"
  showIcon?: boolean
  className?: string
}

export function InfoLabel({
  label,
  title,
  description,
  badge,
  details,
  side = "top",
  showIcon = true,
  className,
}: InfoLabelProps) {
  return (
    <InfoTooltip
      title={title}
      description={description}
      badge={badge}
      details={details}
      side={side}
      className={cn("cursor-help gap-1", className)}
    >
      <span className="border-b border-dotted border-white/28 transition-colors hover:border-[#F8C630] hover:text-white">
        {label}
      </span>
      {showIcon && (
        <HelpCircle className="h-3 w-3 shrink-0 text-[#9E8AB5] transition-colors hover:text-[#F8C630]" />
      )}
    </InfoTooltip>
  )
}

export const GLOSSARY = {
  qc: {
    title: "QC — контроль качества статей",
    badge: "Quality Control",
    description:
      "Двухступенчатая проверка каждой статьи: программный аудит структуры (goldmark: H1/H2, мета-теги, объём, плотность ключей) + оценка LLM-судьёй по 10-балльной шкале.",
    details: [
      { label: "Проходной балл", value: "≥ 7.0 / 10", accent: "emerald" as const },
      { label: "При провале", value: "1 авто-перегенерация", accent: "gold" as const },
    ],
  },
  llmJudge: {
    title: "Проверка LLM-судьёй (QC+)",
    badge: "LLM Judge",
    description:
      "Вторая модель проверяет готовый текст на фактические ошибки, воду, соответствие брифу и контексту бренда. Отключение ускоряет генерацию и экономит токены.",
  },
  temperature: {
    title: "Temperature (креативность)",
    badge: "0.0 – 1.5",
    description:
      "Управляет разнообразием формулировок. Низкие значения (0.3–0.5) — сухо, строго и фактологично; средние (0.6–0.7) — живой SEO-текст; высокие (>0.9) — риск «воды».",
  },
  cheapModel: {
    title: "Дешёвая модель (вспомогательные шаги)",
    badge: "Оптимизация",
    description:
      "Используется для быстрых задач (извлечение seeds со страниц сайта, классификация). Если оставить пустой — используется основная модель.",
  },
  seeds: {
    title: "Свои затравки (Custom Seeds)",
    badge: "Wordstat",
    description:
      "Список базовых фраз для расширения в Яндекс.Вордстате. Если заполнить — Unblo пропустит краулинг сайта и сразу соберёт семантику по вашим фразам.",
  },
  approval: {
    title: "Пауза после кластеризации",
    badge: "Human-in-the-loop",
    description:
      "Конвейер остановится перед тратой токенов на написание текстов. Вы сможете посмотреть собранные кластеры и отметить галочками только нужные статьи.",
  },
  undo: {
    title: "Окно отмены (Undo Delay)",
    badge: "Защита",
    description:
      "Ненавязчивая пауза перед стартом воркера: появляется плашка внизу экрана с кнопкой «Отменить», чтобы случайно запущенная задача не потратила лимит.",
  },
  jobBudget: {
    title: "Лимит расходов на задание",
    badge: "Circuit Breaker",
    description:
      "Жёсткий предохранитель стоимости для одного задания. Если сумма вызовов LLM превысит порог, воркер аккуратно остановит задачу.",
  },
  dailyBudget: {
    title: "Дневной бюджет (24 часа)",
    badge: "Circuit Breaker",
    description:
      "Общий лимит расходов на все LLM-вызовы за скользящие 24 часа. Защищает API-ключ от перерасхода и спама.",
  },
  wordstat: {
    title: "Яндекс.Вордстат API v2",
    badge: "Семантика",
    description:
      "Сбор реальных поисковых запросов и частотности показов из Яндекс.Вордстата. Ответы кэшируются в Postgres (wordstat_cache), чтобы не тратить квоту повторно.",
  },
  freqGroup: {
    title: "Частотность ключа (ВЧ / СЧ / НЧ)",
    badge: "Wordstat",
    description:
      "Классификация по числу показов в месяц: ВЧ — высокочастотные (общие), СЧ — среднечастотные (основа статей), НЧ — низкочастотные (точный хвост).",
  },
  score: {
    title: "Score (приоритет темы)",
    badge: "Скоринг",
    description:
      "Итоговый рейтинг полезности запроса/кластера: учитывает показы в Вордстате, длину хвоста, коммерческий/информационный интент и отсутствие дублей на сайте (pgvector).",
  },
  intent: {
    title: "Поисковый интент",
    badge: "SEO",
    description:
      "Намерение пользователя за запросом: informational (узнать/гайд), commercial (выбрать/купить/цены), navigational (найти конкретный бренд).",
  },
  snapshots: {
    title: "Снапшоты версий",
    badge: "История",
    description:
      "Перед каждой перегенерацией Unblo автоматически сохраняет снимок текста, мета-тегов и QC-отчёта. Можно откатиться к любой версии в 1 клик.",
  },
  serp: {
    title: "SERP-сниппет (Title / Description)",
    badge: "Выдача",
    description:
      "Заголовок и описание страницы в результатах поиска Яндекса и Google. Оптимальная длина: Title ≤ 60 символов, Description ≤ 160 символов.",
  },
  brandContext: {
    title: "Контекст бренда (<brand_context>)",
    badge: "Анти-галлюцинации",
    description:
      "Ваши проверенные факты, прайс, редполитика и запреты. Подмешивается в промпт брифа, статьи и LLM-судьи, чтобы модель не выдумывала цены и условия.",
  },
  webhook: {
    title: "Webhook-публикация",
    badge: "Интеграция",
    description:
      "Если на сервере подключён Webhook-приёмник, готовые статьи автоматически отправляются POST-запросом с заголовком Idempotency-Key в вашу CMS, блог или бота.",
  },
  archive: {
    title: "Мягкая очистка в архив",
    badge: "Без потерь",
    description:
      "Убирает завершённые задания с активного экрана «Ядро и очередь», но полностью сохраняет все задания и статьи в базе и вкладке «Журнал».",
  },
} as const

export const STATUS_DESCRIPTIONS: Record<
  string,
  { title: string; description: string }
> = {
  pending: {
    title: "В очереди",
    description: "Задание создано и ждёт, пока свободный воркер возьмёт его в работу.",
  },
  crawling: {
    title: "Парсинг сайта",
    description: "Краулер обходит robots.txt, sitemap.xml и страницы сайта, собирая тематику и существующие статьи.",
  },
  collecting_keywords: {
    title: "Сбор семантики (Wordstat)",
    description: "Расширение затравок через Яндекс.Вордстат API и кэш wordstat_cache.",
  },
  planning: {
    title: "Кластеризация и дедупликация",
    description: "Группировка ключей по эмбеддингам и отсев тем-дублей через pgvector.",
  },
  awaiting_approval: {
    title: "Ждёт подтверждения",
    description: "Семантическое ядро готово. Отметьте нужные темы и нажмите «Генерировать выбранные».",
  },
  generating: {
    title: "Генерация статей",
    description: "По каждой теме создаётся ТЗ-бриф, пишется Markdown-статья и проходит проверка QC.",
  },
  brief_ready: {
    title: "Бриф готов",
    description: "Сформировано SEO-ТЗ (главный ключ, доп. ключи, структура H2, тон и объём).",
  },
  generated: {
    title: "Текст сгенерирован",
    description: "Черновик статьи написан и отправлен на программный QC и LLM-судью.",
  },
  checked: {
    title: "QC пройден",
    description: "Статья успешно прошла программные SEO-проверки и оценку LLM-судьи.",
  },
  published: {
    title: "Опубликована",
    description: "Статья прошла QC и успешно отправлена по Webhook во внешнюю систему.",
  },
  done: {
    title: "Задание завершено",
    description: "Все выбранные статьи сгенерированы и проверены. Доступен экспорт в ZIP.",
  },
  failed: {
    title: "Ошибка выполнения",
    description: "На одном из шагов возник сбой (см. текст ошибки). Можно безопасно перезапустить с последней точки.",
  },
  cancelled: {
    title: "Отменено",
    description: "Остановлено вручную. Потраченные шаги сохранены, задание можно перезапустить позже.",
  },
}
