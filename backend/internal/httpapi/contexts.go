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
)

type ContextsHandler struct {
	queries *db.Queries
}

func NewContextsHandler(queries *db.Queries) *ContextsHandler {
	return &ContextsHandler{queries: queries}
}

type ContextInput struct {
	SiteID   *int64 `json:"site_id"`
	Name     string `json:"name"`
	Category string `json:"category"` // brand_voice | facts | products | restrictions | custom
	Content  string `json:"content"`
}

type ContextResponse struct {
	ID        int64     `json:"id"`
	SiteID    *int64    `json:"site_id,omitempty"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toContextResponse(c db.ModelContext) ContextResponse {
	var siteID *int64
	if c.SiteID.Valid {
		v := c.SiteID.Int64
		siteID = &v
	}
	return ContextResponse{
		ID:        c.ID,
		SiteID:    siteID,
		Name:      c.Name,
		Category:  c.Category,
		Content:   c.Content,
		CreatedAt: c.CreatedAt.Time,
		UpdatedAt: c.UpdatedAt.Time,
	}
}

func (h *ContextsHandler) List(w http.ResponseWriter, r *http.Request) {
	var params db.ListContextsParams

	if rawSite := strings.TrimSpace(r.URL.Query().Get("site_id")); rawSite != "" {
		id, err := strconv.ParseInt(rawSite, 10, 64)
		if err != nil || id <= 0 {
			RespondError(w, http.StatusBadRequest, "invalid site_id")
			return
		}
		params.SiteID = pgtype.Int8{Int64: id, Valid: true}
	}
	if cat := strings.TrimSpace(r.URL.Query().Get("category")); cat != "" {
		params.Category = pgtype.Text{String: cat, Valid: true}
	}

	rows, err := h.queries.ListContexts(r.Context(), params)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "list contexts error")
		return
	}

	out := make([]ContextResponse, 0, len(rows))
	for _, c := range rows {
		out = append(out, toContextResponse(c))
	}
	RespondJSON(w, http.StatusOK, map[string]any{"contexts": out})
}

func (h *ContextsHandler) Create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
	var in ContextInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		RespondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := validateContextInput(&in); err != nil {
		RespondError(w, http.StatusBadRequest, err.Error())
		return
	}

	var siteID pgtype.Int8
	if in.SiteID != nil && *in.SiteID > 0 {
		siteID = pgtype.Int8{Int64: *in.SiteID, Valid: true}
	}

	created, err := h.queries.CreateContext(r.Context(), db.CreateContextParams{
		SiteID:   siteID,
		Name:     strings.TrimSpace(strings.ReplaceAll(in.Name, "\x00", "")),
		Category: in.Category,
		Content:  strings.TrimSpace(strings.ReplaceAll(in.Content, "\x00", "")),
	})
	if err != nil {
		RespondError(w, http.StatusInternalServerError, "create context error")
		return
	}

	RespondJSON(w, http.StatusCreated, toContextResponse(created))
}

func (h *ContextsHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		RespondError(w, http.StatusBadRequest, "invalid context id")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
	var in ContextInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		RespondError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := validateContextInput(&in); err != nil {
		RespondError(w, http.StatusBadRequest, err.Error())
		return
	}

	var siteID pgtype.Int8
	if in.SiteID != nil && *in.SiteID > 0 {
		siteID = pgtype.Int8{Int64: *in.SiteID, Valid: true}
	}

	updated, err := h.queries.UpdateContext(r.Context(), db.UpdateContextParams{
		ID:       id,
		SiteID:   siteID,
		Name:     strings.TrimSpace(in.Name),
		Category: in.Category,
		Content:  strings.TrimSpace(in.Content),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			RespondError(w, http.StatusNotFound, "context not found")
			return
		}
		RespondError(w, http.StatusInternalServerError, "update context error")
		return
	}

	RespondJSON(w, http.StatusOK, toContextResponse(updated))
}

func (h *ContextsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		RespondError(w, http.StatusBadRequest, "invalid context id")
		return
	}
	if err := h.queries.DeleteContext(r.Context(), id); err != nil {
		RespondError(w, http.StatusInternalServerError, "delete context error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validateContextInput(in *ContextInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(in.Content) == "" {
		return errors.New("content is required")
	}
	if len([]rune(in.Content)) > 20000 {
		return errors.New("content exceeds 20000 characters limit")
	}
	if strings.TrimSpace(in.Category) == "" {
		in.Category = "facts"
	}
	switch in.Category {
	case "brand_voice", "facts", "products", "restrictions", "custom":
		return nil
	default:
		return errors.New("category must be one of: brand_voice, facts, products, restrictions, custom")
	}
}
