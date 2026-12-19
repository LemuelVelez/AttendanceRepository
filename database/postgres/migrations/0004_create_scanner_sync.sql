-- Reference migration; main Go MigrateWithProgress handles schema deployment.
ALTER TABLE uploads ADD COLUMN IF NOT EXISTS source varchar(16) NOT NULL DEFAULT 'upload';
CREATE TABLE IF NOT EXISTS scanner_devices (
  device_id varchar(64) PRIMARY KEY,
  platform varchar(32),
  app_version varchar(32),
  fcm_token text,
  operator_last_name varchar(255),
  operator_given_name varchar(255),
  operator_middle_initial varchar(8),
  operator_position varchar(255),
  last_seen_at timestamptz,
  last_sync_at timestamptz,
  created_at timestamptz,
  updated_at timestamptz
);
CREATE TABLE IF NOT EXISTS scanner_sync_batches (
  id varchar(36) PRIMARY KEY,
  device_id varchar(64) NOT NULL,
  status varchar(16) NOT NULL,
  total_records integer,
  total_deletions integer,
  created integer,
  updated integer,
  failed integer,
  deleted integer,
  synced_by_last_name varchar(255),
  synced_by_given_name varchar(255),
  synced_by_middle_initial varchar(8),
  synced_by_position varchar(255),
  error_message text,
  started_at timestamptz,
  completed_at timestamptz
);
CREATE INDEX IF NOT EXISTS idx_scanner_sync_batches_device_id ON scanner_sync_batches(device_id);
CREATE INDEX IF NOT EXISTS idx_scanner_sync_batches_status ON scanner_sync_batches(status);
CREATE TABLE IF NOT EXISTS scanner_attendance_records (
  id varchar(36) PRIMARY KEY,
  device_id varchar(64) NOT NULL,
  event_client_id varchar(255) NOT NULL,
  student_id varchar(255) NOT NULL,
  client_scan_id varchar(64) NOT NULL,
  upload_id varchar(36) NOT NULL,
  batch_id varchar(36),
  event_title varchar(255) NOT NULL,
  event_start_at timestamptz,
  event_end_at timestamptz,
  name varchar(255),
  year_level varchar(255),
  college varchar(255),
  program varchar(255),
  institution varchar(255),
  scanned_at timestamptz NOT NULL,
  source varchar(32),
  qr_raw text,
  scanned_by_last_name varchar(255),
  scanned_by_given_name varchar(255),
  scanned_by_middle_initial varchar(8),
  scanned_by_position varchar(255),
  synced_by_last_name varchar(255),
  synced_by_given_name varchar(255),
  synced_by_middle_initial varchar(8),
  synced_by_position varchar(255),
  synced_at timestamptz,
  created_at timestamptz,
  updated_at timestamptz
);
CREATE INDEX IF NOT EXISTS idx_scanner_attendance_records_client_scan_id ON scanner_attendance_records(client_scan_id);
CREATE INDEX IF NOT EXISTS idx_scanner_attendance_records_upload_id ON scanner_attendance_records(upload_id);
CREATE INDEX IF NOT EXISTS idx_scanner_attendance_records_batch_id ON scanner_attendance_records(batch_id);
CREATE INDEX IF NOT EXISTS idx_scanner_attendance_records_scanned_at ON scanner_attendance_records(scanned_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_scanner_record_natural ON scanner_attendance_records(device_id, event_client_id, student_id);
