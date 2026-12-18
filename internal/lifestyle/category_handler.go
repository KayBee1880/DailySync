package lifestyle

import (
	"net/http"
	"time"

	"dailysync/internal/platform/httpjson"
)

type categoryRequest struct {
	Name string `json:"name"`
}

type categoryResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type categoryListResponse struct {
	Categories []categoryResponse `json:"categories"`
}

func toCategoryResponse(c Category) categoryResponse {
	return categoryResponse{
		ID:        c.ID,
		Name:      c.Name,
		CreatedAt: c.CreatedAt.UTC(),
		UpdatedAt: c.UpdatedAt.UTC(),
	}
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	var req categoryRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "request body must be a JSON object with a name")
		return
	}

	c, err := h.svc.CreateCategory(r.Context(), userID, req.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}

	httpjson.Write(w, http.StatusCreated, toCategoryResponse(c))
}

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	categories, err := h.svc.ListCategories(r.Context(), userID)
	if err != nil {
		writeError(w, r, err)
		return
	}

	resp := categoryListResponse{Categories: make([]categoryResponse, 0, len(categories))}
	for _, c := range categories {
		resp.Categories = append(resp.Categories, toCategoryResponse(c))
	}

	httpjson.Write(w, http.StatusOK, resp)
}

func (h *Handler) RenameCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	var req categoryRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "request body must be a JSON object with a name")
		return
	}

	c, err := h.svc.RenameCategory(r.Context(), userID, r.PathValue("id"), req.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}

	httpjson.Write(w, http.StatusOK, toCategoryResponse(c))
}

func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	if err := h.svc.DeleteCategory(r.Context(), userID, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
