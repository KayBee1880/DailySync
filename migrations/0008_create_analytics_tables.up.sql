CREATE TABLE processed_events (
    consumer     text        NOT NULL,
    event_id     uuid        NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (consumer, event_id)
);

CREATE TABLE analytics_daily_values (
    habit_id   uuid          NOT NULL,
    entry_date date          NOT NULL,
    user_id    uuid          NOT NULL,
    value      numeric(12,2) NOT NULL CHECK (value >= 0),
    updated_at timestamptz   NOT NULL DEFAULT now(),
    PRIMARY KEY (habit_id, entry_date)
);

CREATE TABLE analytics_weekly_summaries (
    habit_id    uuid          NOT NULL,
    week_start  date          NOT NULL CHECK (extract(isodow FROM week_start) = 1),
    user_id     uuid          NOT NULL,
    days_logged integer       NOT NULL CHECK (days_logged BETWEEN 1 AND 7),
    total       numeric(14,2) NOT NULL CHECK (total >= 0),
    updated_at  timestamptz   NOT NULL DEFAULT now(),
    PRIMARY KEY (habit_id, week_start)
);
