-- Reference migration; GORM AutoMigrate also adds this column on startup.
ALTER TABLE scanner_sync_batches ADD COLUMN IF NOT EXISTS upload_college varchar(255) NOT NULL DEFAULT '';
