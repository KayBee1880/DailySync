package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"dailysync/internal/analytics"
	"dailysync/internal/auth"
	"dailysync/internal/dashboard"
	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
	"dailysync/internal/notifications"
)

type Handlers struct {
	Auth          *auth.Handler
	Lifestyle     *lifestyle.Handler
	Goals         *goals.Handler
	Analytics     *analytics.Handler
	Notifications *notifications.Handler
	Dashboard     *dashboard.Handler
}

func NewRouter(pool *pgxpool.Pool, h Handlers, m *Metrics) http.Handler {
	mux := http.NewServeMux()
	protected := func(handle http.HandlerFunc) http.Handler {
		return h.Auth.RequireAuth(handle)
	}

	mux.HandleFunc("GET /healthz", healthCheckHandler(pool))

	mux.HandleFunc("POST /auth/register", h.Auth.Register)
	mux.HandleFunc("POST /auth/login", h.Auth.Login)
	mux.Handle("POST /auth/logout", protected(h.Auth.Logout))
	mux.Handle("GET /me", protected(h.Auth.Me))

	mux.Handle("POST /categories", protected(h.Lifestyle.CreateCategory))
	mux.Handle("GET /categories", protected(h.Lifestyle.ListCategories))
	mux.Handle("PATCH /categories/{id}", protected(h.Lifestyle.RenameCategory))
	mux.Handle("DELETE /categories/{id}", protected(h.Lifestyle.DeleteCategory))

	mux.Handle("POST /habits", protected(h.Lifestyle.CreateHabit))
	mux.Handle("GET /habits", protected(h.Lifestyle.ListHabits))
	mux.Handle("GET /habits/{id}", protected(h.Lifestyle.GetHabit))
	mux.Handle("PATCH /habits/{id}", protected(h.Lifestyle.UpdateHabit))
	mux.Handle("DELETE /habits/{id}", protected(h.Lifestyle.DeleteHabit))

	mux.Handle("PUT /habits/{id}/entries/{date}", protected(h.Lifestyle.PutEntry))
	mux.Handle("GET /habits/{id}/entries", protected(h.Lifestyle.ListHabitEntries))
	mux.Handle("DELETE /habits/{id}/entries/{date}", protected(h.Lifestyle.DeleteEntry))
	mux.Handle("GET /entries", protected(h.Lifestyle.ListDayEntries))

	mux.Handle("PUT /habits/{id}/goal", protected(h.Goals.PutGoal))
	mux.Handle("GET /habits/{id}/goal", protected(h.Goals.GetGoal))
	mux.Handle("DELETE /habits/{id}/goal", protected(h.Goals.DeleteGoal))
	mux.Handle("GET /habits/{id}/streak", protected(h.Goals.GetStreak))

	mux.Handle("GET /habits/{id}/weekly", protected(h.Analytics.GetWeekly))
	mux.Handle("GET /habits/{id}/monthly", protected(h.Analytics.GetMonthly))

	mux.Handle("GET /notifications", protected(h.Notifications.List))
	mux.Handle("POST /notifications/{id}/read", protected(h.Notifications.MarkRead))

	mux.Handle("GET /dashboard", protected(h.Dashboard.Get))

	return observe(mux, m)
}

func healthCheckHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		status := "ok"
		httpStatus := http.StatusOK

		if err := pool.Ping(ctx); err != nil {
			status = "db unreachable"
			httpStatus = http.StatusServiceUnavailable
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(httpStatus)
		json.NewEncoder(w).Encode(map[string]string{"status": status})
	}
}
