package service

import (
	"attendance-repository/model"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const (
	repositoryRepresentativeMarker = " - College Representative: "
	repositoryExtension            = ".xlsx"
	maxRepositoryFilenameLength    = 255
)

func NormalizeWorkbook(sheets []model.WorkbookSheet) (model.ParsedWorkbook, error) {
	if len(sheets) == 0 {
		return model.ParsedWorkbook{}, errors.New("at least one sheet is required")
	}
	workbook := model.ParsedWorkbook{Sheets: make([]model.WorkbookSheet, 0, len(sheets))}
	seenSheetNames := make(map[string]struct{}, len(sheets))
	for sheetIndex, sheet := range sheets {
		name := strings.TrimSpace(sheet.Name)
		if name == "" {
			name = fmt.Sprintf("Sheet%d", sheetIndex+1)
		}
		if _, exists := seenSheetNames[name]; exists {
			return model.ParsedWorkbook{}, fmt.Errorf("duplicate sheet name %q", name)
		}
		seenSheetNames[name] = struct{}{}

		headers := make([]string, 0, len(sheet.Headers))
		seenHeaders := make(map[string]struct{}, len(sheet.Headers))
		for _, header := range sheet.Headers {
			header = strings.TrimSpace(header)
			if header == "" {
				return model.ParsedWorkbook{}, fmt.Errorf("sheet %q contains an empty header", name)
			}
			if _, exists := seenHeaders[header]; exists {
				return model.ParsedWorkbook{}, fmt.Errorf("sheet %q contains duplicate header %q", name, header)
			}
			seenHeaders[header] = struct{}{}
			headers = append(headers, header)
		}
		if len(headers) == 0 {
			return model.ParsedWorkbook{}, fmt.Errorf("sheet %q has no headers", name)
		}

		rows := make([]map[string]string, 0, len(sheet.Rows))
		for _, inputRow := range sheet.Rows {
			row := make(map[string]string, len(headers))
			for _, header := range headers {
				row[header] = strings.TrimSpace(inputRow[header])
			}
			rows = append(rows, row)
		}
		workbook.Sheets = append(workbook.Sheets, model.WorkbookSheet{Name: name, Headers: headers, Rows: rows})
		workbook.RowCount += len(rows)
	}
	return workbook, nil
}

func NormalizeDisplayFilename(name string) (string, error) {
	name = SanitizeFilenameText(name)
	if name == "" {
		return "", errors.New("filename is required")
	}
	if strings.HasSuffix(strings.ToLower(name), repositoryExtension) {
		name = strings.TrimSpace(name[:len(name)-len(repositoryExtension)])
	}
	if name == "" {
		return "", errors.New("filename is required")
	}

	nameRunes := []rune(name)
	maxNameLength := maxRepositoryFilenameLength - len([]rune(repositoryExtension))
	if len(nameRunes) > maxNameLength {
		name = strings.TrimSpace(string(nameRunes[:maxNameLength]))
	}
	if name == "" {
		return "", errors.New("filename is required")
	}

	return name + repositoryExtension, nil
}

func BuildRepositoryFilename(title, representative string) (string, error) {
	title = SanitizeFilenameText(title)
	if title == "" {
		return "", errors.New("title is required")
	}

	representative = SanitizeFilenameText(representative)
	if representative == "" {
		return "", errors.New("college representative name is required")
	}

	reservedLength := len([]rune(repositoryRepresentativeMarker)) + len([]rune(representative)) + len([]rune(repositoryExtension))
	maxTitleLength := maxRepositoryFilenameLength - reservedLength
	if maxTitleLength < 1 {
		return "", errors.New("college representative name is too long")
	}

	titleRunes := []rune(title)
	if len(titleRunes) > maxTitleLength {
		title = strings.TrimSpace(string(titleRunes[:maxTitleLength]))
	}
	if title == "" {
		return "", errors.New("title is required")
	}

	return NormalizeDisplayFilename(title + repositoryRepresentativeMarker + representative + repositoryExtension)
}

func SanitizeFilenameText(value string) string {
	value = strings.TrimSpace(value)
	var cleaned strings.Builder
	for _, char := range value {
		if char == '/' || char == '\\' || unicode.IsControl(char) {
			continue
		}
		cleaned.WriteRune(char)
	}
	return strings.TrimSpace(cleaned.String())
}
