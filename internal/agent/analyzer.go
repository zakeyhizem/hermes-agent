package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"

	"hermes-agent/internal/database"
	"hermes-agent/internal/memory"
)

// AnalysisStatus tracks live progress of background database discovery
type AnalysisStatus struct {
	State          string `json:"state"` // "idle", "running", "completed", "error"
	TotalTables    int    `json:"total_tables"`
	AnalyzedTables int    `json:"analyzed_tables"`
	CurrentTable   string `json:"current_table"`
	Progress       int    `json:"progress"` // 0 to 100
	Message        string `json:"message"`
	Error          string `json:"error,omitempty"`
}

// BatchTableMeta represents a table and its primary columns for AI summarization
type BatchTableMeta struct {
	Name    string   `json:"table"`
	Columns []string `json:"columns"`
}

// SchemaAnalyzer autonomously scans, profiles, and explains database tables
type SchemaAnalyzer struct {
	agent  *Agent
	dbMgr  *database.Manager
	store  *memory.LocalStore
	notify func(eventType string, payload interface{})

	mu     sync.RWMutex
	status AnalysisStatus
	cancel context.CancelFunc
}

func NewSchemaAnalyzer(agent *Agent, dbMgr *database.Manager, store *memory.LocalStore, notify func(eventType string, payload interface{})) *SchemaAnalyzer {
	return &SchemaAnalyzer{
		agent:  agent,
		dbMgr:  dbMgr,
		store:  store,
		notify: notify,
		status: AnalysisStatus{
			State:   "idle",
			Message: "لم يتم تشغيل التحليل بعد",
		},
	}
}

func (sa *SchemaAnalyzer) GetStatus() AnalysisStatus {
	sa.mu.RLock()
	defer sa.mu.RUnlock()
	return sa.status
}

func (sa *SchemaAnalyzer) broadcast(eventType string, payload interface{}) {
	if sa.notify != nil {
		sa.notify(eventType, payload)
	}
}

// StartAnalysis triggers non-blocking background analysis of the connected database
func (sa *SchemaAnalyzer) StartAnalysis(force bool) error {
	sa.mu.Lock()
	if sa.status.State == "running" {
		sa.mu.Unlock()
		return fmt.Errorf("التحليل قيد التشغيل بالفعل")
	}

	ctx, cancel := context.WithCancel(context.Background())
	sa.cancel = cancel
	sa.status = AnalysisStatus{
		State:    "running",
		Message:  "بدء فحص وتصنيف جداول قاعدة البيانات...",
		Progress: 0,
	}
	sa.mu.Unlock()

	sa.broadcast("schema_analysis_progress", sa.GetStatus())

	go sa.runAnalysis(ctx, force)
	return nil
}

func (sa *SchemaAnalyzer) runAnalysis(ctx context.Context, force bool) {
	log.Println("[SchemaAnalyzer] Starting autonomous database schema analysis...")

	db := sa.dbMgr.DB()
	if db == nil {
		sa.finishError("قاعدة البيانات غير متصلة")
		return
	}

	intro := database.NewIntrospector(sa.dbMgr)

	// 1. Structural Scan via SQL
	allTables, err := intro.ListAllTables()
	if err != nil || len(allTables) == 0 {
		sa.finishError("تعذر جلب جداول قاعدة البيانات: " + fmt.Sprint(err))
		return
	}

	// 2. Filter out temporary, working, backup, system tables
	var candidateTables []string
	for _, t := range allTables {
		u := strings.ToUpper(t)
		if strings.HasSuffix(u, "_TMP") || strings.HasSuffix(u, "_WRK") || strings.HasSuffix(u, "_BAK") ||
			strings.HasSuffix(u, "_TEMP") || strings.HasPrefix(u, "BIN$") || strings.HasPrefix(u, "MVIEW$") ||
			strings.Contains(u, "_TMP_") || strings.Contains(u, "_WRK_") || strings.HasSuffix(u, "_ERR") ||
			strings.HasSuffix(u, "_LOG") || strings.HasSuffix(u, "_OLD") || strings.HasSuffix(u, "_BKTMP") ||
			strings.HasPrefix(u, "SYS_") || strings.HasPrefix(u, "AQ$_") || strings.HasPrefix(u, "LOGMNR") {
			continue
		}
		candidateTables = append(candidateTables, t)
	}

	if len(candidateTables) == 0 {
		candidateTables = allTables
	}

	// 3. Prioritize core operational business tables
	coreKeywords := []string{
		"ITEM", "PRODUCT", "ACCOUNT", "CUSTOMER", "VENDOR", "SALES", "ORDER",
		"INVOICE", "VOUCHER", "JOURNAL", "BILL", "BRANCH", "USER", "CURR",
		"WAREHOUSE", "EMP", "TAX", "COST", "PRICE", "TRANSFER", "PAYMENT",
		"RECEIPT", "CLIENT", "CASH", "BANK", "STORE", "STK",
	}

	var salesTables []string
	var accountTables []string
	var customerTables []string
	var inventoryTables []string
	var otherPriorityTables []string

	for _, t := range candidateTables {
		u := strings.ToUpper(t)
		if strings.Contains(u, "BILL") || strings.Contains(u, "SALE") || strings.Contains(u, "INV") || strings.Contains(u, "ORDER") {
			if strings.EqualFold(u, "IAS_BILL_MST") || strings.EqualFold(u, "IAS_BILL_DTL") {
				salesTables = append([]string{t}, salesTables...)
			} else if strings.HasSuffix(u, "_MST") || strings.HasSuffix(u, "_DTL") || strings.EqualFold(u, "SALES_ORDER") {
				salesTables = append(salesTables, t)
			} else {
				salesTables = append(salesTables, t)
			}
		} else if strings.Contains(u, "ACCOUNT") || strings.Contains(u, "JOURNAL") || strings.Contains(u, "VOUCHER") || strings.Contains(u, "CASH") || strings.Contains(u, "BANK") {
			if strings.EqualFold(u, "ACCOUNT") || strings.HasPrefix(u, "CASH_") {
				accountTables = append([]string{t}, accountTables...)
			} else {
				accountTables = append(accountTables, t)
			}
		} else if strings.Contains(u, "CUSTOMER") || strings.Contains(u, "VENDOR") || strings.Contains(u, "CLIENT") {
			if strings.EqualFold(u, "CUSTOMER") || strings.EqualFold(u, "VENDOR") {
				customerTables = append([]string{t}, customerTables...)
			} else {
				customerTables = append(customerTables, t)
			}
		} else if strings.Contains(u, "ITEM") || strings.Contains(u, "PRODUCT") || strings.Contains(u, "WAREHOUSE") || strings.Contains(u, "STORE") || strings.Contains(u, "STK") {
			inventoryTables = append(inventoryTables, t)
		} else {
			for _, kw := range coreKeywords {
				if strings.Contains(u, kw) {
					otherPriorityTables = append(otherPriorityTables, t)
					break
				}
			}
		}
	}

	var targetTables []string
	appendSlice := func(src []string, maxCount int) {
		count := 0
		for _, t := range src {
			targetTables = append(targetTables, t)
			count++
			if count >= maxCount {
				break
			}
		}
	}

	// Balanced representation across core business domains
	appendSlice(salesTables, 15)
	appendSlice(accountTables, 12)
	appendSlice(customerTables, 10)
	appendSlice(inventoryTables, 10)
	appendSlice(otherPriorityTables, 8)

	// 4. Identify which tables are not yet analyzed in memory
	existingItems, _ := sa.store.GetAllSchemaItems()
	existingMap := make(map[string]bool)
	for _, it := range existingItems {
		existingMap[strings.ToUpper(it.TableName)] = true
	}

	var tablesToAnalyze []string
	if force {
		tablesToAnalyze = targetTables
	} else {
		for _, t := range targetTables {
			if !existingMap[strings.ToUpper(t)] {
				tablesToAnalyze = append(tablesToAnalyze, t)
			}
		}
	}

	totalCount := len(targetTables)
	alreadyAnalyzedCount := totalCount - len(tablesToAnalyze)

	if len(tablesToAnalyze) == 0 {
		_ = sa.store.SetSetting("explored_db_fingerprint", sa.dbMgr.GetConfig().Fingerprint())
		sa.finishSuccess(totalCount, fmt.Sprintf("تم العثور على %d جدولاً حيوياً ومحفوظة مسبقاً في الذاكرة!", totalCount))
		return
	}

	sa.mu.Lock()
	sa.status.TotalTables = totalCount
	sa.status.AnalyzedTables = alreadyAnalyzedCount
	sa.status.Progress = int(float64(alreadyAnalyzedCount) / float64(totalCount) * 100)
	sa.status.Message = fmt.Sprintf("جاري فحص وتلخيص %d جدولاً بالذكاء الاصطناعي...", len(tablesToAnalyze))
	sa.mu.Unlock()
	sa.broadcast("schema_analysis_progress", sa.GetStatus())

	// 5. Batch processing: 6-8 tables per AI prompt
	batchSize := 7
	for i := 0; i < len(tablesToAnalyze); i += batchSize {
		select {
		case <-ctx.Done():
			sa.finishError("تم إلغاء عملية التحليل")
			return
		default:
		}

		end := i + batchSize
		if end > len(tablesToAnalyze) {
			end = len(tablesToAnalyze)
		}
		batch := tablesToAnalyze[i:end]

		sa.mu.Lock()
		sa.status.CurrentTable = batch[0]
		sa.status.Message = fmt.Sprintf("جاري تحليل وفهم الجدول: %s...", batch[0])
		sa.mu.Unlock()
		sa.broadcast("schema_analysis_progress", sa.GetStatus())

		var batchMetas []BatchTableMeta
		tableColsMap := make(map[string][]string)

		for _, tName := range batch {
			detail, err := intro.InspectTableColumns(tName)
			var cols []string
			if err == nil && detail != nil {
				for _, c := range detail.Columns {
					cols = append(cols, c.Name)
					if len(cols) >= 12 {
						break
					}
				}
			}
			tableColsMap[tName] = cols
			batchMetas = append(batchMetas, BatchTableMeta{
				Name:    tName,
				Columns: cols,
			})
		}

		// Call AI to summarize batch
		summaries, err := sa.summarizeBatchWithAI(ctx, batchMetas)
		if err != nil {
			log.Printf("[SchemaAnalyzer] AI batch summary warning for %v: %v", batch, err)
			// Fallback: generate default descriptive summary
			summaries = make(map[string]string)
			for _, tName := range batch {
				summaries[tName] = fmt.Sprintf("جدول بيانات تشغيلي بالنظام يتضمن أعمدة (%s)", strings.Join(tableColsMap[tName], ", "))
			}
		}

		// Save each table into schema memory
		for _, tName := range batch {
			sum := summaries[tName]
			if sum == "" {
				sum = fmt.Sprintf("جدول %s يتضمن الحقول (%s)", tName, strings.Join(tableColsMap[tName], ", "))
			}
			colsJSON, _ := json.Marshal(tableColsMap[tName])
			_ = sa.store.SaveSchemaItem(&memory.SchemaItem{
				TableName:   tName,
				Summary:     sum,
				ColumnsJSON: string(colsJSON),
			})
			alreadyAnalyzedCount++
		}

		sa.mu.Lock()
		sa.status.AnalyzedTables = alreadyAnalyzedCount
		sa.status.Progress = int(float64(alreadyAnalyzedCount) / float64(totalCount) * 100)
		sa.status.Message = fmt.Sprintf("تم تحليل %d من أصل %d جدولاً...", alreadyAnalyzedCount, totalCount)
		sa.mu.Unlock()
		sa.broadcast("schema_analysis_progress", sa.GetStatus())
	}

	// 6. Refresh Dynamic Suggested Prompts on Home Screen
	sa.refreshSuggestedPrompts(ctx)

	// Save explored DB fingerprint
	_ = sa.store.SetSetting("explored_db_fingerprint", sa.dbMgr.GetConfig().Fingerprint())

	sa.finishSuccess(totalCount, fmt.Sprintf("اكتمل بنجاح تحليل وفهم %d جدولاً رئيسياً وحفظها في الذاكرة!", totalCount))
}

func (sa *SchemaAnalyzer) summarizeBatchWithAI(ctx context.Context, tables []BatchTableMeta) (map[string]string, error) {
	sa.agent.mu.RLock()
	cfg := sa.agent.config
	sa.agent.mu.RUnlock()

	if cfg.APIKey == "" && !strings.Contains(cfg.BaseURL, "localhost") && !strings.Contains(cfg.BaseURL, "127.0.0.1") {
		return nil, fmt.Errorf("AI API key not configured")
	}

	baseURL := cfg.BaseURL
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
	}
	baseURL = strings.TrimRight(baseURL, "/")
	apiURL := fmt.Sprintf("%s/chat/completions", baseURL)

	tablesJSON, _ := json.Marshal(tables)

	systemPrompt := `أنت خبير قواعد بيانات ونظم معلومات مؤسسية ومحاسبية (ERP & Database Architect).
مهمتك كتابة وصف مختصر وذكي باللغة العربية (جملة واحدة دقيقة وموجزة) لكل جدول من الجداول المزودة يوضح دوره العملي وبياناته في المنشأة.

قواعد صارمة:
1. الرد يجب أن يكون بتنسيق JSON حصراً كالتالي:
[
  {"table": "اسم الجدول بالضبط", "summary": "جملة واحدة توضح دور الجدول بالعربية"}
]
2. لا تضف أي نص خارج مصفوفة الـ JSON نهائياً.`

	userPrompt := fmt.Sprintf("قم بتحليل الجداول التالية وأسماء أعمدتها واكتب ملخصاً عربياً احترافياً لكل جدول:\n\n%s", string(tablesJSON))

	reqBody := ChatCompletionRequest{
		Model: cfg.Model,
		Messages: []OpenAIMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: 0.2,
	}

	respBytes, err := sa.agent.callAIWithRetry(ctx, apiURL, cfg, reqBody)
	if err != nil {
		return nil, err
	}

	var chatResp ChatCompletionResponse
	if err := json.Unmarshal(respBytes, &chatResp); err != nil {
		return nil, err
	}
	if len(chatResp.Choices) == 0 {
		return nil, fmt.Errorf("empty AI choices")
	}

	content := strings.TrimSpace(chatResp.Choices[0].Message.Content)
	content = cleanDSML(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	type itemResult struct {
		Table   string `json:"table"`
		Summary string `json:"summary"`
	}
	var results []itemResult
	if err := json.Unmarshal([]byte(content), &results); err != nil {
		return nil, err
	}

	out := make(map[string]string)
	for _, res := range results {
		if res.Table != "" && res.Summary != "" {
			out[res.Table] = res.Summary
		}
	}
	return out, nil
}

func (sa *SchemaAnalyzer) refreshSuggestedPrompts(ctx context.Context) {
	items, err := sa.store.GetAllSchemaItems()
	if err != nil || len(items) == 0 {
		return
	}

	var sb strings.Builder
	for i, item := range items {
		if i >= 20 {
			break
		}
		sb.WriteString(fmt.Sprintf("- جدول %s: %s\n", item.TableName, item.Summary))
	}

	cards, err := sa.agent.GenerateSuggestedPrompts(ctx, sb.String(), nil)
	if err == nil && len(cards) > 0 {
		b, _ := json.Marshal(cards)
		_ = sa.store.SetSetting("suggested_prompts_cache", string(b))
		sa.broadcast("suggested_prompts_updated", cards)
		log.Println("[SchemaAnalyzer] Dynamic suggested prompts updated successfully!")
	}
}

func (sa *SchemaAnalyzer) finishSuccess(total int, msg string) {
	sa.mu.Lock()
	sa.status = AnalysisStatus{
		State:          "completed",
		TotalTables:    total,
		AnalyzedTables: total,
		Progress:       100,
		Message:        msg,
	}
	sa.mu.Unlock()

	sa.broadcast("schema_analysis_done", sa.GetStatus())
	log.Printf("[SchemaAnalyzer] %s", msg)
}

func (sa *SchemaAnalyzer) finishError(errMsg string) {
	sa.mu.Lock()
	sa.status = AnalysisStatus{
		State:   "error",
		Message: "حدث خطأ أثناء تحليل القاعدة",
		Error:   errMsg,
	}
	sa.mu.Unlock()

	sa.broadcast("schema_analysis_done", sa.GetStatus())
	log.Printf("[SchemaAnalyzer] Error: %s", errMsg)
}
