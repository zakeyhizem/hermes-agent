package exporter

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

type ExportRequest struct {
	Format       string          `json:"format"`        // "pdf", "excel", or "xlsx"
	Title        string          `json:"title"`         // Report title in Arabic
	Subtitle     string          `json:"subtitle"`      // Subtitle e.g. company/date
	Columns      []string        `json:"columns"`       // Arabic column names
	Rows         [][]interface{} `json:"rows"`          // Table rows
	SummaryNotes string          `json:"summary_notes"` // Bottom notes/totals
	FileName     string          `json:"file_name"`     // Optional custom name
}

type ExportResult struct {
	FileName     string `json:"file_name"`
	DownloadURL  string `json:"download_url"`
	Format       string `json:"format"`
	FileSize     string `json:"file_size"`
	RowsCount    int    `json:"rows_count"`
	MarkdownLink string `json:"markdown_link"`
	Success      bool   `json:"success"`
	Message      string `json:"message"`
}

func EnsureExportsDir() (string, error) {
	dir := filepath.Join(".", "exports")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return dir, nil
}

func sanitizeFileName(name, defaultExt string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = fmt.Sprintf("report_%d", time.Now().Unix())
	}
	// Remove forbidden characters
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	name = replacer.Replace(name)

	if !strings.HasSuffix(strings.ToLower(name), defaultExt) {
		name += defaultExt
	}
	return name
}

func formatFileSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	} else if bytes < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024.0)
	}
	return fmt.Sprintf("%.2f MB", float64(bytes)/(1024.0*1024.0))
}

func Export(req ExportRequest) (*ExportResult, error) {
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format == "xlsx" || format == "xls" || format == "excel" || strings.Contains(format, "اكسل") || strings.Contains(format, "إكسل") {
		return ExportExcel(req)
	}
	// Default to PDF
	return ExportPDF(req)
}

func ExportExcel(req ExportRequest) (*ExportResult, error) {
	exportsDir, err := EnsureExportsDir()
	if err != nil {
		return nil, fmt.Errorf("failed to create exports directory: %w", err)
	}

	baseName := req.FileName
	if baseName == "" {
		safeTitle := strings.ReplaceAll(req.Title, " ", "_")
		if safeTitle == "" {
			safeTitle = "statement"
		}
		baseName = fmt.Sprintf("%s_%s.xlsx", safeTitle, time.Now().Format("20060102_150405"))
	}
	fileName := sanitizeFileName(baseName, ".xlsx")
	filePath := filepath.Join(exportsDir, fileName)

	f := excelize.NewFile()
	defer f.Close()

	sheetName := "كشف الحساب"
	_ = f.SetSheetName("Sheet1", sheetName)

	// Set Sheet View to Right-to-Left (RTL)
	trueVal := true
	_ = f.SetSheetView(sheetName, 0, &excelize.ViewOptions{
		RightToLeft: &trueVal,
	})

	numCols := len(req.Columns)
	if numCols == 0 {
		numCols = 5
	}
	lastColLetter, _ := excelize.ColumnNumberToName(numCols)
	if lastColLetter == "" {
		lastColLetter = "E"
	}

	// 1. Styles
	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 16, Color: "FFFFFF", Family: "Arial"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"1D3557"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
		},
	})

	subtitleStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Size: 10, Color: "64748B", Family: "Arial"},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
		},
	})

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 11, Color: "FFFFFF", Family: "Arial"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"334155"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "center",
			Vertical:   "center",
			WrapText:   true,
		},
		Border: []excelize.Border{
			{Type: "top", Color: "CBD5E1", Style: 1},
			{Type: "bottom", Color: "CBD5E1", Style: 2},
			{Type: "left", Color: "CBD5E1", Style: 1},
			{Type: "right", Color: "CBD5E1", Style: 1},
		},
	})

	rowEvenStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Size: 10, Family: "Arial"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"FFFFFF"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "right",
			Vertical:   "center",
		},
		Border: []excelize.Border{
			{Type: "top", Color: "E2E8F0", Style: 1},
			{Type: "bottom", Color: "E2E8F0", Style: 1},
			{Type: "left", Color: "E2E8F0", Style: 1},
			{Type: "right", Color: "E2E8F0", Style: 1},
		},
	})

	rowOddStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Size: 10, Family: "Arial"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "right",
			Vertical:   "center",
		},
		Border: []excelize.Border{
			{Type: "top", Color: "E2E8F0", Style: 1},
			{Type: "bottom", Color: "E2E8F0", Style: 1},
			{Type: "left", Color: "E2E8F0", Style: 1},
			{Type: "right", Color: "E2E8F0", Style: 1},
		},
	})

	thousandFmt := "#,##0"
	numEvenStyle, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 10, Family: "Arial"},
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"FFFFFF"}, Pattern: 1},
		CustomNumFmt: &thousandFmt,
		Alignment: &excelize.Alignment{
			Horizontal: "right",
			Vertical:   "center",
		},
		Border: []excelize.Border{
			{Type: "top", Color: "E2E8F0", Style: 1},
			{Type: "bottom", Color: "E2E8F0", Style: 1},
			{Type: "left", Color: "E2E8F0", Style: 1},
			{Type: "right", Color: "E2E8F0", Style: 1},
		},
	})

	numOddStyle, _ := f.NewStyle(&excelize.Style{
		Font:         &excelize.Font{Size: 10, Family: "Arial"},
		Fill:         excelize.Fill{Type: "pattern", Color: []string{"F8FAFC"}, Pattern: 1},
		CustomNumFmt: &thousandFmt,
		Alignment: &excelize.Alignment{
			Horizontal: "right",
			Vertical:   "center",
		},
		Border: []excelize.Border{
			{Type: "top", Color: "E2E8F0", Style: 1},
			{Type: "bottom", Color: "E2E8F0", Style: 1},
			{Type: "left", Color: "E2E8F0", Style: 1},
			{Type: "right", Color: "E2E8F0", Style: 1},
		},
	})

	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 11, Color: "0F172A", Family: "Arial"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"E2E8F0"}, Pattern: 1},
		Alignment: &excelize.Alignment{
			Horizontal: "right",
			Vertical:   "center",
		},
		Border: []excelize.Border{
			{Type: "top", Color: "94A3B8", Style: 2},
			{Type: "bottom", Color: "94A3B8", Style: 2},
			{Type: "left", Color: "94A3B8", Style: 1},
			{Type: "right", Color: "94A3B8", Style: 1},
		},
	})

	// 2. Set Title (Merged A1:N1)
	_ = f.MergeCell(sheetName, "A1", lastColLetter+"1")
	reportTitle := req.Title
	if reportTitle == "" {
		reportTitle = "كشف حساب تحليلي"
	}
	_ = f.SetCellValue(sheetName, "A1", reportTitle)
	_ = f.SetCellStyle(sheetName, "A1", lastColLetter+"1", titleStyle)
	_ = f.SetRowHeight(sheetName, 1, 36)

	// 3. Set Subtitle (Merged A2:N2)
	_ = f.MergeCell(sheetName, "A2", lastColLetter+"2")
	sub := req.Subtitle
	if sub == "" {
		sub = fmt.Sprintf("نظام Orvio AI لإدارة قواعد البيانات الذكية • تاريخ الإصدار: %s", time.Now().Format("2006-01-02 15:04"))
	} else {
		sub = fmt.Sprintf("%s • تاريخ الإصدار: %s", sub, time.Now().Format("2006-01-02 15:04"))
	}
	_ = f.SetCellValue(sheetName, "A2", sub)
	_ = f.SetCellStyle(sheetName, "A2", lastColLetter+"2", subtitleStyle)
	_ = f.SetRowHeight(sheetName, 2, 20)

	// 4. Headers Row (Row 4)
	headerRow := 4
	_ = f.SetRowHeight(sheetName, headerRow, 28)
	colWidths := make(map[int]int)

	for cIdx, colName := range req.Columns {
		cell, _ := excelize.CoordinatesToCellName(cIdx+1, headerRow)
		_ = f.SetCellValue(sheetName, cell, colName)
		_ = f.SetCellStyle(sheetName, cell, cell, headerStyle)
		colWidths[cIdx+1] = len([]rune(colName)) * 2
	}

	// 5. Data Rows
	startDataRow := 5
	for rIdx, row := range req.Rows {
		currentRow := startDataRow + rIdx
		_ = f.SetRowHeight(sheetName, currentRow, 22)
		currentStyle := rowEvenStyle
		if rIdx%2 == 1 {
			currentStyle = rowOddStyle
		}

		for cIdx, val := range row {
			if cIdx >= len(req.Columns) {
				break
			}
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, currentRow)
			colName := req.Columns[cIdx]
			formattedVal, isAmount := formatCellForExcel(val, colName)
			_ = f.SetCellValue(sheetName, cell, formattedVal)
			if isAmount {
				if rIdx%2 == 1 {
					_ = f.SetCellStyle(sheetName, cell, cell, numOddStyle)
				} else {
					_ = f.SetCellStyle(sheetName, cell, cell, numEvenStyle)
				}
			} else {
				_ = f.SetCellStyle(sheetName, cell, cell, currentStyle)
			}

			valStr := fmt.Sprintf("%v", formattedVal)
			valLen := len([]rune(valStr))
			if valLen > colWidths[cIdx+1] {
				colWidths[cIdx+1] = valLen
			}
		}
	}

	// 6. Summary / Total Row (if provided)
	endRow := startDataRow + len(req.Rows)
	if req.SummaryNotes != "" {
		_ = f.SetRowHeight(sheetName, endRow, 26)
		_ = f.MergeCell(sheetName, "A"+fmt.Sprint(endRow), lastColLetter+fmt.Sprint(endRow))
		_ = f.SetCellValue(sheetName, "A"+fmt.Sprint(endRow), "ملاحظات وإجماليات: "+req.SummaryNotes)
		_ = f.SetCellStyle(sheetName, "A"+fmt.Sprint(endRow), lastColLetter+fmt.Sprint(endRow), totalStyle)
	}

	// Auto-fit Column Widths (with minimum 14 and maximum 45)
	for colNum, w := range colWidths {
		colLetter, _ := excelize.ColumnNumberToName(colNum)
		adjusted := float64(w) + 4.0
		if adjusted < 14.0 {
			adjusted = 14.0
		}
		if adjusted > 45.0 {
			adjusted = 45.0
		}
		_ = f.SetColWidth(sheetName, colLetter, colLetter, adjusted)
	}

	// Save file
	if err := f.SaveAs(filePath); err != nil {
		return nil, fmt.Errorf("failed to save excel file: %w", err)
	}

	fi, _ := os.Stat(filePath)
	fileSize := formatFileSize(fi.Size())
	downloadURL := fmt.Sprintf("/api/exports/download/%s", fileName)
	mdLink := fmt.Sprintf("[📊 تحميل كشف الحساب (ملف Excel - %s)](%s)", fileSize, downloadURL)

	return &ExportResult{
		FileName:     fileName,
		DownloadURL:  downloadURL,
		Format:       "xlsx",
		FileSize:     fileSize,
		RowsCount:    len(req.Rows),
		MarkdownLink: mdLink,
		Success:      true,
		Message:      fmt.Sprintf("تم إنشاء ملف الإكسل بنجاح (%s سجل، الحجم %s)", fmt.Sprint(len(req.Rows)), fileSize),
	}, nil
}

func ExportPDF(req ExportRequest) (*ExportResult, error) {
	exportsDir, err := EnsureExportsDir()
	if err != nil {
		return nil, fmt.Errorf("failed to create exports directory: %w", err)
	}

	baseName := req.FileName
	if baseName == "" {
		safeTitle := strings.ReplaceAll(req.Title, " ", "_")
		if safeTitle == "" {
			safeTitle = "statement"
		}
		baseName = fmt.Sprintf("%s_%s.pdf", safeTitle, time.Now().Format("20060102_150405"))
	}
	fileName := sanitizeFileName(baseName, ".pdf")
	filePath := filepath.Join(exportsDir, fileName)

	// Save temporary JSON config for python reportlab generator
	tmpJSONPath := filepath.Join(exportsDir, fmt.Sprintf("tmp_%d.json", time.Now().UnixNano()))
	jsonBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to encode request JSON: %w", err)
	}
	if err := os.WriteFile(tmpJSONPath, jsonBytes, 0644); err != nil {
		return nil, fmt.Errorf("failed to write tmp request JSON: %w", err)
	}
	defer os.Remove(tmpJSONPath)

	pyScript := filepath.Join(".", "internal", "exporter", "pdf_generator.py")
	cmd := exec.Command("python", pyScript, tmpJSONPath, filePath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("PDF generation failed: %s (err: %w)", string(output), err)
	}

	fi, statErr := os.Stat(filePath)
	if statErr != nil {
		return nil, fmt.Errorf("PDF file not generated: %w", statErr)
	}

	fileSize := formatFileSize(fi.Size())
	downloadURL := fmt.Sprintf("/api/exports/download/%s", fileName)
	mdLink := fmt.Sprintf("[📄 تحميل كشف الحساب (ملف PDF - %s)](%s)", fileSize, downloadURL)

	return &ExportResult{
		FileName:     fileName,
		DownloadURL:  downloadURL,
		Format:       "pdf",
		FileSize:     fileSize,
		RowsCount:    len(req.Rows),
		MarkdownLink: mdLink,
		Success:      true,
		Message:      fmt.Sprintf("تم إنشاء ملف PDF بنجاح (%s سجل، الحجم %s)", fmt.Sprint(len(req.Rows)), fileSize),
	}, nil
}

func formatCellForExcel(val interface{}, colName string) (interface{}, bool) {
	if val == nil {
		return "", false
	}
	s := strings.TrimSpace(fmt.Sprintf("%v", val))
	if s == "" {
		return "", false
	}

	colLower := strings.ToLower(colName)
	isIDOrPhone := false
	for _, k := range []string{"هاتف", "جوال", "تلفون", "phone", "mobile", "رقم الحساب", "رقم العميل", "رقم السند", "رقم الفاتورة", "رقم الفرع", "كود", "code", "معرف", "id"} {
		if strings.Contains(colLower, k) {
			isIDOrPhone = true
			break
		}
	}

	if strings.Contains(s, "-") || strings.Contains(s, "/") || strings.Contains(s, ":") {
		return s, false
	}

	cleaned := strings.ReplaceAll(s, ",", "")
	if f, err := strconv.ParseFloat(cleaned, 64); err == nil {
		if math.Abs(f-math.Round(f)) < 0.00001 {
			intVal := int64(math.Round(f))
			if isIDOrPhone {
				return intVal, false
			}
			return intVal, true
		} else {
			if isIDOrPhone {
				return int64(math.Round(f)), false
			}
			return math.Round(f*100) / 100, true
		}
	}
	return s, false
}
