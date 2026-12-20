-- Reference migration; GORM AutoMigrate adds these columns on startup.
ALTER TABLE scanner_sync_batches ADD COLUMN IF NOT EXISTS school_year_id varchar(36) NOT NULL DEFAULT '';
ALTER TABLE scanner_sync_batches ADD COLUMN IF NOT EXISTS school_year_name varchar(64) NOT NULL DEFAULT '';
ALTER TABLE scanner_sync_batches ADD COLUMN IF NOT EXISTS semester varchar(16) NOT NULL DEFAULT '';
ALTER TABLE uploads ADD COLUMN IF NOT EXISTS school_year_id varchar(36) NOT NULL DEFAULT '';
ALTER TABLE uploads ADD COLUMN IF NOT EXISTS semester varchar(16) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_uploads_school_year_id ON uploads (school_year_id);
