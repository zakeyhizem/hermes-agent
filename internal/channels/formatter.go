package channels

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type ExportFileAttachment struct {
	Path     string
	FileName string
	Title    string
}

// FindExportFiles scans text for any generated export file download links
func FindExportFiles(text string) []ExportFileAttachment {
	if !strings.Contains(text, "/api/exports/download/") {
		return nil
	}

	var attachments []ExportFileAttachment
	seen := make(map[string]bool)

	// 1. Match Markdown links: [Title](/api/exports/download/filename.ext)
	reMarkdown := regexp.MustCompile(`\[([^\]]+)\]\([^\)]*?/api/exports/download/([^)\s\n\"\'\?]+)[^\)]*\)`)
	matchesMd := reMarkdown.FindAllStringSubmatch(text, -1)
	for _, m := range matchesMd {
		if len(m) < 3 {
			continue
		}
		title := strings.TrimSpace(m[1])
		rawFile := m[2]
		unescaped, err := url.PathUnescape(rawFile)
		if err == nil {
			rawFile = unescaped
		}
		cleanName := filepath.Base(rawFile)
		if cleanName == "" || cleanName == "." || seen[cleanName] {
			continue
		}
		filePath := filepath.Join(".", "exports", cleanName)
		if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
			seen[cleanName] = true
			attachments = append(attachments, ExportFileAttachment{
				Path:     filePath,
				FileName: cleanName,
				Title:    title,
			})
		}
	}

	// 2. Match raw URLs: /api/exports/download/filename.ext
	reRaw := regexp.MustCompile(`/api/exports/download/([a-zA-Z0-9_\-\.\x{0600}-\x{06FF}%]+)`)
	matchesRaw := reRaw.FindAllStringSubmatch(text, -1)
	for _, m := range matchesRaw {
		if len(m) < 2 {
			continue
		}
		rawFile := m[1]
		unescaped, err := url.PathUnescape(rawFile)
		if err == nil {
			rawFile = unescaped
		}
		cleanName := filepath.Base(rawFile)
		if cleanName == "" || cleanName == "." || seen[cleanName] {
			continue
		}
		filePath := filepath.Join(".", "exports", cleanName)
		if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
			seen[cleanName] = true
			attachments = append(attachments, ExportFileAttachment{
				Path:     filePath,
				FileName: cleanName,
				Title:    cleanName,
			})
		}
	}

	return attachments
}

var (
	reExportMd      = regexp.MustCompile(`\[.*?\]\(.*?/api/exports/download/[^)]+\)`)
	reExportWA      = regexp.MustCompile(`(?i)\*[^*]*\*\s*:\s*(?:https?://[^\s/]+)?/api/exports/download/[^\s\n]+`)
	reExportRaw     = regexp.MustCompile(`(?i)(?:https?://[^\s/]+)?/api/exports/download/[^\s\n\)]+`)
	reExportHeaders = regexp.MustCompile(`(?m)^\s*(رابط التحميل( المباشر)?|رابط الملف|مسار الملف|تحميل الملف)\s*:?\s*$`)
)

// CleanExportLinks removes unusable localhost /api/exports/download links from chat messages for WhatsApp and Telegram
func CleanExportLinks(text string) string {
	if !strings.Contains(text, "/api/exports/download/") {
		return text
	}

	text = reExportMd.ReplaceAllString(text, "")
	text = reExportWA.ReplaceAllString(text, "")
	text = reExportRaw.ReplaceAllString(text, "")
	text = reExportHeaders.ReplaceAllString(text, "")

	lines := strings.Split(text, "\n")
	var result []string
	blankCount := 0
	for _, l := range lines {
		trimmed := strings.TrimRight(l, " \t\r")
		if trimmed == "" {
			blankCount++
			if blankCount <= 1 {
				result = append(result, "")
			}
		} else {
			blankCount = 0
			result = append(result, trimmed)
		}
	}
	return strings.TrimSpace(strings.Join(result, "\n"))
}

var (
	reBold    = regexp.MustCompile(`\*\*(.*?)\*\*`)
	reItalic  = regexp.MustCompile(`__(.*?)__`)
	reHeader3 = regexp.MustCompile(`(?m)^###\s+(.*)$`)
	reHeader2 = regexp.MustCompile(`(?m)^##\s+(.*)$`)
	reHeader1 = regexp.MustCompile(`(?m)^#\s+(.*)$`)
	reLink    = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	reBullet  = regexp.MustCompile(`(?m)^[\-\*]\s+`)
)

// FormatForWhatsApp converts Markdown tables and styles to WhatsApp native formatting
var reChartBlock = regexp.MustCompile("(?s)```(?:chart|json:chart)\\s*([\\s\\S]*?)```")
var reInteractiveBlock = regexp.MustCompile("(?s)```(?:html:interactive|interactive)\\s*([\\s\\S]*?)```")
var reHTMLTags = regexp.MustCompile(`<[^>]+>`)

func formatChartsForWhatsApp(text string) string {
	return reChartBlock.ReplaceAllStringFunc(text, func(m string) string {
		sub := reChartBlock.FindStringSubmatch(m)
		if len(sub) < 2 {
			return ""
		}
		rawJSON := strings.TrimSpace(sub[1])
		var cfg struct {
			Title    string   `json:"title"`
			Labels   []string `json:"labels"`
			Datasets []struct {
				Label string        `json:"label"`
				Data  []interface{} `json:"data"`
			} `json:"datasets"`
		}
		if err := json.Unmarshal([]byte(rawJSON), &cfg); err != nil {
			return ""
		}
		title := cfg.Title
		if title == "" {
			title = "إحصائيات بيانية"
		}
		var b strings.Builder
		b.WriteString("\n📊 *" + title + "*:\n")
		if len(cfg.Datasets) > 0 && len(cfg.Datasets[0].Data) > 0 {
			data := cfg.Datasets[0].Data
			for i, l := range cfg.Labels {
				if i < len(data) {
					valStr := fmt.Sprintf("%v", data[i])
					if f, err := strconv.ParseFloat(valStr, 64); err == nil {
						valStr = formatThousands(f)
					}
					b.WriteString(fmt.Sprintf("• %s: %s\n", l, valStr))
				}
			}
		}
		return b.String()
	})
}

func formatInteractiveForWhatsApp(text string) string {
	return reInteractiveBlock.ReplaceAllStringFunc(text, func(m string) string {
		sub := reInteractiveBlock.FindStringSubmatch(m)
		if len(sub) < 2 {
			return ""
		}
		clean := reHTMLTags.ReplaceAllString(sub[1], " ")
		clean = strings.Join(strings.Fields(clean), " ")
		if clean == "" {
			return ""
		}
		return "\n💡 *" + clean + "*\n"
	})
}

func formatThousands(num float64) string {
	if num == float64(int64(num)) {
		s := fmt.Sprintf("%d", int64(num))
		return addCommas(s)
	}
	s := fmt.Sprintf("%.2f", num)
	parts := strings.Split(s, ".")
	return addCommas(parts[0]) + "." + parts[1]
}

func addCommas(s string) string {
	isNeg := false
	if strings.HasPrefix(s, "-") {
		isNeg = true
		s = s[1:]
	}
	n := len(s)
	if n <= 3 {
		if isNeg {
			return "-" + s
		}
		return s
	}
	var res []string
	remainder := n % 3
	if remainder > 0 {
		res = append(res, s[:remainder])
	}
	for i := remainder; i < n; i += 3 {
		res = append(res, s[i:i+3])
	}
	out := strings.Join(res, ",")
	if isNeg {
		out = "-" + out
	}
	return out
}

func FormatForWhatsApp(text string) string {
	// Pre-format charts and interactive blocks for WhatsApp text
	text = formatChartsForWhatsApp(text)
	text = formatInteractiveForWhatsApp(text)
	if strings.TrimSpace(text) == "" {
		return ""
	}

	// 1. Convert Markdown tables to clean readable WhatsApp lists/cards
	text = formatTables(text)

	// 2. Convert Headers to bold with icons
	text = reHeader3.ReplaceAllString(text, "*📌 $1*")
	text = reHeader2.ReplaceAllString(text, "*🔹 $1*")
	text = reHeader1.ReplaceAllString(text, "*🏛️ $1*")

	// 3. Convert **bold** to *bold* (WhatsApp style)
	text = reBold.ReplaceAllString(text, "*$1*")

	// 4. Convert __italic__ to _italic_
	text = reItalic.ReplaceAllString(text, "_$1_")

	// 5. Convert [label](url) to *label*: url
	text = reLink.ReplaceAllString(text, "*$1*: $2")

	// 6. Convert bullet points (- or *) to clean Unicode bullet •
	text = reBullet.ReplaceAllString(text, "• ")

	// 7. Cleanup extra consecutive blank lines (max 2)
	lines := strings.Split(text, "\n")
	var result []string
	blankCount := 0
	for _, l := range lines {
		trimmed := strings.TrimRight(l, " \t\r")
		if trimmed == "" {
			blankCount++
			if blankCount <= 2 {
				result = append(result, "")
			}
		} else {
			blankCount = 0
			result = append(result, trimmed)
		}
	}

	return strings.TrimSpace(strings.Join(result, "\n"))
}

func formatTables(text string) string {
	lines := strings.Split(text, "\n")
	var out []string
	var tableLines []string
	inTable := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if isTableLine(trimmed) {
			inTable = true
			tableLines = append(tableLines, trimmed)
		} else {
			if inTable {
				out = append(out, renderWhatsAppTable(tableLines)...)
				tableLines = nil
				inTable = false
			}
			out = append(out, line)
		}
	}

	if inTable && len(tableLines) > 0 {
		out = append(out, renderWhatsAppTable(tableLines)...)
	}

	return strings.Join(out, "\n")
}

func isTableLine(line string) bool {
	return strings.HasPrefix(line, "|") && strings.HasSuffix(line, "|") && strings.Count(line, "|") >= 2
}

func isSeparatorLine(line string) bool {
	clean := strings.ReplaceAll(line, "|", "")
	clean = strings.ReplaceAll(clean, "-", "")
	clean = strings.ReplaceAll(clean, ":", "")
	clean = strings.ReplaceAll(clean, " ", "")
	return clean == ""
}

func parseTableRow(line string) []string {
	parts := strings.Split(line, "|")
	var cells []string
	for i := 1; i < len(parts)-1; i++ {
		cells = append(cells, strings.TrimSpace(parts[i]))
	}
	return cells
}

func renderWhatsAppTable(tableLines []string) []string {
	if len(tableLines) == 0 {
		return nil
	}

	var headers []string
	var rows [][]string

	for i, line := range tableLines {
		if isSeparatorLine(line) {
			continue
		}
		cells := parseTableRow(line)
		if len(cells) == 0 {
			continue
		}
		if len(headers) == 0 && i == 0 {
			headers = cells
		} else {
			rows = append(rows, cells)
		}
	}

	if len(rows) == 0 {
		return tableLines
	}

	var out []string
	out = append(out, "")

	// 2 columns (e.g. Service | Description or Key | Value)
	if len(headers) == 2 {
		for _, row := range rows {
			col1 := ""
			col2 := ""
			if len(row) > 0 {
				col1 = row[0]
			}
			if len(row) > 1 {
				col2 = row[1]
			}
			col1Clean := strings.ReplaceAll(col1, "*", "")
			col1Clean = strings.TrimSpace(col1Clean)
			out = append(out, fmt.Sprintf("• *%s:* %s", col1Clean, col2))
		}
	} else {
		// Multi-column table
		for idx, row := range rows {
			recordTitle := fmt.Sprintf("🔹 *السجل #%d:*", idx+1)
			if len(row) > 0 && row[0] != "" {
				recordTitle = fmt.Sprintf("🔹 *%s:*", strings.TrimSpace(strings.ReplaceAll(row[0], "*", "")))
			}
			out = append(out, recordTitle)
			for cIdx, val := range row {
				if cIdx == 0 && len(headers) > 1 {
					continue
				}
				hName := ""
				if cIdx < len(headers) {
					hName = headers[cIdx]
				}
				if hName != "" {
					out = append(out, fmt.Sprintf("   • %s: %s", hName, val))
				} else {
					out = append(out, fmt.Sprintf("   • %s", val))
				}
			}
		}
	}

	out = append(out, "")
	return out
}
