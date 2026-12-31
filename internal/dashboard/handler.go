package dashboard

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"dailysync/internal/auth"
	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/httpjson"
)

const (
	dateLayout  = "2006-01-02"
	monthLayout = "2006-01"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type dashboardResponse struct {
	Today               string          `json:"today"`
	UnreadNotifications int             `json:"unread_notifications"`
	Habits              []habitResponse `json:"habits"`
}

type habitResponse struct {
	ID         string               `json:"id"`
	Name       string               `json:"name"`
	Category   categoryResponse     `json:"category"`
	MetricKind lifestyle.MetricKind `json:"metric_kind"`
	Unit       *string              `json:"unit"`
	Today      todayResponse        `json:"today"`
	Goal       *goalResponse        `json:"goal"`
	Streak     streakResponse       `json:"streak"`
	Week       weekResponse         `json:"week"`
	Month      monthResponse        `json:"month"`
}

type categoryResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type todayResponse struct {
	Value *json.Number `json:"value"`
	Done  bool         `json:"done"`
}

type goalResponse struct {
	Comparison string      `json:"comparison"`
	Target     json.Number `json:"target"`
}

type streakResponse struct {
	Current int `json:"current"`
}

type weekResponse struct {
	WeekStart  string       `json:"week_start"`
	DaysLogged int          `json:"days_logged"`
	Total      json.Number  `json:"total"`
	Average    *json.Number `json:"average"`
}

type monthResponse struct {
	Month       string       `json:"month"`
	DaysInMonth int          `json:"days_in_month"`
	DaysSoFar   int          `json:"days_so_far"`
	DaysLogged  int          `json:"days_logged"`
	DaysMet     int          `json:"days_met"`
	Total       json.Number  `json:"total"`
	Average     *json.Number `json:"average"`
}

func number(stored string) json.Number {
	return json.Number(lifestyle.FormatValue(stored))
}

func optionalNumber(stored *string) *json.Number {
	if stored == nil {
		return nil
	}

	n := number(*stored)
	return &n
}

func toDashboardResponse(d Dashboard) dashboardResponse {
	habits := make([]habitResponse, 0, len(d.Habits))
	for _, s := range d.Habits {
		week, month := s.Periods.Week, s.Periods.Month

		hr := habitResponse{
			ID:         s.Habit.ID,
			Name:       s.Habit.Name,
			Category:   categoryResponse{ID: s.Category.ID, Name: s.Category.Name},
			MetricKind: s.Habit.MetricKind,
			Unit:       s.Habit.Unit,
			Today:      todayResponse{Value: optionalNumber(s.Streak.TodayValue), Done: s.Streak.DoneToday},
			Streak:     streakResponse{Current: s.Streak.Current},
			Week: weekResponse{
				WeekStart:  week.Start.Format(dateLayout),
				DaysLogged: week.DaysLogged,
				Total:      number(week.Total),
				Average:    optionalNumber(week.Average),
			},
			Month: monthResponse{
				Month:       month.Start.Format(monthLayout),
				DaysInMonth: month.DaysInMonth(),
				DaysSoFar:   d.Today.Day(),
				DaysLogged:  month.DaysLogged,
				DaysMet:     month.DaysMet,
				Total:       number(month.Total),
				Average:     optionalNumber(month.Average),
			},
		}
		if g := s.Streak.Goal; g != nil {
			hr.Goal = &goalResponse{Comparison: string(g.Comparison), Target: number(g.Target)}
		}

		habits = append(habits, hr)
	}

	return dashboardResponse{
		Today:               d.Today.Format(dateLayout),
		UnreadNotifications: d.UnreadNotifications,
		Habits:              habits,
	}
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpjson.Error(w, http.StatusUnauthorized, "authentication required")
		return
	}

	d, err := h.svc.Get(r.Context(), userID, r.URL.Query().Get("today"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	httpjson.Write(w, http.StatusOK, toDashboardResponse(d))
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	if errors.As(err, &verr) {
		httpjson.Error(w, http.StatusBadRequest, verr.Message)
		return
	}

	slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	httpjson.Error(w, http.StatusInternalServerError, "internal server error")
}
