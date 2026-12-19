package service

import (
	"attendance-repository/model"
	"strconv"
	"strings"
	"time"
)

func OperatorName(o model.Operator) string {
	name := o.LastName + ", " + o.GivenName
	if mi := strings.TrimSpace(o.MiddleInitial); mi != "" {
		name += " " + strings.TrimSuffix(mi, ".") + "."
	}
	return name
}
func ScannedOperator(r model.ScannerAttendanceRecord) model.Operator {
	return model.Operator{LastName: r.ScannedByLastName, GivenName: r.ScannedByGivenName, MiddleInitial: r.ScannedByMiddleInitial, Position: r.ScannedByPosition}
}
func SyncedOperator(r model.ScannerAttendanceRecord) model.Operator {
	return model.Operator{LastName: r.SyncedByLastName, GivenName: r.SyncedByGivenName, MiddleInitial: r.SyncedByMiddleInitial, Position: r.SyncedByPosition}
}
func BuildScannerWorkbook(records []model.ScannerAttendanceRecord, loc *time.Location) model.ParsedWorkbook {
	if loc == nil {
		loc = time.UTC
	}
	date := func(t *time.Time) string {
		if t == nil || t.IsZero() {
			return ""
		}
		return t.In(loc).Format("Jan 2, 2006 3:04 PM")
	}
	sheets := []model.WorkbookSheet{
		{Name: "Summary", Headers: []string{"Event", "Event Start", "Event End", "Total Present", "Device ID", "Synced By", "SSG Position", "Last Synced At"}},
		{Name: "StudentTotals", Headers: []string{"Student ID", "Name", "Year Level", "College", "Program", "Institution", "First Scan At", "Scanned By", "Scanned By Position"}},
		{Name: "RawScans", Headers: []string{"Scanned At", "Student ID", "Name", "Year Level", "College", "Program", "Institution", "Source", "Scanned By", "Scanned By Position", "Synced By", "Synced By Position", "Synced At", "Client Scan ID"}},
	}
	appendRow := func(i int, values ...string) {
		row := map[string]string{}
		for j, h := range sheets[i].Headers {
			row[h] = values[j]
		}
		sheets[i].Rows = append(sheets[i].Rows, row)
	}
	if len(records) == 0 {
		return model.ParsedWorkbook{Sheets: sheets}
	}
	latest := records[0]
	for _, r := range records {
		if r.SyncedAt.After(latest.SyncedAt) {
			latest = r
		}
		scanned := OperatorName(ScannedOperator(r))
		synced := OperatorName(SyncedOperator(r))
		appendRow(1, r.StudentID, r.Name, r.YearLevel, r.College, r.Program, r.Institution, date(&r.ScannedAt), scanned, r.ScannedByPosition)
		appendRow(2, date(&r.ScannedAt), r.StudentID, r.Name, r.YearLevel, r.College, r.Program, r.Institution, r.Source, scanned, r.ScannedByPosition, synced, r.SyncedByPosition, date(&r.SyncedAt), r.ClientScanID)
	}
	appendRow(0, latest.EventTitle, date(latest.EventStartAt), date(latest.EventEndAt), strconv.Itoa(len(records)), latest.DeviceID, OperatorName(SyncedOperator(latest)), latest.SyncedByPosition, date(&latest.SyncedAt))
	return model.ParsedWorkbook{Sheets: sheets, RowCount: 1 + 2*len(records)}
}
