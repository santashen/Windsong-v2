CREATE TABLE IF NOT EXISTS slides (
    id           BIGSERIAL PRIMARY KEY,
    slug         TEXT NOT NULL,
    title        TEXT NOT NULL,
    summary      TEXT DEFAULT '',
    date         TIMESTAMPTZ,
    tags         TEXT[],
    source_file  TEXT NOT NULL,
    meta_hash    VARCHAR(64) NOT NULL,
    file_hash    VARCHAR(64) NOT NULL,
    pdf_path     TEXT NOT NULL,
    page_count   INT NOT NULL DEFAULT 0,
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ,
    updated_at   TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_slides_slug ON slides (slug);
CREATE INDEX IF NOT EXISTS idx_slides_date ON slides (date);
CREATE INDEX IF NOT EXISTS idx_slides_is_published ON slides (is_published);
