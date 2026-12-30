CREATE TABLE analytics_day_versions (
    habit_id   uuid        NOT NULL,
    entry_date date        NOT NULL,
    sequence   bigint      NOT NULL CHECK (sequence >= 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (habit_id, entry_date)
);

CREATE TABLE analytics_deleted_habits (
    habit_id   uuid        PRIMARY KEY,
    sequence   bigint      NOT NULL CHECK (sequence >= 0),
    deleted_at timestamptz NOT NULL DEFAULT now()
);
