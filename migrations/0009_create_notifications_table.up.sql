CREATE TABLE notifications (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL,
    habit_id    uuid        NOT NULL,
    kind        text        NOT NULL CHECK (kind IN ('streak_milestone')),
    streak_days integer     NOT NULL CHECK (streak_days > 0),
    habit_name  text        NOT NULL,
    achieved_on date        NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    read_at     timestamptz
);

CREATE INDEX notifications_user_id_created_at_idx ON notifications (user_id, created_at DESC);

CREATE INDEX notifications_habit_id_idx ON notifications (habit_id, streak_days, achieved_on);
