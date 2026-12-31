package analytics

import (
	"encoding/json"
	"errors"
	"log/slog"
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

type monthResponse struct {
	Month       string       `json:"month"`
	DaysInMonth int          `json:"days_in_month"`
	DaysLogged  int          `json:"days_logged"`
	DaysMet     int          `json:"days_met"`
	Total       json.Number  `json:"total"`
	Average     *json.Number `json:"average"`
}

type monthlyResponse struct {
	HabitID string          `json:"habit_id"`
	From    string          `json:"from"`
	To      string          `json:"to"`
	Months  []monthResponse `json:"months"`
}

func toMonthlyResponse(s MonthlySummary) monthlyResponse {
	months := make([]monthResponse, 0, len(s.Months))
	for _, m := range s.Months {
		mr := monthResponse{
			Month:       m.Start.Format(monthLayout),
			DaysInMonth: m.DaysInMonth(),
			DaysLogged:  m.DaysLogged,
			DaysMet:     m.DaysMet,
			Total:       json.Number(lifestyle.FormatValue(m.Total)),
		}
		if m.Average != nil {
			average := json.Number(lifestyle.FormatValue(*m.Average))
			mr.Average = &average
		}
		months = append(months, mr)
	}

	return monthlyResponse{
		HabitID: s.HabitID,
		From:    s.From.Format(monthLayout),
		To:      s.To.Format(monthLayout),
		Months:  months,
	}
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

func (h *Handler) GetMonthly(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	summary, err := h.svc.GetMonthly(r.Context(), userID, r.PathValue("id"), q.Get("from"), q.Get("to"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	httpjson.Write(w, http.StatusOK, toMonthlyResponse(summary))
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
