CREATE TABLE analytics_goals (
    habit_id   uuid          PRIMARY KEY,
    comparison text          CHECK (comparison IN ('at_least', 'at_most')),
    target     numeric(12,2) CHECK (target >= 0),
    sequence   bigint        NOT NULL CHECK (sequence >= 0),
    updated_at timestamptz   NOT NULL DEFAULT now(),
    CHECK ((comparison IS NULL) = (target IS NULL))
);

CREATE TABLE analytics_monthly_summaries (
    habit_id    uuid          NOT NULL,
    month_start date          NOT NULL CHECK (extract(day FROM month_start) = 1),
    user_id     uuid          NOT NULL,
    days_logged integer       NOT NULL CHECK (days_logged BETWEEN 1 AND 31),
    days_met    integer       NOT NULL CHECK (days_met BETWEEN 0 AND days_logged),
    total       numeric(14,2) NOT NULL CHECK (total >= 0),
    updated_at  timestamptz   NOT NULL DEFAULT now(),
    PRIMARY KEY (habit_id, month_start)
);

INSERT INTO analytics_goals (habit_id, comparison, target, sequence)
SELECT habit_id, comparison, target, 0
FROM goals;

INSERT INTO analytics_monthly_summaries (habit_id, month_start, user_id, days_logged, days_met, total)
SELECT d.habit_id,
       date_trunc('month', d.entry_date)::date,
       d.user_id,
       count(*),
       count(*) FILTER (WHERE CASE g.comparison
                                  WHEN 'at_least' THEN d.value >= g.target
                                  WHEN 'at_most'  THEN d.value <= g.target
                                  ELSE d.value > 0
                              END),
       sum(d.value)
FROM analytics_daily_values d
LEFT JOIN analytics_goals g ON g.habit_id = d.habit_id
GROUP BY d.habit_id, date_trunc('month', d.entry_date), d.user_id;
