package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"unblo-service/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PresetsHandler struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewPresetsHandler(pool *pgxpool.Pool, queries *db.Queries) *PresetsHandler {
	return &PresetsHandler{pool: pool, queries: queries}
}

type PresetInput struct {
	Name              string   `json:"name"`
	Description       *string  `json:"description"`
	IsDefault         bool     `json:"is_default"`
	LLMProvider       *string  `json:"llm_provider"`
	LLMModel          *string  `json:"llm_model"`
	LLMCheapModel     *string  `json:"llm_cheap_model"`
	Temperature       *float32 `json:"temperature"`
	Tone              *string  `json:"tone"`
	TargetAudience    *string  `json:"target_audience"`
	MinWords          *int32   `json:"min_words"`
	MaxWords          *int32   `json:"max_words"`
	EnableLLMJudge    *bool    `json:"enable_llm_judge"`
	ExtraInstructions *string  `json:"extra_instructions"`
	Restrictions      *string  `json:"restrictions"`
}

type PresetResponse struct {
	ID                int64     `json:"id"`
	Name              string    `json:"name"`
	Description       *string   `json:"description,omitempty"`
	IsDefault         bool      `json:"is_default"`
	LLMProvider       *string   `json:"llm_provider,omitempty"`
	LLMModel          *string   `json:"llm_model,omitempty"`
	LLMCheapModel     *string   `json:"llm_cheap_model,omitempty"`
	Temperature       *float32  `json:"temperature,omitempty"`
	Tone              *string   `json:"tone,omitempty"`
	TargetAudience    *string   `json:"target_audience,omitempty"`
	MinWords          *int32    `json:"min_words,omitempty"`
	MaxWords          *int32    `json:"max_words,omitempty"`
	EnableLLMJudge    bool      `json:"enable_llm_judge"`
	ExtraInstructions *string   `json:"extra_instructions,omitempty"`
	Restrictions      *string   `json:"restrictions,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func toPresetResponse(p db.GenerationPreset) PresetResponse {
	var temp *float32
	if p.Temperature.Valid {
		v := p.Temperature.Float32
		temp = &v
	}
	var minW, maxW *int32
	if p.MinWords.Valid {
		v := p.MinWords.Int32
		minW = &v
	}
	if p.MaxWords.Valid {
		v := p.MaxWords.Int32
		maxW = &v
	}
	return PresetResponse{
		ID:                p.ID,
		Name:              p.Name,
		Description:       textPtr(p.Description.String, p.Description.Valid),
		IsDefault:         p.IsDefault,
		LLMProvider:       textPtr(p.LlmProvider.String, p.LlmProvider.Valid),
		LLMModel:          textPtr(p.LlmModel.String, p.LlmModel.Valid),
		LLMCheapModel:     textPtr(p.LlmCheapModel.String, p.LlmCheapModel.Valid),
		Temperature:       temp,
		Tone:              textPtr(p.Tone.String, p.Tone.Valid),
		TargetAudience:    textPtr(p.TargetAudience.String, p.TargetAudience.Valid),
		MinWords:          minW,
		MaxWords:          maxW,
		EnableLLMJudge:    p.EnableLlmJudge,
		ExtraInstructions: textPtr(p.ExtraInstructions.String, p.ExtraInstructions.Valid),
		Restrictions:      textPtr(p.Restrictions.String, p.Restrictions.Valid),
		CreatedAt:         p.CreatedAt.Time,
		UpdatedAt:         p.UpdatedAt.Time,
	}
}

func (h *PresetsHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.queries.ListPresets(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "list presets error")
		return
	}
	out := make([]PresetResponse, 0, len(rows))
	for _, p := range rows {
		out = append(out, toPresetResponse(p))
	}
	RespondJSON(w, http.StatusOK, map[string]any{"presets": out})
}

func (h *PresetsHandler) Create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	var in PresetInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		RespondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := validatePresetInput(&in); err != nil {
		RespondError(w, http.StatusBadRequest, err.Error())
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.queries.WithTx(tx)

	if in.IsDefault {
		if err := qtx.ClearDefaultPresets(r.Context()); err != nil {
			RespondError(w, http.StatusInternalServerError, "clear default presets error")
			return
		}
	}

	enableJudge := true
	if in.EnableLLMJudge != nil {
		enableJudge = *in.EnableLLMJudge
	}

	created, err := qtx.CreatePreset(r.Context(), db.CreatePresetParams{
		Name:              strings.TrimSpace(in.Name),
		Description:       optText(in.Description),
		IsDefault:         in.IsDefault,
		LlmProvider:       optText(in.LLMProvider),
		LlmModel:          optText(in.LLMModel),
		LlmCheapModel:     optText(in.LLMCheapModel),
		Temperature:       optFloat4(in.Temperature),
		Tone:              optText(in.Tone),
		TargetAudience:    optText(in.TargetAudience),
		MinWords:          optInt4(in.MinWords),
		MaxWords:          optInt4(in.MaxWords),
		EnableLlmJudge:    enableJudge,
		ExtraInstructions: optText(in.ExtraInstructions),
		Restrictions:      optText(in.Restrictions),
	})
	if err != nil {
		RespondError(w, http.StatusConflict, "failed to create preset (name may already exist)")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		RespondError(w, http.StatusInternalServerError, "commit error")
		return
	}
	RespondJSON(w, http.StatusCreated, toPresetResponse(created))
}

func (h *PresetsHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		RespondError(w, http.StatusBadRequest, "invalid preset id")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	var in PresetInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		RespondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := validatePresetInput(&in); err != nil {
		RespondError(w, http.StatusBadRequest, err.Error())
		return
	}

	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "database error")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := h.queries.WithTx(tx)

	if in.IsDefault {
		_ = qtx.ClearDefaultPresets(r.Context())
	}

	enableJudge := true
	if in.EnableLLMJudge != nil {
		enableJudge = *in.EnableLLMJudge
	}

	updated, err := qtx.UpdatePreset(r.Context(), db.UpdatePresetParams{
		ID:                id,
		Name:              strings.TrimSpace(in.Name),
		Description:       optText(in.Description),
		IsDefault:         in.IsDefault,
		LlmProvider:       optText(in.LLMProvider),
		LlmModel:          optText(in.LLMModel),
		LlmCheapModel:     optText(in.LLMCheapModel),
		Temperature:       optFloat4(in.Temperature),
		Tone:              optText(in.Tone),
		TargetAudience:    optText(in.TargetAudience),
		MinWords:          optInt4(in.MinWords),
		MaxWords:          optInt4(in.MaxWords),
		EnableLlmJudge:    enableJudge,
		ExtraInstructions: optText(in.ExtraInstructions),
		Restrictions:      optText(in.Restrictions),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "preset not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "update preset error")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		RespondError(w, http.StatusInternalServerError, "commit error")
		return
	}
	RespondJSON(w, http.StatusOK, toPresetResponse(updated))
}

func (h *PresetsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		RespondError(w, http.StatusBadRequest, "invalid preset id")
		return
	}
	if err := h.queries.DeletePreset(r.Context(), id); err != nil {
		RespondError(w, http.StatusInternalServerError, "delete preset error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validatePresetInput(in *PresetInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return errors.New("name is required")
	}
	if in.LLMProvider != nil && strings.TrimSpace(*in.LLMProvider) != "" {
		switch strings.ToLower(strings.TrimSpace(*in.LLMProvider)) {
		case "ollama", "openai", "codex_cli", "mock":
		default:
			return errors.New("llm_provider must be one of: ollama, openai, codex_cli, mock")
		}
	}
	if in.Temperature != nil && (*in.Temperature < 0 || *in.Temperature > 2) {
		return errors.New("temperature must be between 0 and 2")
	}
	if in.MinWords != nil && *in.MinWords <= 0 {
		return errors.New("min_words must be positive")
	}
	if in.MaxWords != nil && *in.MaxWords <= 0 {
		return errors.New("max_words must be positive")
	}
	if in.MinWords != nil && in.MaxWords != nil && *in.MinWords > *in.MaxWords {
		return errors.New("min_words cannot exceed max_words")
	}
	return nil
}

func optText(s *string) pgtype.Text {
	if s == nil || strings.TrimSpace(*s) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*s), Valid: true}
}

func optFloat4(v *float32) pgtype.Float4 {
	if v == nil {
		return pgtype.Float4{}
	}
	return pgtype.Float4{Float32: *v, Valid: true}
}

func optInt4(v *int32) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *v, Valid: true}
}
