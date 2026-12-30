package goals

import (
	"encoding/json"

	"dailysync/internal/lifestyle"
	"dailysync/internal/platform/outbox"
)

const (
	EventGoalSet     = "GoalSet"
	EventGoalCleared = "GoalCleared"
)

type GoalSet struct {
	UserID     string      `json:"user_id"`
	HabitID    string      `json:"habit_id"`
	Comparison Comparison  `json:"comparison"`
	Target     json.Number `json:"target"`
}

type GoalCleared struct {
	UserID  string `json:"user_id"`
	HabitID string `json:"habit_id"`
}

func goalSetMessage(userID string, g Goal) outbox.Message {
	return userMessage(userID, EventGoalSet, GoalSet{
		UserID:     userID,
		HabitID:    g.HabitID,
		Comparison: g.Comparison,
		Target:     json.Number(lifestyle.FormatValue(g.Target)),
	})
}

func goalClearedMessage(userID, habitID string) outbox.Message {
	return userMessage(userID, EventGoalCleared, GoalCleared{
		UserID:  userID,
		HabitID: habitID,
	})
}

func userMessage(userID, eventType string, data any) outbox.Message {
	return outbox.Message{
		Topic:     lifestyle.EntriesTopic,
		Key:       userID,
		EventType: eventType,
		Data:      data,
	}
}
