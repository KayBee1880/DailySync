package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"dailysync/internal/analytics"
	"dailysync/internal/auth"
	"dailysync/internal/goals"
	"dailysync/internal/lifestyle"
)

func NewRouter(pool *pgxpool.Pool, authHandler *auth.Handler, lifestyleHandler *lifestyle.Handler, goalsHandler *goals.Handler, analyticsHandler *analytics.Handler) http.Handler {
	mux := http.NewServeMux()
	protected := func(h http.HandlerFunc) http.Handler {
		return authHandler.RequireAuth(h)
	}

	mux.HandleFunc("GET /healthz", healthCheckHandler(pool))

	mux.HandleFunc("POST /auth/register", authHandler.Register)
	mux.HandleFunc("POST /auth/login", authHandler.Login)
	mux.Handle("POST /auth/logout", protected(authHandler.Logout))
	mux.Handle("GET /me", protected(authHandler.Me))

	mux.Handle("POST /categories", protected(lifestyleHandler.CreateCategory))
	mux.Handle("GET /categories", protected(lifestyleHandler.ListCategories))
	mux.Handle("PATCH /categories/{id}", protected(lifestyleHandler.RenameCategory))
	mux.Handle("DELETE /categories/{id}", protected(lifestyleHandler.DeleteCategory))

	mux.Handle("POST /habits", protected(lifestyleHandler.CreateHabit))
	mux.Handle("GET /habits", protected(lifestyleHandler.ListHabits))
	mux.Handle("GET /habits/{id}", protected(lifestyleHandler.GetHabit))
	mux.Handle("PATCH /habits/{id}", protected(lifestyleHandler.UpdateHabit))
	mux.Handle("DELETE /habits/{id}", protected(lifestyleHandler.DeleteHabit))

	mux.Handle("PUT /habits/{id}/entries/{date}", protected(lifestyleHandler.PutEntry))
	mux.Handle("GET /habits/{id}/entries", protected(lifestyleHandler.ListHabitEntries))
	mux.Handle("DELETE /habits/{id}/entries/{date}", protected(lifestyleHandler.DeleteEntry))
	mux.Handle("GET /entries", protected(lifestyleHandler.ListDayEntries))

	mux.Handle("PUT /habits/{id}/goal", protected(goalsHandler.PutGoal))
	mux.Handle("GET /habits/{id}/goal", protected(goalsHandler.GetGoal))
	mux.Handle("DELETE /habits/{id}/goal", protected(goalsHandler.DeleteGoal))
	mux.Handle("GET /habits/{id}/streak", protected(goalsHandler.GetStreak))

	mux.Handle("GET /habits/{id}/weekly", protected(analyticsHandler.GetWeekly))

	return mux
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
