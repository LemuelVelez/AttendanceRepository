package model

import "time"

const (
	AdminRole           = "admin"
	UploadSourceUpload  = "upload"
	UploadSourceScanner = "scanner"

	DeleteRequestStatusPending   = "pending"
	DeleteRequestStatusRejected  = "rejected"
	DeleteRequestStatusCompleted = "completed"

	PenalyzeStatusUntracked = "untracked"
	PenalyzeStatusPending   = "pending"
	PenalyzeStatusUploaded  = "uploaded"
	PenalyzeStatusOutdated  = "outdated"
)

type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Email        string    `gorm:"uniqueIndex;size:255;not null" json:"email"`
	PasswordHash string    `gorm:"size:255;not null" json:"-"`
	Role         string    `gorm:"size:32;not null;default:admin" json:"role"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Upload struct {
	Source                  string        `gorm:"size:16;not null;default:upload" json:"source"`
	ID                      string        `gorm:"primaryKey;size:36" json:"id"`
	OriginalName            string        `gorm:"size:255;not null" json:"originalName"`
	RepresentativeName      string        `gorm:"size:255;not null" json:"representativeName"`
	College                 string        `gorm:"size:255;index;not null" json:"college"`
	UploadedAt              time.Time     `gorm:"index;not null" json:"uploadedAt"`
	EventAt                 *time.Time    `gorm:"index" json:"eventAt"`
	SchoolYear              string        `gorm:"size:9;index;not null;default:''" json:"schoolYear"`
	SchoolYearID            string        `gorm:"size:36;index;not null;default:''" json:"schoolYearId"`
	Semester                string        `gorm:"size:16;not null;default:''" json:"semester"`
	UpdatedAt               time.Time     `json:"updatedAt"`
	SizeBytes               int64         `gorm:"not null" json:"sizeBytes"`
	SheetCount              int           `gorm:"not null" json:"sheetCount"`
	RowCount                int           `gorm:"not null" json:"rowCount"`
	DeletionRequested       bool          `gorm:"-" json:"deletionRequested"`
	PenalyzeStatus          string        `gorm:"-" json:"penalyzeStatus"`
	PenalyzeMarkedPendingAt *time.Time    `gorm:"-" json:"penalyzeMarkedPendingAt"`
	PenalyzeUploadedAt      *time.Time    `gorm:"-" json:"penalyzeUploadedAt"`
	PenalyzeImportID        *string       `gorm:"-" json:"penalyzeImportId"`
	PenalyzeUploadedBy      string        `gorm:"-" json:"penalyzeUploadedBy"`
	Sheets                  []UploadSheet `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Rows                    []UploadRow   `gorm:"constraint:OnDelete:CASCADE" json:"-"`
}

type PenalyzeSyncState struct {
	UploadID         string     `gorm:"primaryKey;size:36;not null" json:"uploadId"`
	Status           string     `gorm:"size:16;index;not null" json:"status"`
	MarkedPendingAt  *time.Time `json:"markedPendingAt"`
	MarkedPendingBy  string     `gorm:"size:255" json:"markedPendingBy"`
	UploadedAt       *time.Time `json:"uploadedAt"`
	UploadedBy       string     `gorm:"size:255" json:"uploadedBy"`
	PenalyzeImportID *string    `gorm:"size:36" json:"penalyzeImportId"`
	Note             string     `gorm:"type:text" json:"note"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type RepositoryDeleteRequest struct {
	ID               uint       `gorm:"primaryKey" json:"id"`
	UploadID         string     `gorm:"size:36;index;not null" json:"uploadId"`
	RequesterName    string     `gorm:"size:255;not null" json:"requesterName"`
	RequesterOffice  string     `gorm:"size:255;not null" json:"requesterOffice"`
	OriginalName     string     `gorm:"size:255;not null" json:"originalName"`
	College          string     `gorm:"size:255;not null" json:"college"`
	UploadedAt       time.Time  `gorm:"not null" json:"uploadedAt"`
	Reason           string     `gorm:"type:text;not null" json:"reason"`
	Status           string     `gorm:"size:16;index;not null" json:"status"`
	RequestedAt      time.Time  `gorm:"index;not null" json:"requestedAt"`
	ReviewedAt       *time.Time `json:"reviewedAt"`
	ReviewedByUserID *uint      `gorm:"index" json:"reviewedByUserId"`
}

type UploadSheet struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	UploadID    string    `gorm:"size:36;index;not null" json:"uploadId"`
	Name        string    `gorm:"size:255;not null" json:"name"`
	Position    int       `gorm:"not null" json:"position"`
	HeadersJSON string    `gorm:"type:text;not null" json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
}

type UploadRow struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UploadID  string    `gorm:"size:36;index;not null" json:"uploadId"`
	SheetName string    `gorm:"size:255;index;not null" json:"sheetName"`
	RowNumber int       `gorm:"not null" json:"rowNumber"`
	DataJSON  string    `gorm:"type:text;not null" json:"-"`
	CreatedAt time.Time `json:"createdAt"`
}

type WorkbookSheet struct {
	Name    string              `json:"name"`
	Headers []string            `json:"headers"`
	Rows    []map[string]string `json:"rows"`
}

type ParsedWorkbook struct {
	Sheets   []WorkbookSheet `json:"sheets"`
	RowCount int             `json:"rowCount"`
}

type PreviewManifest struct {
	ID                 string         `json:"id"`
	OriginalName       string         `json:"originalName"`
	RepresentativeName string         `gorm:"size:255" json:"representativeName"`
	College            string         `json:"college"`
	SizeBytes          int64          `json:"sizeBytes"`
	CreatedAt          time.Time      `json:"createdAt"`
	Workbook           ParsedWorkbook `json:"workbook"`
}

type ScannerDevice struct {
	DeviceID              string     `gorm:"primaryKey;size:64" json:"deviceId"`
	Platform              string     `gorm:"size:32" json:"platform"`
	AppVersion            string     `gorm:"size:32" json:"appVersion"`
	FCMToken              string     `gorm:"type:text" json:"-"`
	OperatorLastName      string     `gorm:"size:255" json:"operatorLastName"`
	OperatorGivenName     string     `gorm:"size:255" json:"operatorGivenName"`
	OperatorMiddleInitial string     `gorm:"size:8" json:"operatorMiddleInitial"`
	OperatorPosition      string     `gorm:"size:255" json:"operatorPosition"`
	LastSeenAt            time.Time  `json:"lastSeenAt"`
	LastSyncAt            *time.Time `json:"lastSyncAt"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
}

type ScannerSyncBatch struct {
	UploadCollege         string     `gorm:"size:255;not null;default:''" json:"uploadCollege"`
	SchoolYearID          string     `gorm:"size:36;not null;default:''" json:"schoolYearId"`
	SchoolYearName        string     `gorm:"size:64;not null;default:''" json:"schoolYearName"`
	Semester              string     `gorm:"size:16;not null;default:''" json:"semester"`
	ID                    string     `gorm:"primaryKey;size:36" json:"id"` // client batchId (uuid)
	DeviceID              string     `gorm:"size:64;index;not null" json:"deviceId"`
	Status                string     `gorm:"size:16;index;not null" json:"status"` // in_progress|completed|partial|failed
	TotalRecords          int        `json:"totalRecords"`
	TotalDeletions        int        `json:"totalDeletions"`
	Created               int        `json:"created"`
	Updated               int        `json:"updated"`
	Failed                int        `json:"failed"`
	Deleted               int        `json:"deleted"`
	SyncedByLastName      string     `gorm:"size:255" json:"syncedByLastName"`
	SyncedByGivenName     string     `gorm:"size:255" json:"syncedByGivenName"`
	SyncedByMiddleInitial string     `gorm:"size:8" json:"syncedByMiddleInitial"`
	SyncedByPosition      string     `gorm:"size:255" json:"syncedByPosition"`
	ErrorMessage          string     `gorm:"type:text" json:"errorMessage"`
	StartedAt             time.Time  `json:"startedAt"`
	CompletedAt           *time.Time `json:"completedAt"`
}

type ScannerAttendanceRecord struct {
	ID            string     `gorm:"primaryKey;size:36" json:"id"`
	DeviceID      string     `gorm:"size:64;not null;uniqueIndex:idx_scanner_record_natural,priority:1" json:"deviceId"`
	EventClientID string     `gorm:"size:255;not null;uniqueIndex:idx_scanner_record_natural,priority:2" json:"eventClientId"`
	StudentID     string     `gorm:"size:255;not null;uniqueIndex:idx_scanner_record_natural,priority:3" json:"studentId"`
	ClientScanID  string     `gorm:"size:64;index;not null" json:"clientScanId"`
	UploadID      string     `gorm:"size:36;index;not null" json:"uploadId"`
	BatchID       string     `gorm:"size:36;index" json:"batchId"`
	EventTitle    string     `gorm:"size:255;not null" json:"eventTitle"`
	EventStartAt  *time.Time `json:"eventStartAt"`
	EventEndAt    *time.Time `json:"eventEndAt"`
	Name          string     `gorm:"size:255" json:"name"`
	YearLevel     string     `gorm:"size:255" json:"yearLevel"`
	College       string     `gorm:"size:255" json:"college"`
	Program       string     `gorm:"size:255" json:"program"`
	Institution   string     `gorm:"size:255" json:"institution"`
	ScannedAt     time.Time  `gorm:"index;not null" json:"scannedAt"`
	Source        string     `gorm:"size:32" json:"source"`
	QRRaw         string     `gorm:"type:text" json:"qrRaw"`

	ScannedByLastName      string `gorm:"size:255" json:"scannedByLastName"`
	ScannedByGivenName     string `gorm:"size:255" json:"scannedByGivenName"`
	ScannedByMiddleInitial string `gorm:"size:8" json:"scannedByMiddleInitial"`
	ScannedByPosition      string `gorm:"size:255" json:"scannedByPosition"`

	SyncedByLastName      string    `gorm:"size:255" json:"syncedByLastName"`
	SyncedByGivenName     string    `gorm:"size:255" json:"syncedByGivenName"`
	SyncedByMiddleInitial string    `gorm:"size:8" json:"syncedByMiddleInitial"`
	SyncedByPosition      string    `gorm:"size:255" json:"syncedByPosition"`
	SyncedAt              time.Time `json:"syncedAt"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

type Operator struct {
	LastName      string `json:"lastName"`
	GivenName     string `json:"givenName"`
	MiddleInitial string `json:"middleInitial"`
	Position      string `json:"position"`
}

type ScannerDeletion struct {
	ClientScanID  string `json:"clientScanId"`
	EventClientID string `json:"eventClientId"`
	StudentID     string `json:"studentId"`
}
