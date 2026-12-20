package postgres

import (
	"attendance-repository/model"
	"attendance-repository/service"
	"context"
	"errors"
	"reflect"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"time"
)

type UpsertResult struct {
	ClientScanID string `json:"clientScanId"`
	Status       string `json:"status"`
	RecordID     string `json:"recordId,omitempty"`
	Error        string `json:"error,omitempty"`
}

func ScannerUploadID(device, event string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("ssg-scanner|"+device+"|"+event)).String()
}
func (s *Store) UpsertScannerDevice(ctx context.Context, d model.ScannerDevice) (model.ScannerDevice, error) {
	err := s.db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)}).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "device_id"}}, DoUpdates: clause.AssignmentColumns([]string{"platform", "app_version", "fcm_token", "operator_last_name", "operator_given_name", "operator_middle_initial", "operator_position", "last_seen_at", "updated_at"})}).Create(&d).Error
	if err != nil {
		return d, err
	}
	return s.GetScannerDevice(ctx, d.DeviceID)
}
func (s *Store) GetScannerDevice(ctx context.Context, id string) (d model.ScannerDevice, err error) {
	err = s.db.WithContext(ctx).First(&d, "device_id = ?", id).Error
	return
}
func (s *Store) ClearScannerDeviceToken(ctx context.Context, id, token string) error {
	return s.db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)}).Model(&model.ScannerDevice{}).Where("device_id = ? AND fcm_token = ?", id, token).Update("fcm_token", "").Error
}
func (s *Store) StartScannerBatch(ctx context.Context, b model.ScannerSyncBatch) (model.ScannerSyncBatch, error) {
	err := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&b).Error
	if err != nil {
		return b, err
	}
	return s.GetScannerBatch(ctx, b.ID, b.DeviceID)
}
func (s *Store) GetScannerBatch(ctx context.Context, id, device string) (b model.ScannerSyncBatch, err error) {
	err = s.db.WithContext(ctx).First(&b, "id = ? AND device_id = ?", id, device).Error
	return
}
func (s *Store) CompleteScannerBatch(ctx context.Context, b model.ScannerSyncBatch) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.ScannerSyncBatch{}).Where("id = ? AND device_id = ?", b.ID, b.DeviceID).Updates(map[string]interface{}{"status": b.Status, "created": b.Created, "updated": b.Updated, "failed": b.Failed, "deleted": b.Deleted, "error_message": b.ErrorMessage, "completed_at": b.CompletedAt}).Error; err != nil {
			return err
		}
		return tx.Model(&model.ScannerDevice{}).Where("device_id = ?", b.DeviceID).Updates(map[string]interface{}{"last_sync_at": b.CompletedAt, "last_seen_at": b.CompletedAt}).Error
	})
}
func (s *Store) UpsertScannerRecords(ctx context.Context, deviceID, batchID string, syncedBy model.Operator, records []model.ScannerAttendanceRecord, now time.Time) (results []UpsertResult, err error) {
	results = make([]UpsertResult, 0, len(records))
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		created, updated := 0, 0
		for _, r := range records {
			var old model.ScannerAttendanceRecord
			e := tx.Where("device_id = ? AND event_client_id = ? AND student_id = ?", deviceID, r.EventClientID, r.StudentID).First(&old).Error
			status := "updated"
			if errors.Is(e, gorm.ErrRecordNotFound) {
				status = "created"
				r.ID = uuid.NewString()
				r.CreatedAt = now
				created++
			} else if e != nil {
				return e
			} else {
				r.ID = old.ID
				r.CreatedAt = old.CreatedAt
				updated++
			}
			r.DeviceID = deviceID
			r.BatchID = batchID
			r.UploadID = ScannerUploadID(deviceID, r.EventClientID)
			r.SyncedAt = now
			r.UpdatedAt = now
			r.SyncedByLastName = syncedBy.LastName
			r.SyncedByGivenName = syncedBy.GivenName
			r.SyncedByMiddleInitial = syncedBy.MiddleInitial
			r.SyncedByPosition = syncedBy.Position
			if e = tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "device_id"}, {Name: "event_client_id"}, {Name: "student_id"}}, DoUpdates: clause.AssignmentColumns([]string{"client_scan_id", "upload_id", "batch_id", "event_title", "event_start_at", "event_end_at", "name", "year_level", "college", "program", "institution", "scanned_at", "source", "qr_raw", "scanned_by_last_name", "scanned_by_given_name", "scanned_by_middle_initial", "scanned_by_position", "synced_by_last_name", "synced_by_given_name", "synced_by_middle_initial", "synced_by_position", "synced_at", "updated_at"})}).Create(&r).Error; e != nil {
				return e
			}
			results = append(results, UpsertResult{ClientScanID: r.ClientScanID, Status: status, RecordID: r.ID})
		}
		return tx.Model(&model.ScannerSyncBatch{}).Where("id = ? AND device_id = ?", batchID, deviceID).Updates(map[string]interface{}{"created": gorm.Expr("created + ?", created), "updated": gorm.Expr("updated + ?", updated)}).Error
	})
	return
}
func (s *Store) DeleteScannerRecords(ctx context.Context, deviceID string, deletions []model.ScannerDeletion) (deleted, affected []string, err error) {
	deleted = []string{}
	affected = []string{}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, d := range deletions {
			if e := tx.Where("device_id = ? AND event_client_id = ? AND student_id = ? AND client_scan_id = ?", deviceID, d.EventClientID, d.StudentID, d.ClientScanID).Delete(&model.ScannerAttendanceRecord{}).Error; e != nil {
				return e
			}
			deleted = append(deleted, d.ClientScanID)
			affected = append(affected, ScannerUploadID(deviceID, d.EventClientID))
		}
		return nil
	})
	return
}
func (s *Store) ListScannerRecordsByUpload(ctx context.Context, id string) (rows []model.ScannerAttendanceRecord, err error) {
	err = s.db.WithContext(ctx).Where("upload_id = ?", id).Order("scanned_at ASC, id ASC").Find(&rows).Error
	return
}
func (s *Store) RebuildScannerUpload(ctx context.Context, id, college, schoolYearID, semester string, preserveCollege bool, loc *time.Location, operators ...model.Operator) error {
	rows, err := s.ListScannerRecordsByUpload(ctx, id)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if e := tx.Where("upload_id = ?", id).Delete(&model.PenalyzeSyncState{}).Error; e != nil {
				return e
			}
			if e := tx.Where("upload_id = ?", id).Delete(&model.UploadRow{}).Error; e != nil {
				return e
			}
			if e := tx.Where("upload_id = ?", id).Delete(&model.UploadSheet{}).Error; e != nil {
				return e
			}
			if e := tx.Where("id = ? AND source = ?", id, model.UploadSourceScanner).Delete(&model.Upload{}).Error; e != nil {
				return e
			}
			return tx.Model(&model.RepositoryDeleteRequest{}).Where("upload_id = ? AND status = ?", id, model.DeleteRequestStatusPending).Updates(map[string]interface{}{"status": model.DeleteRequestStatusCompleted, "reviewed_at": time.Now()}).Error
		})
	}
	latest := rows[0]
	earliestScan := rows[0].ScannedAt
	var earliestEvent *time.Time
	for _, r := range rows {
		if r.SyncedAt.After(latest.SyncedAt) {
			latest = r
		}
		if r.ScannedAt.Before(earliestScan) {
			earliestScan = r.ScannedAt
		}
		if r.EventStartAt != nil && (earliestEvent == nil || r.EventStartAt.Before(*earliestEvent)) {
			earliestEvent = r.EventStartAt
		}
	}
	eventAt := earliestScan
	if earliestEvent != nil {
		eventAt = *earliestEvent
	}
	schoolYear := service.SchoolYearForTime(eventAt, loc)
	op := service.SyncedOperator(latest)
	if len(operators) > 0 {
		op = operators[0]
	}
	rep := service.OperatorName(op) + " (" + op.Position + ")"
	name, err := service.BuildRepositoryFilename(latest.EventTitle, rep)
	if err != nil {
		return err
	}
	now := time.Now()
	workbook := service.BuildScannerWorkbook(rows, loc)
	if len(operators) > 0 {
		summary := workbook.Sheets[0].Rows[0]
		summary["Synced By"] = service.OperatorName(op)
		summary["SSG Position"] = op.Position
		if loc == nil {
			loc = time.UTC
		}
		summary["Last Synced At"] = now.In(loc).Format("Jan 2, 2006 3:04 PM")
	}
	book, err := service.NormalizeWorkbook(workbook.Sheets)
	if err != nil {
		return err
	}
	data, err := service.BuildWorkbook(book.Sheets)
	if err != nil {
		return err
	}
	uploaded := now
	var previous model.Upload
	err = s.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&previous, "id = ?", id).Error
	if err == nil {
		uploaded = previous.UploadedAt
		// Deletion-only rebuilds must not move a previously uploaded workbook.
		if preserveCollege {
			college = previous.College
			schoolYearID = previous.SchoolYearID
			semester = previous.Semester
		}
		_, stored, err := s.GetRepository(ctx, id)
		if err != nil {
			return err
		}
		if previous.College == college && previous.SchoolYearID == schoolYearID && previous.Semester == semester && previous.OriginalName == name && scannerWorkbookRowsEqual(stored, book) {
			// Retry-only sync metadata can change without changing attendance.
			// Retain the acknowledged revision while saving the latest sync details.
			now = previous.UpdatedAt
			// A metadata-only correction must not replace workbook rows or advance its revision.
			if reflect.DeepEqual(stored, book) && (previous.EventAt == nil || !previous.EventAt.Equal(eventAt) || previous.SchoolYear != schoolYear) {
				return s.db.WithContext(ctx).Model(&model.Upload{}).Where("id = ?", id).
					UpdateColumns(map[string]interface{}{"event_at": eventAt, "school_year": schoolYear, "school_year_id": schoolYearID, "semester": semester}).Error
			}
		} else {
			// Set the revision after locking the upload, not before a concurrent acknowledgement.
			now = time.Now()
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return s.SaveRepository(ctx, model.Upload{ID: id, OriginalName: name, RepresentativeName: rep, College: college, Source: model.UploadSourceScanner, UploadedAt: uploaded, EventAt: &eventAt, SchoolYear: schoolYear, SchoolYearID: schoolYearID, Semester: semester, UpdatedAt: now, SizeBytes: int64(len(data)), SheetCount: len(book.Sheets), RowCount: book.RowCount}, book)
}
// Compare the normalized workbook, excluding transport-only sync metadata.
func scannerWorkbookRowsEqual(a, b model.ParsedWorkbook) bool {
	if a.RowCount != b.RowCount || len(a.Sheets) != len(b.Sheets) {
		return false
	}
	for i, sheet := range a.Sheets {
		other := b.Sheets[i]
		if sheet.Name != other.Name || !reflect.DeepEqual(sheet.Headers, other.Headers) || len(sheet.Rows) != len(other.Rows) {
			return false
		}
		for j, row := range sheet.Rows {
			for _, header := range sheet.Headers {
				if (sheet.Name == "Summary" && (header == "Last Synced At" || header == "Synced By" || header == "SSG Position")) ||
					(sheet.Name == "RawScans" && (header == "Synced At" || header == "Synced By" || header == "Synced By Position")) {
					continue
				}
				if row[header] != other.Rows[j][header] {
					return false
				}
			}
		}
	}
	return true
}

func (s *Store) ScannerDeviceStatus(ctx context.Context, id string) (*model.ScannerSyncBatch, int64, error) {
	var b model.ScannerSyncBatch
	var count int64
	err := s.db.WithContext(ctx).Where("device_id = ?", id).Order("started_at DESC").First(&b).Error
	var last *model.ScannerSyncBatch
	if err == nil {
		last = &b
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, 0, err
	}
	err = s.db.WithContext(ctx).Model(&model.ScannerAttendanceRecord{}).Where("device_id = ?", id).Count(&count).Error
	return last, count, err
}
func (s *Store) TouchScannerDevice(ctx context.Context, id string, now time.Time) error {
	return s.db.WithContext(ctx).Model(&model.ScannerDevice{}).Where("device_id = ?", id).Update("last_seen_at", now).Error
}

// Serialize chunks for the same device across server instances and commit raw records and workbooks together.
func (s *Store) ScannerTransaction(ctx context.Context, device string, fn func(*Store) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", device).Error; err != nil {
			return err
		}
		return fn(&Store{db: tx})
	})
}
