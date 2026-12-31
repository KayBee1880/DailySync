package goals

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"dailysync/internal/auth"
	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/httpjson"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type putGoalRequest struct {
	Comparison Comparison  `json:"comparison"`
	Target     json.Number `json:"target"`
}

type goalResponse struct {
	HabitID    string      `json:"habit_id"`
	Comparison Comparison  `json:"comparison"`
	Target     json.Number `json:"target"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

type goalRuleResponse struct {
	Comparison Comparison  `json:"comparison"`
	Target     json.Number `json:"target"`
}

type streakResponse struct {
	HabitID       string            `json:"habit_id"`
	Today         string            `json:"today"`
	CurrentStreak int               `json:"current_streak"`
	DoneToday     bool              `json:"done_today"`
	Goal          *goalRuleResponse `json:"goal"`
}

func toGoalResponse(g Goal) goalResponse {
	return goalResponse{
		HabitID:    g.HabitID,
		Comparison: g.Comparison,
		Target:     json.Number(lifestyle.FormatValue(g.Target)),
		CreatedAt:  g.CreatedAt.UTC(),
		UpdatedAt:  g.UpdatedAt.UTC(),
	}
}

func (h *Handler) PutGoal(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	var req putGoalRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "request body must be a JSON object with comparison and a numeric target")
		return
	}

	goal, inserted, err := h.svc.PutGoal(r.Context(), userID, r.PathValue("id"), req.Comparison, req.Target.String())
	if err != nil {
		writeError(w, r, err)
		return
	}

	status := http.StatusOK
	if inserted {
		status = http.StatusCreated
	}
	httpjson.Write(w, status, toGoalResponse(goal))
}

func (h *Handler) GetGoal(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	goal, err := h.svc.GetGoal(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	httpjson.Write(w, http.StatusOK, toGoalResponse(goal))
}

func (h *Handler) DeleteGoal(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	if err := h.svc.DeleteGoal(r.Context(), userID, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) GetStreak(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	streak, err := h.svc.GetStreak(r.Context(), userID, r.PathValue("id"), r.URL.Query().Get("today"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	resp := streakResponse{
		HabitID:       streak.HabitID,
		Today:         streak.Today.Format(dateLayout),
		CurrentStreak: streak.Current,
		DoneToday:     streak.DoneToday,
	}
	if streak.Goal != nil {
		resp.Goal = &goalRuleResponse{
			Comparison: streak.Goal.Comparison,
			Target:     json.Number(lifestyle.FormatValue(streak.Goal.Target)),
		}
	}

	httpjson.Write(w, http.StatusOK, resp)
}

func currentUserID(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpjson.Error(w, http.StatusUnauthorized, "authentication required")
		return "", false
	}

	return userID, true
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		httpjson.Error(w, http.StatusBadRequest, verr.Message)
	case errors.Is(err, ErrNotFound):
		httpjson.Error(w, http.StatusNotFound, "not found")
	default:
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		httpjson.Error(w, http.StatusInternalServerError, "internal server error")
	}
}
