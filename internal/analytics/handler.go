package analytics

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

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

type weekResponse struct {
	WeekStart  string       `json:"week_start"`
	DaysLogged int          `json:"days_logged"`
	Total      json.Number  `json:"total"`
	Average    *json.Number `json:"average"`
}

type weeklyResponse struct {
	HabitID string         `json:"habit_id"`
	From    string         `json:"from"`
	To      string         `json:"to"`
	Weeks   []weekResponse `json:"weeks"`
}

func toWeeklyResponse(s WeeklySummary) weeklyResponse {
	weeks := make([]weekResponse, 0, len(s.Weeks))
	for _, w := range s.Weeks {
		wr := weekResponse{
			WeekStart:  w.Start.Format(dateLayout),
			DaysLogged: w.DaysLogged,
			Total:      json.Number(lifestyle.FormatValue(w.Total)),
		}
		if w.Average != nil {
			average := json.Number(lifestyle.FormatValue(*w.Average))
			wr.Average = &average
		}
		weeks = append(weeks, wr)
	}

	return weeklyResponse{
		HabitID: s.HabitID,
		From:    s.From.Format(dateLayout),
		To:      s.To.Format(dateLayout),
		Weeks:   weeks,
	}
}

func (h *Handler) GetWeekly(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	summary, err := h.svc.GetWeekly(r.Context(), userID, r.PathValue("id"), q.Get("from"), q.Get("to"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	httpjson.Write(w, http.StatusOK, toWeeklyResponse(summary))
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
		log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
		httpjson.Error(w, http.StatusInternalServerError, "internal server error")
	}
}
