package controller

import (
	"attendance-repository/config"
	postgres "attendance-repository/database/postgres"
	"attendance-repository/model"
	"attendance-repository/service"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type ScannerSyncController struct {
	cfg      config.Config
	store    *postgres.Store
	notifier service.Notifier
}

func NewScannerSyncController(cfg config.Config, s *postgres.Store, n service.Notifier) *ScannerSyncController {
	return &ScannerSyncController{cfg, s, n}
}
func scannerError(c *gin.Context, status int, msg string) { c.JSON(status, gin.H{"error": msg}) }
func scannerBind(c *gin.Context, v interface{}) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
	if err := c.ShouldBindJSON(v); err != nil {
		scannerError(c, 400, "invalid request body")
		return false
	}
	return true
}
func cleanScanner(s *string, max int, required bool) bool {
	*s = strings.TrimSpace(*s)
	return (!required || *s != "") && utf8.RuneCountInString(*s) <= max && !strings.ContainsRune(*s, 0)
}
func cleanOperator(o *model.Operator) bool {
	return cleanScanner(&o.LastName, 60, true) && cleanScanner(&o.GivenName, 60, true) && cleanScanner(&o.MiddleInitial, 1, false) && cleanScanner(&o.Position, 60, true)
}
func (s *ScannerSyncController) Ping(c *gin.Context) {
	c.JSON(200, gin.H{"status": "ok", "serverTime": time.Now()})
}
func (s *ScannerSyncController) RegisterDevice(c *gin.Context) {
	var v struct {
		DeviceID   string         `json:"deviceId"`
		Platform   string         `json:"platform"`
		AppVersion string         `json:"appVersion"`
		FCMToken   string         `json:"fcmToken"`
		Operator   model.Operator `json:"operator"`
	}
	if !scannerBind(c, &v) {
		return
	}
	if !cleanScanner(&v.DeviceID, 64, true) || !cleanScanner(&v.Platform, 32, false) || !cleanScanner(&v.AppVersion, 32, false) || !cleanScanner(&v.FCMToken, 4000, false) || !cleanOperator(&v.Operator) {
		scannerError(c, 400, "invalid device or operator")
		return
	}
	now := time.Now()
	d, e := s.store.UpsertScannerDevice(c.Request.Context(), model.ScannerDevice{DeviceID: v.DeviceID, Platform: v.Platform, AppVersion: v.AppVersion, FCMToken: v.FCMToken, OperatorLastName: v.Operator.LastName, OperatorGivenName: v.Operator.GivenName, OperatorMiddleInitial: v.Operator.MiddleInitial, OperatorPosition: v.Operator.Position, LastSeenAt: now})
	if e != nil {
		scannerError(c, 500, "device registration failed")
		return
	}
	c.JSON(200, gin.H{"device": d, "serverTime": now})
}
func (s *ScannerSyncController) StartBatch(c *gin.Context) {
	var v struct {
		DeviceID       string         `json:"deviceId"`
		BatchID        string         `json:"batchId"`
		UploadCollege  string         `json:"uploadCollege"`
		SchoolYearID   string         `json:"schoolYearId"`
		SchoolYearName string         `json:"schoolYearName"`
		Semester       string         `json:"semester"`
		TotalRecords   int            `json:"totalRecords"`
		TotalDeletions int            `json:"totalDeletions"`
		Operator       model.Operator `json:"operator"`
	}
	if !scannerBind(c, &v) {
		return
	}
	if !cleanScanner(&v.UploadCollege, 255, true) {
		scannerError(c, 400, "select a valid upload college")
		return
	}
	schoolYearID, yearErr := uuid.Parse(v.SchoolYearID)
	if yearErr != nil || len(v.SchoolYearID) != 36 || (v.Semester != "first_semester" && v.Semester != "second_semester") || !cleanScanner(&v.SchoolYearName, 64, true) {
		scannerError(c, 400, "select a valid school year and semester")
		return
	}
	v.SchoolYearID = schoolYearID.String()
	_, e := uuid.Parse(v.BatchID)
	if e != nil || !cleanScanner(&v.DeviceID, 64, true) || !cleanOperator(&v.Operator) || v.TotalRecords < 0 || v.TotalDeletions < 0 {
		scannerError(c, 400, "invalid batch")
		return
	}
	if _, e = s.store.GetScannerDevice(c.Request.Context(), v.DeviceID); e != nil {
		scannerError(c, 404, "device not registered")
		return
	}
	periods, status, err := fetchPenalyzeSchoolYears(c.Request.Context(), s.cfg)
	if err != nil {
		scannerError(c, status, err.Error())
		return
	}
	matched := false
	for _, period := range periods {
		if period.ID == v.SchoolYearID && period.Semester == v.Semester {
			matched = true
			break
		}
	}
	if !matched {
		scannerError(c, 400, "select a valid school year and semester")
		return
	}
	b, e := s.store.StartScannerBatch(c.Request.Context(), model.ScannerSyncBatch{ID: v.BatchID, DeviceID: v.DeviceID, UploadCollege: v.UploadCollege, SchoolYearID: v.SchoolYearID, SchoolYearName: v.SchoolYearName, Semester: v.Semester, Status: "in_progress", TotalRecords: v.TotalRecords, TotalDeletions: v.TotalDeletions, SyncedByLastName: v.Operator.LastName, SyncedByGivenName: v.Operator.GivenName, SyncedByMiddleInitial: v.Operator.MiddleInitial, SyncedByPosition: v.Operator.Position, StartedAt: time.Now()})
	if e != nil {
		scannerError(c, 409, "batch could not be started")
		return
	}
	if b.UploadCollege != v.UploadCollege {
		scannerError(c, 409, "batch already belongs to a different upload college")
		return
	}
	if b.SchoolYearID != v.SchoolYearID || b.Semester != v.Semester {
		scannerError(c, 409, "batch already belongs to a different school year or semester")
		return
	}
	c.JSON(201, gin.H{"batch": b})
}

type scannerRecordInput struct {
	ClientScanID  string          `json:"clientScanId"`
	EventClientID string          `json:"eventClientId"`
	EventTitle    string          `json:"eventTitle"`
	EventStartAt  *time.Time      `json:"eventStartAt"`
	EventEndAt    *time.Time      `json:"eventEndAt"`
	StudentID     string          `json:"studentId"`
	Name          string          `json:"name"`
	YearLevel     string          `json:"yearLevel"`
	College       string          `json:"college"`
	Program       string          `json:"program"`
	Institution   string          `json:"institution"`
	ScannedAt     time.Time       `json:"scannedAt"`
	Source        string          `json:"source"`
	QRRaw         string          `json:"qrRaw"`
	ScannedBy     *model.Operator `json:"scannedBy"`
}

func (s *ScannerSyncController) UploadRecords(c *gin.Context) {
	var v struct {
		DeviceID  string                  `json:"deviceId"`
		Operator  model.Operator          `json:"operator"`
		Records   []json.RawMessage       `json:"records"`
		Deletions []model.ScannerDeletion `json:"deletions"`
	}
	if !scannerBind(c, &v) {
		return
	}
	if !cleanScanner(&v.DeviceID, 64, true) || !cleanOperator(&v.Operator) || len(v.Records) > 100 || len(v.Deletions) > 100 {
		scannerError(c, 400, "invalid chunk")
		return
	}
	for i := range v.Deletions {
		d := &v.Deletions[i]
		if !cleanScanner(&d.ClientScanID, 64, true) || !cleanScanner(&d.EventClientID, 255, true) || !cleanScanner(&d.StudentID, 255, true) {
			scannerError(c, 400, "invalid deletion")
			return
		}
	}
	ctx := c.Request.Context()
	batchID := c.Param("batchId")
	now := time.Now()
	results := []postgres.UpsertResult{}
	records := []model.ScannerAttendanceRecord{}
	// A true value means the upload contains incoming records, not just deletions.
	affected := map[string]bool{}
	deleted := []string{}
	ids := []string{}
	for _, raw := range v.Records {
		var input scannerRecordInput
		err := json.Unmarshal(raw, &input)
		r := model.ScannerAttendanceRecord{ClientScanID: input.ClientScanID, EventClientID: input.EventClientID, EventTitle: input.EventTitle, EventStartAt: input.EventStartAt, EventEndAt: input.EventEndAt, StudentID: input.StudentID, Name: input.Name, YearLevel: input.YearLevel, College: input.College, Program: input.Program, Institution: input.Institution, ScannedAt: input.ScannedAt, Source: input.Source, QRRaw: input.QRRaw}
		op := input.ScannedBy
		if op == nil {
			op = &v.Operator
		}
		valid := err == nil && cleanScanner(&r.ClientScanID, 64, true) && cleanScanner(&r.EventClientID, 255, true) && cleanScanner(&r.EventTitle, 255, true) && cleanScanner(&r.StudentID, 255, true) && !r.ScannedAt.IsZero() && cleanOperator(op)
		for _, p := range []*string{&r.Name, &r.YearLevel, &r.College, &r.Program, &r.Institution} {
			if !cleanScanner(p, 255, false) {
				valid = false
			}
		}
		if !cleanScanner(&r.Source, 32, false) || !cleanScanner(&r.QRRaw, 4000, false) {
			valid = false
		}
		if service.SanitizeFilenameText(r.EventTitle) == "" || (r.EventStartAt != nil && r.EventEndAt != nil && r.EventEndAt.Before(*r.EventStartAt)) {
			valid = false
		}
		if !valid {
			results = append(results, postgres.UpsertResult{ClientScanID: r.ClientScanID, Status: "rejected", Error: "invalid attendance record"})
			continue
		}
		r.ScannedByLastName = op.LastName
		r.ScannedByGivenName = op.GivenName
		r.ScannedByMiddleInitial = op.MiddleInitial
		r.ScannedByPosition = op.Position
		records = append(records, r)
		affected[postgres.ScannerUploadID(v.DeviceID, r.EventClientID)] = true
	}
	missingCollege := errors.New("batch has no upload college; start a new sync")
	missingSchoolYear := errors.New("batch has no school year; start a new sync")
	err := s.store.ScannerTransaction(ctx, v.DeviceID, func(tx *postgres.Store) error {
		b, e := tx.GetScannerBatch(ctx, batchID, v.DeviceID)
		if e != nil || b.Status != "in_progress" {
			return errors.New("batch not active")
		}
		if b.UploadCollege == "" {
			return missingCollege
		}
		if b.SchoolYearID == "" {
			return missingSchoolYear
		}
		var a []string
		deleted, a, e = tx.DeleteScannerRecords(ctx, v.DeviceID, v.Deletions)
		if e != nil {
			return e
		}
		for _, id := range a {
			if _, exists := affected[id]; !exists {
				affected[id] = false
			}
		}
		up, e := tx.UpsertScannerRecords(ctx, v.DeviceID, batchID, v.Operator, records, now)
		if e != nil {
			return e
		}
		results = append(results, up...)
		for id, hasRecords := range affected {
			if e = tx.RebuildScannerUpload(ctx, id, b.UploadCollege, b.SchoolYearID, b.Semester, !hasRecords, s.cfg.Location, v.Operator); e != nil {
				return e
			}
			ids = append(ids, id)
		}
		return tx.TouchScannerDevice(ctx, v.DeviceID, now)
	})
	if errors.Is(err, missingCollege) {
		scannerError(c, 409, missingCollege.Error())
		return
	}
	if errors.Is(err, missingSchoolYear) {
		scannerError(c, 409, missingSchoolYear.Error())
		return
	}
	if err != nil {
		scannerError(c, 500, "chunk could not be saved")
		return
	}
	c.JSON(200, gin.H{"results": results, "deleted": deleted, "uploadIds": ids, "serverTime": now})
}
func (s *ScannerSyncController) CompleteBatch(c *gin.Context) {
	var v struct {
		DeviceID     string `json:"deviceId"`
		Created      int    `json:"created"`
		Updated      int    `json:"updated"`
		Failed       int    `json:"failed"`
		Deleted      int    `json:"deleted"`
		ErrorMessage string `json:"errorMessage"`
	}
	if !scannerBind(c, &v) {
		return
	}
	if v.Created < 0 || v.Updated < 0 || v.Failed < 0 || v.Deleted < 0 {
		scannerError(c, 400, "invalid totals")
		return
	}
	ctx := c.Request.Context()
	b, e := s.store.GetScannerBatch(ctx, c.Param("batchId"), v.DeviceID)
	if e != nil {
		scannerError(c, 404, "batch not found")
		return
	}
	if b.CompletedAt != nil {
		c.JSON(200, gin.H{"batch": b})
		return
	}
	now := time.Now()
	b.CompletedAt = &now
	b.Created = v.Created
	b.Updated = v.Updated
	b.Failed = v.Failed
	b.Deleted = v.Deleted
	b.ErrorMessage = v.ErrorMessage
	b.Status = "completed"
	ok := v.Created + v.Updated + v.Deleted
	if v.Failed > 0 || v.ErrorMessage != "" {
		b.Status = "failed"
		if ok > 0 {
			b.Status = "partial"
		}
	}
	if e = s.store.CompleteScannerBatch(ctx, b); e != nil {
		scannerError(c, 500, "batch completion failed")
		return
	}
	c.JSON(200, gin.H{"batch": b})
	go s.notify(b)
}
func (s *ScannerSyncController) notify(b model.ScannerSyncBatch) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d, e := s.store.GetScannerDevice(ctx, b.DeviceID)
	if e != nil || d.FCMToken == "" {
		return
	}
	n := service.SyncNotification{Title: "Attendance sync complete", Body: fmt.Sprintf("%d record(s) synced to Attendance Repository by %s.", b.Created+b.Updated, service.OperatorName(model.Operator{LastName: b.SyncedByLastName, GivenName: b.SyncedByGivenName, MiddleInitial: b.SyncedByMiddleInitial})), Data: map[string]string{"type": "sync_status", "batchId": b.ID, "status": b.Status, "created": strconv.Itoa(b.Created), "updated": strconv.Itoa(b.Updated), "failed": strconv.Itoa(b.Failed), "deleted": strconv.Itoa(b.Deleted)}}
	if b.Status == "partial" {
		n.Title = "Attendance sync finished with issues"
		n.Body = fmt.Sprintf("%d synced, %d failed. Open the app to retry.", b.Created+b.Updated, b.Failed)
	} else if b.Status == "failed" {
		n.Title = "Attendance sync failed"
		n.Body = b.ErrorMessage
		if n.Body == "" {
			n.Body = "No records were synced. Open the app to retry."
		}
	}
	if errors.Is(s.notifier.SendSyncStatus(ctx, d.FCMToken, n), service.ErrUnregisteredToken) {
		_ = s.store.ClearScannerDeviceToken(ctx, d.DeviceID, d.FCMToken)
	}
}
func (s *ScannerSyncController) DeviceStatus(c *gin.Context) {
	ctx := c.Request.Context()
	id := c.Param("deviceId")
	d, e := s.store.GetScannerDevice(ctx, id)
	if e != nil {
		scannerError(c, 404, "device not found")
		return
	}
	b, count, e := s.store.ScannerDeviceStatus(ctx, id)
	if e != nil {
		scannerError(c, 500, "status unavailable")
		return
	}
	c.JSON(200, gin.H{"device": d, "lastBatch": b, "recordCount": count})
}
