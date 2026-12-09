CREATE TABLE IF NOT EXISTS chinese_review_schedule (
    character  TEXT PRIMARY KEY,
    level      INTEGER NOT NULL DEFAULT 0,
    next_due   TEXT NOT NULL,
    updated_at DATETIME
);
