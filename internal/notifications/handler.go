package notifications

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"dailysync/internal/auth"
	"dailysync/internal/platform/httpjson"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type notificationResponse struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	HabitID    string     `json:"habit_id"`
	HabitName  string     `json:"habit_name"`
	StreakDays int        `json:"streak_days"`
	AchievedOn string     `json:"achieved_on"`
	Message    string     `json:"message"`
	Read       bool       `json:"read"`
	ReadAt     *time.Time `json:"read_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type listResponse struct {
	Notifications []notificationResponse `json:"notifications"`
}

func toResponse(n Notification) notificationResponse {
	resp := notificationResponse{
		ID:         n.ID,
		Kind:       n.Kind,
		HabitID:    n.HabitID,
		HabitName:  n.HabitName,
		StreakDays: n.StreakDays,
		AchievedOn: n.AchievedOn.Format(dateLayout),
		Message:    n.Message(),
		Read:       n.ReadAt != nil,
		CreatedAt:  n.CreatedAt.UTC(),
	}
	if n.ReadAt != nil {
		readAt := n.ReadAt.UTC()
		resp.ReadAt = &readAt
	}

	return resp
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	list, err := h.svc.List(r.Context(), userID, r.URL.Query().Get("unread"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	resp := listResponse{Notifications: make([]notificationResponse, 0, len(list))}
	for _, n := range list {
		resp.Notifications = append(resp.Notifications, toResponse(n))
	}

	httpjson.Write(w, http.StatusOK, resp)
}

func (h *Handler) MarkRead(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	if err := h.svc.MarkRead(r.Context(), userID, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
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
