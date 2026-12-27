CREATE TABLE goals (
    habit_id   uuid          PRIMARY KEY,
    user_id    uuid          NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    comparison text          NOT NULL CHECK (comparison IN ('at_least', 'at_most')),
    target     numeric(12,2) NOT NULL CHECK (target >= 0),
    created_at timestamptz   NOT NULL DEFAULT now(),
    updated_at timestamptz   NOT NULL DEFAULT now(),
    FOREIGN KEY (habit_id, user_id) REFERENCES habits (id, user_id) ON DELETE CASCADE
);
