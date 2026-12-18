CREATE TABLE habits (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    category_id uuid        NOT NULL,
    name        text        NOT NULL CHECK (name = btrim(name) AND length(name) BETWEEN 1 AND 100),
    metric_kind text        NOT NULL CHECK (metric_kind IN ('boolean', 'count', 'duration', 'quantity', 'rating')),
    unit        text        CHECK (unit = btrim(unit) AND length(unit) BETWEEN 1 AND 20),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (category_id, user_id) REFERENCES categories (id, user_id),
    CHECK (unit IS NULL OR metric_kind IN ('count', 'quantity')),
    CHECK (unit IS NOT NULL OR metric_kind <> 'quantity')
);

CREATE UNIQUE INDEX habits_user_id_lower_name_key ON habits (user_id, lower(name));

CREATE INDEX habits_category_id_idx ON habits (category_id);
