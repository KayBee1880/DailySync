CREATE TABLE entries (
    id         uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid          NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    habit_id   uuid          NOT NULL,
    entry_date date          NOT NULL,
    value      numeric(12,2) NOT NULL CHECK (value >= 0),
    note       text          CHECK (length(note) <= 1000),
    created_at timestamptz   NOT NULL DEFAULT now(),
    updated_at timestamptz   NOT NULL DEFAULT now(),
    FOREIGN KEY (habit_id, user_id) REFERENCES habits (id, user_id) ON DELETE CASCADE,
    UNIQUE (habit_id, entry_date)
);

CREATE INDEX entries_user_id_entry_date_idx ON entries (user_id, entry_date);
