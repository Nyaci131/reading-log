CREATE TABLE IF NOT EXISTS books (
    id BIGSERIAL PRIMARY KEY,
    title TEXT NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 200),
    author TEXT NOT NULL CHECK (char_length(btrim(author)) BETWEEN 1 AND 120),
    total_pages INTEGER NOT NULL CHECK (total_pages > 0 AND total_pages <= 50000),
    current_page INTEGER NOT NULL DEFAULT 0 CHECK (current_page >= 0 AND current_page <= total_pages),
    status TEXT NOT NULL DEFAULT 'planned' CHECK (status IN ('planned', 'reading', 'finished')),
    note TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 2000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_books_status_updated
    ON books (status, updated_at DESC, id DESC);
