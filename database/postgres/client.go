package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"attendance-repository/database"
	"attendance-repository/model"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

var (
	ErrNotFound = database.ErrNotFound
	ErrConflict = database.ErrConflict
)

type Store struct {
	db      *gorm.DB
	initErr error
}

func New(databaseURL string) *Store {
	databaseURL = strings.TrimSpace(databaseURL)
	if databaseURL == "" {
		return &Store{initErr: errors.New("POSTGRES_DATABASE_URL is required")}
	}

	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{})
	if err != nil {
		return &Store{initErr: fmt.Errorf("open postgres database: %w", err)}
	}

	sqlDB, err := db.DB()
	if err != nil {
		return &Store{initErr: fmt.Errorf("configure postgres database: %w", err)}
	}
	sqlDB.SetMaxOpenConns(15)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	return &Store{db: db}
}

func (s *Store) Enabled() bool {
	return s != nil && s.db != nil && s.initErr == nil
}

func (s *Store) Ping(ctx context.Context) error {
	if err := s.readyError(); err != nil {
		return err
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

type MigrationProgress struct {
	Current int
	Total   int
	Message string
	Detail  string
	Done    bool
}

type migrationStep struct {
	message string
	run     func() (string, error)
}

func (s *Store) Migrate(ctx context.Context) error {
	return s.MigrateWithProgress(ctx, nil)
}

func (s *Store) MigrateWithProgress(ctx context.Context, progress func(MigrationProgress)) error {
	if err := s.readyError(); err != nil {
		return err
	}

	db := s.db.WithContext(ctx).Session(&gorm.Session{
		Logger: s.db.Logger.LogMode(logger.Error),
	})

	steps := []migrationStep{
		{
			message: "Ensure uploads.representative_name column exists",
			run: func() (string, error) {
				existed := db.Migrator().HasColumn(&model.Upload{}, "RepresentativeName")
				if err := db.Exec(`
					ALTER TABLE uploads
					ADD COLUMN IF NOT EXISTS representative_name varchar(255)
				`).Error; err != nil {
					return "", fmt.Errorf("prepare representative_name column: %w", err)
				}
				if existed {
					return "column already exists", nil
				}
				return "column added", nil
			},
		},
		{
			message: "Backfill uploads.representative_name from existing filenames",
			run: func() (string, error) {
				result := db.Exec(`
					UPDATE uploads
					SET representative_name = CASE
						WHEN original_name ~ '^.+ - College Representative: .+\.xlsx$'
							THEN BTRIM(substring(original_name from ' - College Representative: (.+)\.xlsx$'))
						ELSE ''
					END
					WHERE representative_name IS NULL
				`)
				if result.Error != nil {
					return "", fmt.Errorf("backfill representative_name column: %w", result.Error)
				}
				return fmt.Sprintf("%d row(s) backfilled", result.RowsAffected), nil
			},
		},
		{
			message: "Enforce NOT NULL on uploads.representative_name",
			run: func() (string, error) {
				if err := db.Exec(`
					ALTER TABLE uploads
					ALTER COLUMN representative_name SET NOT NULL
				`).Error; err != nil {
					return "", fmt.Errorf("set representative_name required: %w", err)
				}
				return "NOT NULL constraint ensured", nil
			},
		},
		{
			message: "Ensure repository_delete_requests.requester_name column exists",
			run: func() (string, error) {
				existed := db.Migrator().HasColumn(&model.RepositoryDeleteRequest{}, "RequesterName")
				if err := db.Exec(`
					ALTER TABLE repository_delete_requests
					ADD COLUMN IF NOT EXISTS requester_name varchar(255)
				`).Error; err != nil {
					return "", fmt.Errorf("prepare requester_name column: %w", err)
				}
				if existed {
					return "column already exists", nil
				}
				return "column added", nil
			},
		},
		{
			message: "Backfill repository_delete_requests.requester_name",
			run: func() (string, error) {
				result := db.Exec(`
					UPDATE repository_delete_requests
					SET requester_name = 'Unknown'
					WHERE requester_name IS NULL
				`)
				if result.Error != nil {
					return "", fmt.Errorf("backfill requester_name column: %w", result.Error)
				}
				return fmt.Sprintf("%d row(s) backfilled", result.RowsAffected), nil
			},
		},
		{
			message: "Enforce NOT NULL on repository_delete_requests.requester_name",
			run: func() (string, error) {
				if err := db.Exec(`
					ALTER TABLE repository_delete_requests
					ALTER COLUMN requester_name SET NOT NULL
				`).Error; err != nil {
					return "", fmt.Errorf("set requester_name required: %w", err)
				}
				return "NOT NULL constraint ensured", nil
			},
		},
		{
			message: "Ensure repository_delete_requests.requester_office column exists",
			run: func() (string, error) {
				existed := db.Migrator().HasColumn(&model.RepositoryDeleteRequest{}, "RequesterOffice")
				if err := db.Exec(`
					ALTER TABLE repository_delete_requests
					ADD COLUMN IF NOT EXISTS requester_office varchar(255)
				`).Error; err != nil {
					return "", fmt.Errorf("prepare requester_office column: %w", err)
				}
				if existed {
					return "column already exists", nil
				}
				return "column added", nil
			},
		},
		{
			message: "Backfill repository_delete_requests.requester_office",
			run: func() (string, error) {
				result := db.Exec(`
					UPDATE repository_delete_requests
					SET requester_office = 'Unknown'
					WHERE requester_office IS NULL
				`)
				if result.Error != nil {
					return "", fmt.Errorf("backfill requester_office column: %w", result.Error)
				}
				return fmt.Sprintf("%d row(s) backfilled", result.RowsAffected), nil
			},
		},
		{
			message: "Enforce NOT NULL on repository_delete_requests.requester_office",
			run: func() (string, error) {
				if err := db.Exec(`
					ALTER TABLE repository_delete_requests
					ALTER COLUMN requester_office SET NOT NULL
				`).Error; err != nil {
					return "", fmt.Errorf("set requester_office required: %w", err)
				}
				return "NOT NULL constraint ensured", nil
			},
		},
		{
			message: "Synchronize GORM models with PostgreSQL schema",
			run: func() (string, error) {
				if err := db.AutoMigrate(
					&model.User{},
					&model.Upload{},
					&model.UploadSheet{},
					&model.UploadRow{},
					&model.RepositoryDeleteRequest{},
					&model.PenalyzeSyncState{},
					&model.ScannerDevice{},
					&model.ScannerSyncBatch{},
					&model.ScannerAttendanceRecord{},
				); err != nil {
					return "", fmt.Errorf("auto migrate models: %w", err)
				}
				return "users, uploads, upload_sheets, upload_rows, repository_delete_requests, penalyze_sync_states and scanner sync tables synchronized", nil
			},
		},
		{
			message: "Backfill uploads.event_at and uploads.school_year",
			run: func() (string, error) {
				result := db.Exec(`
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
					WHERE u.id = d.id AND (u.school_year = '' OR u.event_at IS NULL)
				`)
				if result.Error != nil {
					return "", fmt.Errorf("backfill uploads school year: %w", result.Error)
				}
				return fmt.Sprintf("%d row(s) backfilled", result.RowsAffected), nil
			},
		},
		{
			message: "Ensure one pending delete request per upload index",
			run: func() (string, error) {
				if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_repository_delete_requests_one_pending
					ON repository_delete_requests (upload_id)
					WHERE status = 'pending'`).Error; err != nil {
					return "", fmt.Errorf("create pending delete request index: %w", err)
				}
				return "unique partial index ensured", nil
			},
		},
		{
			message: "Remove legacy uploads.event_date column",
			run: func() (string, error) {
				existed := db.Migrator().HasColumn(&model.Upload{}, "event_date")
				if err := db.Exec("ALTER TABLE uploads DROP COLUMN IF EXISTS event_date").Error; err != nil {
					return "", fmt.Errorf("drop uploads event_date column: %w", err)
				}
				if existed {
					return "legacy column removed", nil
				}
				return "column already absent", nil
			},
		},
		{
			message: "Remove legacy uploads.event_time column",
			run: func() (string, error) {
				existed := db.Migrator().HasColumn(&model.Upload{}, "event_time")
				if err := db.Exec("ALTER TABLE uploads DROP COLUMN IF EXISTS event_time").Error; err != nil {
					return "", fmt.Errorf("drop uploads event_time column: %w", err)
				}
				if existed {
					return "legacy column removed", nil
				}
				return "column already absent", nil
			},
		},
		{
			message: "Ensure Penalyze sync state upload foreign key cascade",
			run: func() (string, error) {
				if err := db.Exec(`DO $$ BEGIN
                    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'fk_penalyze_sync_states_upload_id' AND conrelid = 'penalyze_sync_states'::regclass) THEN
                        ALTER TABLE penalyze_sync_states
                        ADD CONSTRAINT fk_penalyze_sync_states_upload_id FOREIGN KEY (upload_id)
                        REFERENCES uploads(id) ON DELETE CASCADE;
                    END IF;
                END $$;`).Error; err != nil {
					return "", fmt.Errorf("ensure penalyze sync state foreign key: %w", err)
				}
				return "cascade foreign key ensured", nil
			},
		},
	}

	for index, step := range steps {
		current := index + 1
		if progress != nil {
			progress(MigrationProgress{
				Current: current,
				Total:   len(steps),
				Message: step.message,
			})
		}

		detail, err := step.run()
		if err != nil {
			return err
		}

		if progress != nil {
			progress(MigrationProgress{
				Current: current,
				Total:   len(steps),
				Message: step.message,
				Detail:  detail,
				Done:    true,
			})
		}
	}

	return nil
}

func (s *Store) SaveUser(ctx context.Context, user model.User) error {
	if err := s.readyError(); err != nil {
		return err
	}
	user.Email = normalizeEmail(user.Email)
	if user.Email == "" {
		return errors.New("user email is required")
	}
	if err := s.db.WithContext(ctx).Save(&user).Error; err != nil {
		return fmt.Errorf("save user: %w", err)
	}
	return nil
}

func (s *Store) CreateUser(ctx context.Context, user *model.User) error {
	if err := s.readyError(); err != nil {
		return err
	}
	if user == nil {
		return errors.New("user is required")
	}
	user.Email = normalizeEmail(user.Email)
	if user.Email == "" {
		return errors.New("user email is required")
	}

	if err := s.db.WithContext(ctx).Create(user).Error; err != nil {
		if isUniqueViolation(err) {
			return ErrConflict
		}
		return fmt.Errorf("create user: %w", err)
	}
	return nil
}

func (s *Store) ListUsers(ctx context.Context) ([]model.User, error) {
	if err := s.readyError(); err != nil {
		return nil, err
	}

	users := make([]model.User, 0)
	if err := s.db.WithContext(ctx).Order("created_at ASC, id ASC").Find(&users).Error; err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return users, nil
}

func (s *Store) UpdateUser(ctx context.Context, user *model.User) error {
	if err := s.readyError(); err != nil {
		return err
	}
	if user == nil || user.ID == 0 {
		return errors.New("user is required")
	}
	user.Email = normalizeEmail(user.Email)
	if user.Email == "" {
		return errors.New("user email is required")
	}

	result := s.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", user.ID).Updates(map[string]any{
		"email":         user.Email,
		"password_hash": user.PasswordHash,
		"role":          model.AdminRole,
		"updated_at":    time.Now().UTC(),
	})
	if result.Error != nil {
		if isUniqueViolation(result.Error) {
			return ErrConflict
		}
		return fmt.Errorf("update user: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}

	updated, err := s.GetUserByID(ctx, user.ID)
	if err != nil {
		return err
	}
	*user = updated
	return nil
}

func (s *Store) DeleteUser(ctx context.Context, id uint) error {
	if err := s.readyError(); err != nil {
		return err
	}
	if id == 0 {
		return ErrNotFound
	}

	result := s.db.WithContext(ctx).Delete(&model.User{}, id)
	if result.Error != nil {
		return fmt.Errorf("delete user: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (model.User, error) {
	if err := s.readyError(); err != nil {
		return model.User{}, err
	}

	var user model.User
	err := s.db.WithContext(ctx).Where("email = ?", normalizeEmail(email)).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("find user by email: %w", err)
	}
	return user, nil
}

func (s *Store) GetUserByID(ctx context.Context, id uint) (model.User, error) {
	if err := s.readyError(); err != nil {
		return model.User{}, err
	}

	var user model.User
	err := s.db.WithContext(ctx).First(&user, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("get user: %w", err)
	}
	return user, nil
}

func (s *Store) SaveRepository(ctx context.Context, upload model.Upload, workbook model.ParsedWorkbook) error {
	if err := s.readyError(); err != nil {
		return err
	}
	if strings.TrimSpace(upload.ID) == "" {
		return errors.New("repository id is required")
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		metadata := upload
		metadata.Sheets = nil
		metadata.Rows = nil
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"original_name",
				"representative_name",
				"college",
				"uploaded_at",
				"event_at",
				"school_year",
				"school_year_id",
				"semester",
				"updated_at",
				"size_bytes",
				"sheet_count",
				"row_count",
				"source",
			}),
		}).Create(&metadata).Error; err != nil {
			return fmt.Errorf("save repository metadata: %w", err)
		}

		if err := tx.Where("upload_id = ?", upload.ID).Delete(&model.UploadRow{}).Error; err != nil {
			return fmt.Errorf("replace repository rows: %w", err)
		}
		if err := tx.Where("upload_id = ?", upload.ID).Delete(&model.UploadSheet{}).Error; err != nil {
			return fmt.Errorf("replace repository sheets: %w", err)
		}

		createdAt := upload.UpdatedAt
		if createdAt.IsZero() {
			createdAt = time.Now()
		}
		for position, sheet := range workbook.Sheets {
			headersJSON, err := json.Marshal(sheet.Headers)
			if err != nil {
				return fmt.Errorf("encode sheet headers: %w", err)
			}
			storedSheet := model.UploadSheet{
				UploadID:    upload.ID,
				Name:        sheet.Name,
				Position:    position,
				HeadersJSON: string(headersJSON),
				CreatedAt:   createdAt,
			}
			if err := tx.Create(&storedSheet).Error; err != nil {
				return fmt.Errorf("save repository sheet: %w", err)
			}

			rows := make([]model.UploadRow, 0, len(sheet.Rows))
			for rowNumber, row := range sheet.Rows {
				dataJSON, err := json.Marshal(row)
				if err != nil {
					return fmt.Errorf("encode repository row: %w", err)
				}
				rows = append(rows, model.UploadRow{
					UploadID:  upload.ID,
					SheetName: sheet.Name,
					RowNumber: rowNumber,
					DataJSON:  string(dataJSON),
					CreatedAt: createdAt,
				})
			}
			if len(rows) > 0 {
				if err := tx.CreateInBatches(rows, 500).Error; err != nil {
					return fmt.Errorf("save repository rows: %w", err)
				}
			}
		}
		return nil
	})
}

// UpdateRepositoryMetadata preserves the workbook revision for title/representative
// edits. Changing its college affects the attendance import scope and must make
// an already-uploaded workbook outdated, without rewriting unchanged sheet rows.
func (s *Store) UpdateRepositoryMetadata(ctx context.Context, upload model.Upload, collegeChanged bool) error {
	if err := s.readyError(); err != nil {
		return err
	}
	if strings.TrimSpace(upload.ID) == "" {
		return errors.New("repository id is required")
	}
	updates := map[string]any{
		"original_name":       upload.OriginalName,
		"representative_name": upload.RepresentativeName,
		"college":             upload.College,
	}
	if collegeChanged {
		updates["updated_at"] = upload.UpdatedAt
	}
	// UpdateColumns does not automatically touch UpdatedAt. A display-name edit
	// must not invalidate a previously completed Penalyze attendance import.
	result := s.db.WithContext(ctx).Model(&model.Upload{}).
		Where("id = ?", upload.ID).UpdateColumns(updates)
	if result.Error != nil {
		return fmt.Errorf("update repository metadata: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListRepositories(ctx context.Context) ([]model.Upload, error) {
	if err := s.readyError(); err != nil {
		return nil, err
	}

	uploads := make([]model.Upload, 0)
	db := s.db.WithContext(ctx)
	if err := db.Order("uploaded_at DESC").Find(&uploads).Error; err != nil {
		return nil, fmt.Errorf("list repositories: %w", err)
	}
	if err := markDeletionRequested(db, uploads); err != nil {
		return nil, err
	}
	if err := markPenalyzeSyncState(db, uploads); err != nil {
		return nil, err
	}
	return uploads, nil
}

func (s *Store) GetRepository(ctx context.Context, id string) (model.Upload, model.ParsedWorkbook, error) {
	if err := s.readyError(); err != nil {
		return model.Upload{}, model.ParsedWorkbook{}, err
	}

	id = strings.TrimSpace(id)
	var upload model.Upload
	err := s.db.WithContext(ctx).First(&upload, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.Upload{}, model.ParsedWorkbook{}, ErrNotFound
	}
	if err != nil {
		return model.Upload{}, model.ParsedWorkbook{}, fmt.Errorf("get repository: %w", err)
	}

	var pendingCount int64
	if err := s.db.WithContext(ctx).Model(&model.RepositoryDeleteRequest{}).
		Where("upload_id = ? AND status = ?", id, model.DeleteRequestStatusPending).
		Count(&pendingCount).Error; err != nil {
		return model.Upload{}, model.ParsedWorkbook{}, fmt.Errorf("check repository deletion request: %w", err)
	}
	upload.DeletionRequested = pendingCount > 0
	markedUpload := []model.Upload{upload}
	if err := markPenalyzeSyncState(s.db.WithContext(ctx), markedUpload); err != nil {
		return model.Upload{}, model.ParsedWorkbook{}, err
	}
	upload = markedUpload[0]

	var storedSheets []model.UploadSheet
	if err := s.db.WithContext(ctx).Where("upload_id = ?", id).Order("position ASC").Find(&storedSheets).Error; err != nil {
		return model.Upload{}, model.ParsedWorkbook{}, fmt.Errorf("load repository sheets: %w", err)
	}
	var storedRows []model.UploadRow
	if err := s.db.WithContext(ctx).Where("upload_id = ?", id).Order("sheet_name ASC, row_number ASC").Find(&storedRows).Error; err != nil {
		return model.Upload{}, model.ParsedWorkbook{}, fmt.Errorf("load repository rows: %w", err)
	}

	rowsBySheet := make(map[string][]model.UploadRow, len(storedSheets))
	for _, row := range storedRows {
		rowsBySheet[row.SheetName] = append(rowsBySheet[row.SheetName], row)
	}

	workbook := model.ParsedWorkbook{Sheets: make([]model.WorkbookSheet, 0, len(storedSheets))}
	for _, storedSheet := range storedSheets {
		var headers []string
		if err := json.Unmarshal([]byte(storedSheet.HeadersJSON), &headers); err != nil {
			return model.Upload{}, model.ParsedWorkbook{}, fmt.Errorf("decode sheet headers: %w", err)
		}
		sheet := model.WorkbookSheet{
			Name:    storedSheet.Name,
			Headers: headers,
			Rows:    make([]map[string]string, 0, len(rowsBySheet[storedSheet.Name])),
		}
		for _, storedRow := range rowsBySheet[storedSheet.Name] {
			var row map[string]string
			if err := json.Unmarshal([]byte(storedRow.DataJSON), &row); err != nil {
				return model.Upload{}, model.ParsedWorkbook{}, fmt.Errorf("decode repository row: %w", err)
			}
			sheet.Rows = append(sheet.Rows, row)
		}
		workbook.RowCount += len(sheet.Rows)
		workbook.Sheets = append(workbook.Sheets, sheet)
	}
	return upload, workbook, nil
}

func (s *Store) DeleteRepository(ctx context.Context, uploadID string, reviewerID uint, reviewedAt time.Time) error {
	if err := s.readyError(); err != nil {
		return err
	}

	uploadID = strings.TrimSpace(uploadID)
	if uploadID == "" {
		return ErrNotFound
	}
	if reviewedAt.IsZero() {
		reviewedAt = time.Now().UTC()
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var upload model.Upload
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&upload, "id = ?", uploadID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return fmt.Errorf("lock repository for deletion: %w", err)
		}

		if err := tx.Where("upload_id = ?", uploadID).Delete(&model.PenalyzeSyncState{}).Error; err != nil {
			return fmt.Errorf("delete penalyze sync state: %w", err)
		}
		if err := tx.Where("upload_id = ?", uploadID).Delete(&model.UploadRow{}).Error; err != nil {
			return fmt.Errorf("delete repository rows: %w", err)
		}
		if err := tx.Where("upload_id = ?", uploadID).Delete(&model.UploadSheet{}).Error; err != nil {
			return fmt.Errorf("delete repository sheets: %w", err)
		}
		result := tx.Delete(&model.Upload{}, "id = ?", uploadID)
		if result.Error != nil {
			return fmt.Errorf("delete repository: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}

		result = tx.Model(&model.RepositoryDeleteRequest{}).
			Where("upload_id = ? AND status = ?", uploadID, model.DeleteRequestStatusPending).
			Updates(map[string]any{
				"status":              model.DeleteRequestStatusCompleted,
				"reviewed_at":         reviewedAt,
				"reviewed_by_user_id": reviewerID,
			})
		if result.Error != nil {
			return fmt.Errorf("complete pending repository deletion request: %w", result.Error)
		}
		return nil
	})
}

func (s *Store) CreateRepositoryDeleteRequest(ctx context.Context, uploadID, requesterName, requesterOffice, reason string, requestedAt time.Time) (model.RepositoryDeleteRequest, error) {
	if err := s.readyError(); err != nil {
		return model.RepositoryDeleteRequest{}, err
	}

	uploadID = strings.TrimSpace(uploadID)
	requesterName = strings.TrimSpace(requesterName)
	requesterOffice = strings.TrimSpace(requesterOffice)
	reason = strings.TrimSpace(reason)
	if uploadID == "" {
		return model.RepositoryDeleteRequest{}, ErrNotFound
	}
	if requesterName == "" {
		return model.RepositoryDeleteRequest{}, errors.New("requester name is required")
	}
	if requesterOffice == "" {
		return model.RepositoryDeleteRequest{}, errors.New("requester office is required")
	}
	if reason == "" {
		return model.RepositoryDeleteRequest{}, errors.New("deletion reason is required")
	}
	if requestedAt.IsZero() {
		requestedAt = time.Now().UTC()
	}

	var request model.RepositoryDeleteRequest
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var upload model.Upload
		if err := tx.First(&upload, "id = ?", uploadID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return fmt.Errorf("get repository for deletion request: %w", err)
		}

		request = model.RepositoryDeleteRequest{
			UploadID:        upload.ID,
			RequesterName:   requesterName,
			RequesterOffice: requesterOffice,
			OriginalName:    upload.OriginalName,
			College:         upload.College,
			UploadedAt:      upload.UploadedAt,
			Reason:          reason,
			Status:          model.DeleteRequestStatusPending,
			RequestedAt:     requestedAt,
		}
		if err := tx.Create(&request).Error; err != nil {
			if isUniqueViolation(err) {
				return ErrConflict
			}
			return fmt.Errorf("create repository deletion request: %w", err)
		}
		return nil
	})
	if err != nil {
		return model.RepositoryDeleteRequest{}, err
	}
	return request, nil
}

func (s *Store) ListRepositoryDeleteRequests(ctx context.Context) ([]model.RepositoryDeleteRequest, error) {
	if err := s.readyError(); err != nil {
		return nil, err
	}

	requests := make([]model.RepositoryDeleteRequest, 0)
	if err := s.db.WithContext(ctx).
		Order("CASE WHEN status = 'pending' THEN 0 ELSE 1 END, requested_at DESC, id DESC").
		Find(&requests).Error; err != nil {
		return nil, fmt.Errorf("list repository deletion requests: %w", err)
	}
	return requests, nil
}

func (s *Store) GetRepositoryDeleteRequest(ctx context.Context, id uint) (model.RepositoryDeleteRequest, error) {
	if err := s.readyError(); err != nil {
		return model.RepositoryDeleteRequest{}, err
	}
	if id == 0 {
		return model.RepositoryDeleteRequest{}, ErrNotFound
	}

	var request model.RepositoryDeleteRequest
	err := s.db.WithContext(ctx).First(&request, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.RepositoryDeleteRequest{}, ErrNotFound
	}
	if err != nil {
		return model.RepositoryDeleteRequest{}, fmt.Errorf("get repository deletion request: %w", err)
	}
	return request, nil
}

func (s *Store) RejectRepositoryDeleteRequest(ctx context.Context, id, reviewerID uint, reviewedAt time.Time) (model.RepositoryDeleteRequest, error) {
	if err := s.readyError(); err != nil {
		return model.RepositoryDeleteRequest{}, err
	}
	if id == 0 {
		return model.RepositoryDeleteRequest{}, ErrNotFound
	}
	if reviewedAt.IsZero() {
		reviewedAt = time.Now().UTC()
	}

	var request model.RepositoryDeleteRequest
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&request, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return fmt.Errorf("lock repository deletion request: %w", err)
		}
		if request.Status != model.DeleteRequestStatusPending {
			return ErrConflict
		}

		result := tx.Model(&model.RepositoryDeleteRequest{}).Where("id = ? AND status = ?", id, model.DeleteRequestStatusPending).Updates(map[string]any{
			"status":              model.DeleteRequestStatusRejected,
			"reviewed_at":         reviewedAt,
			"reviewed_by_user_id": reviewerID,
		})
		if result.Error != nil {
			return fmt.Errorf("reject repository deletion request: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return ErrConflict
		}

		request.Status = model.DeleteRequestStatusRejected
		request.ReviewedAt = &reviewedAt
		request.ReviewedByUserID = &reviewerID
		return nil
	})
	if err != nil {
		return model.RepositoryDeleteRequest{}, err
	}
	return request, nil
}

func (s *Store) CompleteRepositoryDeleteRequest(ctx context.Context, id, reviewerID uint, reviewedAt time.Time) (model.RepositoryDeleteRequest, error) {
	if err := s.readyError(); err != nil {
		return model.RepositoryDeleteRequest{}, err
	}
	if id == 0 {
		return model.RepositoryDeleteRequest{}, ErrNotFound
	}
	if reviewedAt.IsZero() {
		reviewedAt = time.Now().UTC()
	}

	var request model.RepositoryDeleteRequest
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&request, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return fmt.Errorf("lock repository deletion request: %w", err)
		}
		if request.Status != model.DeleteRequestStatusPending {
			return ErrConflict
		}

		var upload model.Upload
		if err := tx.First(&upload, "id = ?", request.UploadID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return fmt.Errorf("get repository for approved deletion: %w", err)
		}

		if err := tx.Where("upload_id = ?", request.UploadID).Delete(&model.PenalyzeSyncState{}).Error; err != nil {
			return fmt.Errorf("delete penalyze sync state: %w", err)
		}
		if err := tx.Where("upload_id = ?", request.UploadID).Delete(&model.UploadRow{}).Error; err != nil {
			return fmt.Errorf("delete repository rows: %w", err)
		}
		if err := tx.Where("upload_id = ?", request.UploadID).Delete(&model.UploadSheet{}).Error; err != nil {
			return fmt.Errorf("delete repository sheets: %w", err)
		}
		result := tx.Delete(&model.Upload{}, "id = ?", request.UploadID)
		if result.Error != nil {
			return fmt.Errorf("delete repository: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return ErrNotFound
		}

		result = tx.Model(&model.RepositoryDeleteRequest{}).Where("id = ? AND status = ?", id, model.DeleteRequestStatusPending).Updates(map[string]any{
			"status":              model.DeleteRequestStatusCompleted,
			"reviewed_at":         reviewedAt,
			"reviewed_by_user_id": reviewerID,
		})
		if result.Error != nil {
			return fmt.Errorf("complete repository deletion request: %w", result.Error)
		}
		if result.RowsAffected == 0 {
			return ErrConflict
		}

		request.Status = model.DeleteRequestStatusCompleted
		request.ReviewedAt = &reviewedAt
		request.ReviewedByUserID = &reviewerID
		return nil
	})
	if err != nil {
		return model.RepositoryDeleteRequest{}, err
	}
	return request, nil
}

func markDeletionRequested(db *gorm.DB, uploads []model.Upload) error {
	if len(uploads) == 0 {
		return nil
	}

	type pendingUpload struct {
		UploadID string
	}
	rows := make([]pendingUpload, 0)
	if err := db.Model(&model.RepositoryDeleteRequest{}).
		Select("upload_id").
		Where("status = ?", model.DeleteRequestStatusPending).
		Find(&rows).Error; err != nil {
		return fmt.Errorf("list pending repository deletion requests: %w", err)
	}

	pending := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		pending[row.UploadID] = struct{}{}
	}
	for i := range uploads {
		_, uploads[i].DeletionRequested = pending[uploads[i].ID]
	}
	return nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func (s *Store) readyError() error {
	if s == nil {
		return errors.New("postgres store is not initialized")
	}
	if s.initErr != nil {
		return s.initErr
	}
	if s.db == nil {
		return errors.New("postgres store is not initialized")
	}
	return nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "sqlstate 23505") ||
		strings.Contains(message, "duplicate key value violates unique constraint")
}

// markPenalyzeSyncState projects the stored pending/uploaded state into git-like status.
// No sync row is stored for untracked workbooks; outdated is computed, not persisted.
func markPenalyzeSyncState(db *gorm.DB, uploads []model.Upload) error {
	if len(uploads) == 0 {
		return nil
	}
	ids := make([]string, 0, len(uploads))
	for _, upload := range uploads {
		ids = append(ids, upload.ID)
	}
	var states []model.PenalyzeSyncState
	if err := db.Where("upload_id IN ?", ids).Find(&states).Error; err != nil {
		return fmt.Errorf("list penalyze sync states: %w", err)
	}
	byID := make(map[string]model.PenalyzeSyncState, len(states))
	for _, state := range states {
		byID[state.UploadID] = state
	}
	for i := range uploads {
		upload := &uploads[i]
		upload.PenalyzeStatus = model.PenalyzeStatusUntracked
		if state, ok := byID[upload.ID]; ok {
			upload.PenalyzeMarkedPendingAt = state.MarkedPendingAt
			upload.PenalyzeUploadedAt = state.UploadedAt
			upload.PenalyzeUploadedBy = state.UploadedBy
			upload.PenalyzeImportID = state.PenalyzeImportID
			switch state.Status {
			case model.PenalyzeStatusPending:
				upload.PenalyzeStatus = model.PenalyzeStatusPending
			case model.PenalyzeStatusUploaded:
				upload.PenalyzeStatus = model.PenalyzeStatusUploaded
				// UpdatedAt is the most recent explicit sync acknowledgement.
				// Reconfirmation does not rewrite the original import time.
				if state.UploadedAt != nil && upload.UpdatedAt.After(state.UpdatedAt) {
					upload.PenalyzeStatus = model.PenalyzeStatusOutdated
				}
			}
		}
	}
	return nil
}

// ListPenalyzeSyncCandidates returns metadata including computed status, without workbook cells.
func (s *Store) ListPenalyzeSyncCandidates(ctx context.Context, status string) ([]model.Upload, error) {
	if err := s.readyError(); err != nil {
		return nil, err
	}
	switch status {
	case "", "all", model.PenalyzeStatusUntracked, model.PenalyzeStatusPending, model.PenalyzeStatusUploaded, model.PenalyzeStatusOutdated:
	default:
		return nil, fmt.Errorf("invalid penalyze status: %s", status)
	}
	uploads, err := s.ListRepositories(ctx)
	if err != nil {
		return nil, err
	}
	if status == "" || status == "all" {
		return uploads, nil
	}
	filtered := make([]model.Upload, 0)
	for _, upload := range uploads {
		if upload.PenalyzeStatus == status {
			filtered = append(filtered, upload)
		}
	}
	return filtered, nil
}

// validatePenalyzeIDs locks all requested uploads, so batch updates are atomic.
func validatePenalyzeIDs(tx *gorm.DB, ids []string) ([]string, error) {
	if len(ids) == 0 || len(ids) > 200 {
		return nil, errors.New("uploadIds must contain 1 to 200 IDs")
	}
	seen := make(map[string]bool, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil, errors.New("upload ID cannot be empty")
		}
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	var found []string
	if err := tx.Model(&model.Upload{}).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", unique).Pluck("id", &found).Error; err != nil {
		return nil, fmt.Errorf("validate upload IDs: %w", err)
	}
	existing := make(map[string]bool, len(found))
	for _, id := range found {
		existing[id] = true
	}
	missing := make([]string, 0)
	for _, id := range unique {
		if !existing[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: missing upload IDs: %s", ErrNotFound, strings.Join(missing, ", "))
	}
	return unique, nil
}

func (s *Store) MarkPenalyzePending(ctx context.Context, ids []string, by string, at time.Time) error {
	if err := s.readyError(); err != nil {
		return err
	}
	by = strings.TrimSpace(by)
	if by == "" {
		return errors.New("markedBy is required")
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		valid, err := validatePenalyzeIDs(tx, ids)
		if err != nil {
			return err
		}
		for _, id := range valid {
			state := model.PenalyzeSyncState{UploadID: id, Status: model.PenalyzeStatusPending, MarkedPendingAt: &at, MarkedPendingBy: by, UpdatedAt: at}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "upload_id"}}, DoUpdates: clause.Assignments(map[string]any{
				"status": model.PenalyzeStatusPending, "marked_pending_at": at, "marked_pending_by": by,
				"uploaded_at": nil, "uploaded_by": "", "penalyze_import_id": nil, "note": "", "updated_at": at,
			})}).Create(&state).Error; err != nil {
				return fmt.Errorf("mark penalyze pending: %w", err)
			}
		}
		return nil
	})
}

func (s *Store) MarkPenalyzeUploaded(ctx context.Context, ids []string, by string, importID *string, note string, at time.Time, expectedRevision ...*time.Time) error {
	if err := s.readyError(); err != nil {
		return err
	}
	by = strings.TrimSpace(by)
	if by == "" {
		return errors.New("markedBy is required")
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if importID != nil {
		v := strings.TrimSpace(*importID)
		if v == "" {
			importID = nil
		} else {
			importID = &v
		}
	}
	note = strings.TrimSpace(note)
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		valid, err := validatePenalyzeIDs(tx, ids)
		if err != nil {
			return err
		}
		for _, id := range valid {
			if len(expectedRevision) > 0 && expectedRevision[0] != nil {
				// The upload row is already locked by validatePenalyzeIDs. Never
				// acknowledge a newer scanner revision or overwrite another link.
				var upload model.Upload
				if err := tx.First(&upload, "id = ?", id).Error; err != nil {
					return err
				}
				var linked model.PenalyzeSyncState
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&linked, "upload_id = ?", id).Error; err != nil {
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return ErrConflict
					}
					return err
				}
				if !upload.UpdatedAt.Equal(*expectedRevision[0]) || linked.Status != model.PenalyzeStatusUploaded ||
					importID == nil || linked.PenalyzeImportID == nil || *linked.PenalyzeImportID != *importID {
					return ErrConflict
				}
				// Acknowledge only after acquiring the upload lock.
				at = time.Now()
				if upload.UpdatedAt.After(at) {
					at = upload.UpdatedAt
				}
			}
			state := model.PenalyzeSyncState{UploadID: id, Status: model.PenalyzeStatusUploaded, UploadedAt: &at, UploadedBy: by, PenalyzeImportID: importID, Note: note, UpdatedAt: at}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "upload_id"}}, DoUpdates: clause.Assignments(map[string]any{
				"status": model.PenalyzeStatusUploaded, "uploaded_at": at, "uploaded_by": by,
				"penalyze_import_id": importID, "note": note, "updated_at": at,
			})}).Create(&state).Error; err != nil {
				return fmt.Errorf("mark penalyze uploaded: %w", err)
			}
		}
		return nil
	})
}

// ReconfirmPenalyzeUploaded lets an administrator acknowledge an existing
// import after reviewing an outdated workbook. It never creates an import or
// changes its original uploaded timestamp/import ID.
func (s *Store) ReconfirmPenalyzeUploaded(ctx context.Context, id, by string, at time.Time) error {
	if err := s.readyError(); err != nil {
		return err
	}
	by = strings.TrimSpace(by)
	if by == "" {
		return errors.New("administrator identity is required")
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var upload model.Upload
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&upload, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return fmt.Errorf("load repository for reconfirmation: %w", err)
		}
		var state model.PenalyzeSyncState
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&state, "upload_id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrConflict
			}
			return fmt.Errorf("load sync status for reconfirmation: %w", err)
		}
		if state.Status != model.PenalyzeStatusUploaded || state.UploadedAt == nil || !upload.UpdatedAt.After(state.UpdatedAt) {
			return ErrConflict
		}
		// A timestamp acknowledgement clears only the currently reviewed revision.
		// Keep the original upload time, actor, and Penalyze import ID unchanged.
		if upload.UpdatedAt.After(at) {
			at = upload.UpdatedAt
		}
		note := fmt.Sprintf("Reconfirmed unchanged by %s at %s (no new Penalyze import)", by, at.UTC().Format(time.RFC3339))
		if state.Note != "" && len(note)+len(state.Note)+1 <= 4000 {
			note = state.Note + "\n" + note
		}
		if err := tx.Model(&model.PenalyzeSyncState{}).Where("upload_id = ?", id).
			UpdateColumns(map[string]any{"updated_at": at, "note": note}).Error; err != nil {
			return fmt.Errorf("reconfirm penalyze upload: %w", err)
		}
		return nil
	})
}

func (s *Store) ResetPenalyzeSync(ctx context.Context, ids []string) error {
	if err := s.readyError(); err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		valid, err := validatePenalyzeIDs(tx, ids)
		if err != nil {
			return err
		}
		if err := tx.Where("upload_id IN ?", valid).Delete(&model.PenalyzeSyncState{}).Error; err != nil {
			return fmt.Errorf("reset penalyze sync: %w", err)
		}
		return nil
	})
}
