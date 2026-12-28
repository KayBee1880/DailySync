package lifestyle

import (
	"encoding/json"
	"time"

	"dailysync/internal/platform/outbox"
)

const (
	EntriesTopic                 = "dailysync.entries"
	EntriesTopicPartitions int32 = 3

	EventEntryLogged  = "EntryLogged"
	EventEntryDeleted = "EntryDeleted"
	EventHabitDeleted = "HabitDeleted"
)

type EntryLogged struct {
	UserID     string      `json:"user_id"`
	HabitID    string      `json:"habit_id"`
	EntryID    string      `json:"entry_id"`
	MetricKind MetricKind  `json:"metric_kind"`
	Date       string      `json:"date"`
	Value      json.Number `json:"value"`
	Created    bool        `json:"created"`
}

type EntryDeleted struct {
	UserID  string `json:"user_id"`
	HabitID string `json:"habit_id"`
	EntryID string `json:"entry_id"`
	Date    string `json:"date"`
}

type HabitDeleted struct {
	UserID  string `json:"user_id"`
	HabitID string `json:"habit_id"`
}

func entryLoggedMessage(userID string, kind MetricKind, e Entry, created bool) outbox.Message {
	return userMessage(userID, EventEntryLogged, EntryLogged{
		UserID:     userID,
		HabitID:    e.HabitID,
		EntryID:    e.ID,
		MetricKind: kind,
		Date:       e.Date.Format(dateLayout),
		Value:      json.Number(FormatValue(e.Value)),
		Created:    created,
	})
}

func entryDeletedMessage(userID, habitID, entryID string, day time.Time) outbox.Message {
	return userMessage(userID, EventEntryDeleted, EntryDeleted{
		UserID:  userID,
		HabitID: habitID,
		EntryID: entryID,
		Date:    day.Format(dateLayout),
	})
}

func habitDeletedMessage(userID, habitID string) outbox.Message {
	return userMessage(userID, EventHabitDeleted, HabitDeleted{
		UserID:  userID,
		HabitID: habitID,
	})
}

func userMessage(userID, eventType string, data any) outbox.Message {
	return outbox.Message{
		Topic:     EntriesTopic,
		Key:       userID,
		EventType: eventType,
		Data:      data,
	}
}
