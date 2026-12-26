CREATE SCHEMA IF NOT EXISTS media;

CREATE TABLE IF NOT EXISTS media.files (
    id UUID PRIMARY KEY,
    bucket VARCHAR(128) NOT NULL,
    object_key VARCHAR(512) NOT NULL UNIQUE,
    original_name VARCHAR(255) NOT NULL,
    mime_type VARCHAR(128) NOT NULL,
    file_type VARCHAR(50) NOT NULL,
    size_bytes BIGINT NOT NULL,
    is_public BOOLEAN NOT NULL DEFAULT true,
    uploaded_by UUID NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_media_files_file_type ON media.files (file_type);
CREATE INDEX IF NOT EXISTS idx_media_files_created_at ON media.files (created_at DESC);