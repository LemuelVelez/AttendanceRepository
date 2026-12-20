-- Reference migration; GORM AutoMigrate adds these columns on startup.
ALTER TABLE uploads ADD COLUMN IF NOT EXISTS event_at timestamptz;
ALTER TABLE uploads ADD COLUMN IF NOT EXISTS school_year varchar(9) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_uploads_event_at ON uploads (event_at);
CREATE INDEX IF NOT EXISTS idx_uploads_school_year ON uploads (school_year);

WITH scanner_dates AS (
    SELECT upload_id, MIN(COALESCE(event_start_at, scanned_at)) AS event_at
    FROM scanner_attendance_records
    GROUP BY upload_id
), upload_dates AS (
    SELECT u.id, COALESCE(u.event_at, sd.event_at, u.uploaded_at) AS event_at
    FROM uploads u
    LEFT JOIN scanner_dates sd ON sd.upload_id = u.id
    WHERE u.school_year = '' OR u.event_at IS NULL
), school_year_dates AS (
    SELECT id, event_at,
        EXTRACT(YEAR FROM (event_at AT TIME ZONE 'Asia/Manila'))::int AS y,
        EXTRACT(MONTH FROM (event_at AT TIME ZONE 'Asia/Manila')) AS m
    FROM upload_dates
)
UPDATE uploads u
SET event_at = d.event_at,
    school_year = CASE
        WHEN u.school_year <> '' THEN u.school_year
        WHEN d.m >= 6 THEN d.y || '-' || (d.y + 1)
        ELSE (d.y - 1) || '-' || d.y
    END
FROM school_year_dates d
WHERE u.id = d.id AND (u.school_year = '' OR u.event_at IS NULL);
