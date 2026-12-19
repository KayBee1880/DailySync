package lifestyle

import (
	"net/http"
	"time"

	"dailysync/internal/platform/httpjson"
)

type createHabitRequest struct {
	CategoryID string  `json:"category_id"`
	Name       string  `json:"name"`
	MetricKind string  `json:"metric_kind"`
	Unit       *string `json:"unit"`
}

type updateHabitRequest struct {
	CategoryID *string        `json:"category_id"`
	Name       *string        `json:"name"`
	Unit       optionalString `json:"unit"`
	MetricKind *string        `json:"metric_kind"`
}

type habitResponse struct {
	ID         string    `json:"id"`
	CategoryID string    `json:"category_id"`
	Name       string    `json:"name"`
	MetricKind string    `json:"metric_kind"`
	Unit       *string   `json:"unit"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type habitListResponse struct {
	Habits []habitResponse `json:"habits"`
}

func toHabitResponse(h Habit) habitResponse {
	return habitResponse{
		ID:         h.ID,
		CategoryID: h.CategoryID,
		Name:       h.Name,
		MetricKind: string(h.MetricKind),
		Unit:       h.Unit,
		CreatedAt:  h.CreatedAt.UTC(),
		UpdatedAt:  h.UpdatedAt.UTC(),
	}
}

func (h *Handler) CreateHabit(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	var req createHabitRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "request body must be a JSON object with category_id, name, metric_kind and optional unit")
		return
	}

	habit, err := h.svc.CreateHabit(r.Context(), userID, NewHabit{
		CategoryID: req.CategoryID,
		Name:       req.Name,
		MetricKind: MetricKind(req.MetricKind),
		Unit:       req.Unit,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}

	httpjson.Write(w, http.StatusCreated, toHabitResponse(habit))
}

func (h *Handler) ListHabits(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	habits, err := h.svc.ListHabits(r.Context(), userID, r.URL.Query().Get("category_id"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	resp := habitListResponse{Habits: make([]habitResponse, 0, len(habits))}
	for _, habit := range habits {
		resp.Habits = append(resp.Habits, toHabitResponse(habit))
	}

	httpjson.Write(w, http.StatusOK, resp)
}

func (h *Handler) GetHabit(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	habit, err := h.svc.GetHabit(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	httpjson.Write(w, http.StatusOK, toHabitResponse(habit))
}

func (h *Handler) UpdateHabit(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	var req updateHabitRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "request body must be a JSON object with any of name, category_id, unit")
		return
	}

	habit, err := h.svc.UpdateHabit(r.Context(), userID, r.PathValue("id"), HabitChanges{
		CategoryID: req.CategoryID,
		Name:       req.Name,
		UnitSet:    req.Unit.Set,
		Unit:       req.Unit.Value,
		MetricKind: req.MetricKind,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}

	httpjson.Write(w, http.StatusOK, toHabitResponse(habit))
}

func (h *Handler) DeleteHabit(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	if err := h.svc.DeleteHabit(r.Context(), userID, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
