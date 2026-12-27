package agent

import (
	"encoding/json"
	"fmt"
	"strings"

	"hermes-agent/internal/database"
	"hermes-agent/internal/memory"
	"hermes-agent/internal/exporter"
)

type ToolDefinition struct {
	Type     string       `json:"type"`
	Function FunctionSpec `json:"function"`
}

type FunctionSpec struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

type ChannelSender interface {
	SendWhatsApp(phone, message string) error
	SendTelegram(chatID, message string) error
}

type TaskScheduler interface {
	ScheduleTask(task memory.ScheduledTask) error
}

type DebtManager interface {
	CreateDraftFromTool(reqJSON string) (string, error)
	ApproveAndStartFromTool(campaignID int64, cronExpr, messageTemplate, adminPhone string) (string, error)
	GetReportFromTool(campaignID int64, sendToManager bool) (string, error)
	ManageFromTool(campaignID int64, action string, targetID int64) (string, error)
}

type ToolContext struct {
	MemoryStore *memory.LocalStore
	DBManager   *database.Manager
	Intro       *database.Introspector
	Sender      ChannelSender
	Scheduler   TaskScheduler
	DebtManager DebtManager
}

func GetAvailableTools() []ToolDefinition {
	return []ToolDefinition{
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "search_memory_schema",
				Description: "البحث في ذاكرة SQLite المحلية عن الجداول المخزنة مسبقاً ومعانيها وهيكلها.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"keyword": map[string]interface{}{
							"type":        "string",
							"description": "كلمة للبحث في الذاكرة (اسم جدول أو مصطلح مثل 'حسابات', 'مبيعات', 'users')",
						},
					},
					"required": []string{"keyword"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "list_all_tables",
				Description: "جلب قائمة بجميع أسماء الجداول الموجودة في قاعدة البيانات المتصلة حالياً.",
				Parameters: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "inspect_table_columns",
				Description: "فحص أعمدة جدول معين وأنواع بياناتها ومفاتيحه مع عينة من الصفوف لفهم محتواه.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"table_name": map[string]interface{}{
							"type":        "string",
							"description": "اسم الجدول المراد فحصه بدقة",
						},
					},
					"required": []string{"table_name"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "save_table_to_memory",
				Description: "حفظ جدول تم اكتشافه حديثاً في الذاكرة المحلية (SQLite) لكي لا تحتاج لإعادة فحصه مستقبلاً.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"table_name": map[string]interface{}{
							"type":        "string",
							"description": "اسم الجدول",
						},
						"summary": map[string]interface{}{
							"type":        "string",
							"description": "ملخص الغرض من الجدول وطبيعة البيانات المخزنة به",
						},
						"columns_json": map[string]interface{}{
							"type":        "string",
							"description": "معلومات الأعمدة وتفاصيلها بتنسيق JSON",
						},
					},
					"required": []string{"table_name", "summary"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "run_sql_query",
				Description: "تنفيذ استعلام SQL في قاعدة البيانات المتصلة واسترجاع النتائج (يخضع لحماية وضع القراءة فقط).",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"sql_query": map[string]interface{}{
							"type":        "string",
							"description": "استعلام SQL المراد تنفيذه (مثلاً: SELECT * FROM users LIMIT 10)",
						},
					},
					"required": []string{"sql_query"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "create_scheduled_task",
				Description: "إنشاء مهمة فحص دورية مجدولة يقوم الوكيل بتنفيذها تلقائياً وإرسال النتائج عبر القناة المحددة. ملاحظة مهمة: هذه الأداة للتقارير والمهام الدورية الداخلية للمدير فقط، وممنوع استخدامها لمتابعة مديونيات العملاء (استخدم create_debt_campaign_draft و approve_and_start_debt_campaign).",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name": map[string]interface{}{
							"type":        "string",
							"description": "اسم وصفي للمهمة",
						},
						"cron_expr": map[string]interface{}{
							"type":        "string",
							"description": "تعبير الجدولة Cron (مثال: @hourly, @daily, 0 9 * * *)",
						},
						"task_prompt": map[string]interface{}{
							"type":        "string",
							"description": "السؤال أو الأمر الذي سينفذه الوكيل عند حلول الموعد",
						},
						"target_channel": map[string]interface{}{
							"type":        "string",
							"description": "قناة الإرسال: whatsapp أو telegram",
						},
						"target_recipient": map[string]interface{}{
							"type":        "string",
							"description": "رقم الهاتف للمستلم أو معرف التليجرام",
						},
					},
					"required": []string{"name", "cron_expr", "task_prompt", "target_channel", "target_recipient"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "send_whatsapp_alert",
				Description: "إرسال رسالة واتساب مهذبة ومنسقة لعميل أو مستلم محدد. يجب استدعاء هذه الأداة فوراً كلما طلب المدير توصيل رد أو رسالة إلى عميل («قوله / رد عليه / بلغه / أرسل له»). مهم: صُغ دائماً نصاً عربياً محترفاً ومناسباً للمستلم، وممنوع نقل كلام المدير العامي حرفياً، واذكر اسم الشركة/المنشأة المحدد في الإعدادات عند مخاطبة العملاء، ولا تستخدم هذه الأداة كبديل لبدء حملة متابعة مديونيات مجدولة.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"phone_number": map[string]interface{}{
							"type":        "string",
							"description": "رقم الهاتف متضمناً رمز الدولة بدون أصفار أو زائد",
						},
						"message": map[string]interface{}{
							"type":        "string",
							"description": "صياغة الرسالة النهائية المهذبة والواضحة الموجّهة للعميل مباشرة (وليس أمر المدير العامي الحرفي)",
						},
					},
					"required": []string{"phone_number", "message"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "export_data_report",
				Description: "إنشاء وتصدير كشوفات الحسابات والتقارير المالية وجداول البيانات إلى ملفات PDF أو Excel (XLSX) احترافية مع دعم كامل 100% للغة العربية واتجاه اليمين إلى اليسار (RTL). يُستخدم هذا الإجراء فوراً عندما يطلب المستخدم إنشاء كشف حساب، تصدير ملف، أو استخراج تقرير PDF أو Excel.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"format": map[string]interface{}{
							"type":        "string",
							"enum":        []string{"pdf", "excel", "xlsx"},
							"description": "صيغة الملف: 'pdf' أو 'excel'",
						},
						"title": map[string]interface{}{
							"type":        "string",
							"description": "عنوان الكشف أو التقرير باللغة العربية (مثلاً: 'كشف حساب حركة الصناديق 2026')",
						},
						"subtitle": map[string]interface{}{
							"type":        "string",
							"description": "عنوان فرعي أو اسم المنشأة أو الفترة المالية",
						},
						"columns": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "string",
							},
							"description": "قائمة عناوين الأعمدة باللغة العربية مرتبة من اليمين لليسار (مثلاً: ['م', 'رقم الحساب', 'اسم الحساب', 'العملة', 'مدين', 'دائن', 'الرصيد', 'البيان'])",
						},
						"rows": map[string]interface{}{
							"type": "array",
							"items": map[string]interface{}{
								"type": "array",
								"items": map[string]interface{}{
									"type": "string",
								},
							},
							"description": "مصفوفة صفوف البيانات",
						},
						"summary_notes": map[string]interface{}{
							"type":        "string",
							"description": "ملاحظات وإجماليات تظهر في أسفل الكشف (مثلاً: 'إجمالي الرصيد: 3,450,000 ريال | إجمالي الحركات: 45')",
						},
						"file_name": map[string]interface{}{
							"type":        "string",
							"description": "اسم مقترح للملف (مثلاً: 'statement_2026')",
						},
					},
					"required": []string{"format", "title", "columns", "rows"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_table_relationships",
				Description: "فحص واستكشاف العلاقات والروابط الخارجية (Foreign Keys) بين الجداول تلقائياً لمعرفة كيفية ربط الجداول ببعضها بدقة دون تخمين.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"table_name": map[string]interface{}{
							"type":        "string",
							"description": "اسم جدول معين لجلب علاقاته، أو تركه فارغاً لجلب أهم العلاقات في قاعدة البيانات",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "search_database_catalog",
				Description: "البحث الذكي المتقدم في كتالوج قاعدة البيانات (أسماء الجداول، أسماء الأعمدة، والتعليقات) مع دعم تلقائي لمرادفات الكلمات بالعربية والإنجليزية (مثل: عميل -> CUST, فاتورة -> BILL/INV, سند -> VOUCHER).",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"query": map[string]interface{}{
							"type":        "string",
							"description": "كلمة البحث (مثلاً: 'عميل', 'صندوق', 'رصيد', 'journal', 'invoice')",
						},
					},
					"required": []string{"query"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "inspect_column_values",
				Description: "فحص عينة من القيم الفريدة الأكثر تكراراً لعمود معين لفهم معانيه وتصنيفاته ورموزه (مثل أعمدة نوع الحساب، العملة، الحالة).",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"table_name": map[string]interface{}{
							"type":        "string",
							"description": "اسم الجدول",
						},
						"column_name": map[string]interface{}{
							"type":        "string",
							"description": "اسم العمود",
						},
						"limit": map[string]interface{}{
							"type":        "integer",
							"description": "أقصى عدد من القيم الفريدة (الافتراضي: 10)",
						},
					},
					"required": []string{"table_name", "column_name"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "list_database_views",
				Description: "استعراض كافة العروض والتقارير المبنية برمجياً في قاعدة البيانات (Views). العروض تمثل المنطق المحاسبي والمالي المعتمد في المنظومة وقراءتها تمنح فهماً عميقاً لكيفية عمل النظام.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"filter": map[string]interface{}{
							"type":        "string",
							"description": "كلمة مفتاحية اختيارية لتصفية أسماء الـ Views (مثل: Entry, Account, Trans, User, Bill, Balance)",
						},
					},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "inspect_view_definition",
				Description: "قراءة الكود المصدري لاستعلام الـ View (SQL Definition) لفهم المنطق الحسابي والربط بين الجداول والشروط المعتمدة في هذا النظام المحدد بدقة 100%.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"view_name": map[string]interface{}{
							"type":        "string",
							"description": "اسم العرض أو الـ View المطلوب فحص كودها (مثل: vewJournalEntries, vewCustomersAccounts, vewTransfers...)",
						},
					},
					"required": []string{"view_name"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "save_learned_insight",
				Description: "حفظ قاعدة محاسبية أو علاقة بين الجداول أو ملحوظة مكتشفة في ذاكرة التعلم الذاتي الدائمة للوكيل لكي يتذكرها دائماً في كل المحادثات المستقبلية.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"category": map[string]interface{}{
							"type":        "string",
							"description": "تصنيف المعرفة: 'schema' (هيكل الجداول), 'accounting' (قواعد محاسبية), 'business_logic' (منطق النظام), 'query_pattern' (طريقة استعلام)",
						},
						"title": map[string]interface{}{
							"type":        "string",
							"description": "عنوان المعرفة أو القاعدة المستفادة",
						},
						"insight": map[string]interface{}{
							"type":        "string",
							"description": "شرح وتفاصيل ما تم تعلمه وكيفية تطبيقه",
						},
						"sample_sql": map[string]interface{}{
							"type":        "string",
							"description": "استعلام SQL نموذجي يوضح القاعدة إن وجد",
						},
					},
					"required": []string{"category", "title", "insight"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "create_debt_campaign_draft",
				Description: "حفظ مسودة حملة متابعة مديونيات في النظام بعد اكتشاف العملاء المديونين وأرصدة حساباتهم وأرقام هواتفهم (من جداول الحسابات وجداول الرسائل/الواتساب)، دون إرسال أي رسالة واتساب قبل موافقة المدير.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"name": map[string]interface{}{
							"type":        "string",
							"description": "اسم وصفي لحملة التحصيل (مثلاً: تحصيل مديونيات فوق 10,000)",
						},
						"min_amount": map[string]interface{}{
							"type":        "number",
							"description": "الحد الأدنى للمديونية المطلوبة",
						},
						"currency": map[string]interface{}{
							"type":        "string",
							"description": "العملة الافتراضية (مثلاً: ريال يمني / ريال سعودي)",
						},
						"cron_expr": map[string]interface{}{
							"type":        "string",
							"description": "تعبير الجدولة اليومي الافتراضي '0 9 * * *'",
						},
						"message_template": map[string]interface{}{
							"type":        "string",
							"description": "قالب رسالة التذكير باستخدام المتغيرات {{name}} و {{balance}} و {{currency}} و {{company}} و {{assistant_name}} و {{assistant_role}} (يُفضّل تضمين {{company}} دائماً لإظهار اسم المنشأة)",
						},
						"balance_query_sql": map[string]interface{}{
							"type":        "string",
							"description": "استعلام SQL لإعادة فحص الرصيد الحي لعميل واحد باستخدام العنصر النائب {{ACCOUNT_ID}}",
						},
						"statement_query_sql": map[string]interface{}{
							"type":        "string",
							"description": "استعلام SQL لجلب آخر حركات/فواتير عميل واحد للمراجعة النصية باستخدام {{ACCOUNT_ID}}",
						},
						"targets": map[string]interface{}{
							"type":        "array",
							"description": "قائمة العملاء المديونين",
							"items": map[string]interface{}{
								"type": "object",
								"properties": map[string]interface{}{
									"account_id":    map[string]interface{}{"type": "string"},
									"customer_name": map[string]interface{}{"type": "string"},
									"phone":         map[string]interface{}{"type": "string"},
									"balance":       map[string]interface{}{"type": "number"},
									"currency":      map[string]interface{}{"type": "string"},
								},
								"required": []string{"account_id", "customer_name", "balance"},
							},
						},
					},
					"required": []string{"name", "targets"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "approve_and_start_debt_campaign",
				Description: "اعتماد وبدء جدولة ومراسلة حملة متابعة المديونيات عبر الواتساب فوراً بعد موافقة المستخدم الصريحة فقط.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"campaign_id": map[string]interface{}{
							"type":        "integer",
							"description": "رقم معرف الحملة المنشأة في المسودة",
						},
						"cron_expr": map[string]interface{}{
							"type":        "string",
							"description": "توقيت الجدولة اليومي (اختياري، الافتراضي 0 9 * * *)",
						},
						"message_template": map[string]interface{}{
							"type":        "string",
							"description": "تعديل نص الرسالة إذا طلب المستخدم تغييره (اختياري)",
						},
						"admin_phone": map[string]interface{}{
							"type":        "string",
							"description": "رقم واتساب المدير لتقارير الوعود بالسداد (اختياري)",
						},
					},
					"required": []string{"campaign_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "get_debt_campaign_report",
				Description: "جلب تقرير حملة متابعة المديونيات شاملاً قائمة العملاء الذين وعدوا بالسداد وتواريخهم وطلبات كشف الحساب، مع خيار إرساله للمدير عبر الواتساب.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"campaign_id": map[string]interface{}{
							"type":        "integer",
							"description": "رقم معرف الحملة",
						},
						"send_to_manager": map[string]interface{}{
							"type":        "boolean",
							"description": "true لإرسال التقرير فوراً عبر الواتساب للمدير",
						},
					},
					"required": []string{"campaign_id"},
				},
			},
		},
		{
			Type: "function",
			Function: FunctionSpec{
				Name:        "manage_debt_campaign",
				Description: "إدارة حملة متابعة المديونيات: إيقاف مؤقت (pause)، استئناف (resume)، إلغاء (cancel)، تشغيل فوري (run_now)، أو إيقاف مراسلة عميل معين (stop_customer).",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"campaign_id": map[string]interface{}{"type": "integer"},
						"action": map[string]interface{}{
							"type": "string",
							"enum": []string{"pause", "resume", "cancel", "run_now", "stop_customer"},
						},
						"target_id": map[string]interface{}{"type": "integer"},
					},
					"required": []string{"campaign_id", "action"},
				},
			},
		},
	}
}

// ExecuteTool runs the requested tool
func ExecuteTool(ctx *ToolContext, name string, argsJSON string) (string, error) {
	switch name {
	case "search_memory_schema":
		var args struct {
			Keyword string `json:"keyword"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		items, err := ctx.MemoryStore.SearchSchemaMemory(args.Keyword)
		if err != nil {
			return "", fmt.Errorf("failed to search schema memory: %w", err)
		}
		if len(items) == 0 {
			return "لم يتم العثور على أي جداول مسجلة في الذاكرة تطابق هذه الكلمة.", nil
		}
		b, _ := json.MarshalIndent(items, "", "  ")
		return string(b), nil

	case "list_all_tables":
		tables, err := ctx.Intro.ListAllTables()
		if err != nil {
			return "", fmt.Errorf("failed to list tables: %w", err)
		}
		b, _ := json.MarshalIndent(tables, "", "  ")
		return string(b), nil

	case "inspect_table_columns":
		var args struct {
			TableName string `json:"table_name"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		detail, err := ctx.Intro.InspectTableColumns(args.TableName)
		if err != nil {
			return "", fmt.Errorf("failed to inspect table '%s': %w", args.TableName, err)
		}
		// Auto-save to schema memory so the table structure is remembered
		if ctx.MemoryStore != nil {
			colNames := make([]string, 0, len(detail.Columns))
			for _, c := range detail.Columns {
				colNames = append(colNames, c.Name)
			}
			summary := fmt.Sprintf("جدول %s يحتوي على الأعمدة: %s", args.TableName, strings.Join(colNames, ", "))
			_ = ctx.MemoryStore.SaveSchemaItem(&memory.SchemaItem{
				TableName:   args.TableName,
				Summary:     summary,
				ColumnsJSON: detail.ToJSON(),
			})
		}
		return detail.ToJSON(), nil

	case "save_table_to_memory":
		var args struct {
			TableName   string `json:"table_name"`
			Summary     string `json:"summary"`
			ColumnsJSON string `json:"columns_json"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		item := &memory.SchemaItem{
			TableName:   args.TableName,
			Summary:     args.Summary,
			ColumnsJSON: args.ColumnsJSON,
		}
		if err := ctx.MemoryStore.SaveSchemaItem(item); err != nil {
			return "", fmt.Errorf("failed to save table to memory: %w", err)
		}
		return fmt.Sprintf("تم بنجاح حفظ هيكل ووصف جدول '%s' في الذاكرة المحلية للوكيل.", args.TableName), nil

	case "run_sql_query":
		var args struct {
			SQLQuery string `json:"sql_query"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		res, err := ctx.DBManager.ExecuteQuery(args.SQLQuery, 100)
		if err != nil {
			return "", fmt.Errorf("خطأ أثناء تنفيذ الاستعلام: %w", err)
		}
		return res.ToJSON(), nil

	case "create_scheduled_task":
		var args struct {
			Name            string `json:"name"`
			CronExpr        string `json:"cron_expr"`
			Prompt          string `json:"task_prompt"`
			Channel         string `json:"target_channel"`
			TargetRecipient string `json:"target_recipient"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		task := memory.ScheduledTask{
			Name:            args.Name,
			CronExpr:        args.CronExpr,
			Prompt:          args.Prompt,
			Channel:         args.Channel,
			TargetRecipient: args.TargetRecipient,
			Enabled:         true,
		}
		if err := ctx.MemoryStore.AddScheduledTask(&task); err != nil {
			return "", fmt.Errorf("failed to save task: %w", err)
		}
		if ctx.Scheduler != nil {
			if err := ctx.Scheduler.ScheduleTask(task); err != nil {
				return "", fmt.Errorf("saved to db but failed to schedule in cron: %w", err)
			}
		}
		return fmt.Sprintf("تم بنجاح إنشاء المهمة المجدولة '%s' برقم معرّف %d.", task.Name, task.ID), nil

	case "send_whatsapp_alert":
		var args struct {
			PhoneNumber string `json:"phone_number"`
			Message     string `json:"message"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		if ctx.Sender == nil {
			return "", fmt.Errorf("قناة الواتساب غير مهيأة أو غير متصلة")
		}
		if err := ctx.Sender.SendWhatsApp(args.PhoneNumber, args.Message); err != nil {
			return "", fmt.Errorf("فشل إرسال رسالة الواتساب: %w", err)
		}
		if ctx.MemoryStore != nil {
			if c, tgt, err := ctx.MemoryStore.GetActiveDebtTargetByPhone(args.PhoneNumber); err == nil && c != nil && tgt != nil {
				_ = ctx.MemoryStore.AddChatMessage(&memory.ChatMessage{
					SessionID: memory.DebtCustomerSessionID(c.ID, tgt.ID),
					Role:      "assistant",
					Content:   args.Message,
				})
			}
		}
		return fmt.Sprintf("تم إرسال الرسالة بنجاح إلى الرقم %s:\n%s", args.PhoneNumber, args.Message), nil

		case "export_data_report":
		var req exporter.ExportRequest
		if err := json.Unmarshal([]byte(argsJSON), &req); err != nil {
			return "", fmt.Errorf("بيانات التصدير غير صالحة: %w", err)
		}
		res, err := exporter.Export(req)
		if err != nil {
			return "", fmt.Errorf("فشل إنشاء وتصدير الملف: %w", err)
		}
		return fmt.Sprintf("تم إنشاء وتصدير الملف بنجاح!\nرابط التحميل المباشر: %s\nاسم الملف: %s\nحجم الملف: %s\nعدد السجلات: %d\n\nالرابط المنسق لوضعه في رسالتك للمستخدم:\n%s", res.DownloadURL, res.FileName, res.FileSize, res.RowsCount, res.MarkdownLink), nil

	case "get_table_relationships":
		var args struct {
			TableName string `json:"table_name"`
		}
		_ = json.Unmarshal([]byte(argsJSON), &args)
		rels, err := ctx.Intro.GetTableRelationships(args.TableName)
		if err != nil {
			return "", fmt.Errorf("خطأ أثناء جلب علاقات الجداول: %w", err)
		}
		if len(rels) == 0 {
			return "لم يتم العثور على علاقات مفاتيح أجنبية (Foreign Keys) مسجلة رسمياً لهذا الجدول.", nil
		}
		b, _ := json.MarshalIndent(rels, "", "  ")
		return string(b), nil

	case "search_database_catalog":
		var args struct {
			Query string `json:"query"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		res, err := ctx.Intro.SearchDatabaseCatalog(args.Query)
		if err != nil {
			return "", fmt.Errorf("خطأ أثناء البحث في كتالوج قاعدة البيانات: %w", err)
		}
		if len(res) == 0 {
			return fmt.Sprintf("لم يتم العثور على أي جداول أو أعمدة تطابق مصطلح البحث '%s'.", args.Query), nil
		}
		b, _ := json.MarshalIndent(res, "", "  ")
		return string(b), nil

	case "inspect_column_values":
		var args struct {
			TableName  string `json:"table_name"`
			ColumnName string `json:"column_name"`
			Limit      int    `json:"limit"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		if args.Limit <= 0 {
			args.Limit = 10
		}
		vals, err := ctx.Intro.InspectColumnValues(args.TableName, args.ColumnName, args.Limit)
		if err != nil {
			return "", fmt.Errorf("خطأ أثناء فحص قيم العمود: %w", err)
		}
		if len(vals) == 0 {
			return fmt.Sprintf("العمود %s في جدول %s لا يحتوي على بيانات أو فارغ تماماً.", args.ColumnName, args.TableName), nil
		}
		b, _ := json.MarshalIndent(vals, "", "  ")
		return string(b), nil

	case "list_database_views":
		var args struct {
			Filter string `json:"filter"`
		}
		_ = json.Unmarshal([]byte(argsJSON), &args)
		views, err := ctx.Intro.ListAllViews(args.Filter)
		if err != nil {
			return "", fmt.Errorf("خطأ أثناء استعراض الـ Views: %w", err)
		}
		if len(views) == 0 {
			return "لم يتم العثور على أي عروض (Views) مطابقة في قاعدة البيانات.", nil
		}
		b, _ := json.MarshalIndent(views, "", "  ")
		return string(b), nil

	case "inspect_view_definition":
		var args struct {
			ViewName string `json:"view_name"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		def, err := ctx.Intro.InspectViewDefinition(args.ViewName)
		if err != nil {
			return "", fmt.Errorf("خطأ أثناء قراءة كود الـ View: %w", err)
		}
		return fmt.Sprintf("[تعريف العرض البرمجي: %s]\n%s", args.ViewName, def), nil

	case "save_learned_insight":
		var args struct {
			Category  string `json:"category"`
			Title     string `json:"title"`
			Insight   string `json:"insight"`
			SampleSQL string `json:"sample_sql"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		item := &memory.LearnedInsight{
			Category:  args.Category,
			Title:     args.Title,
			Insight:   args.Insight,
			SampleSQL: args.SampleSQL,
			Source:    "auto",
		}
		if err := ctx.MemoryStore.AddLearnedInsight(item); err != nil {
			return "", fmt.Errorf("فشل حفظ المعرفة في الذاكرة: %w", err)
		}
		return fmt.Sprintf("تم بنجاح حفظ القاعدة المستفادة في ذاكرة التعلم الذاتي: '%s' برقم معرّف %d.", item.Title, item.ID), nil

	case "create_debt_campaign_draft":
		if ctx.DebtManager == nil {
			return "", fmt.Errorf("محرك متابعة المديونيات غير مهيأ")
		}
		return ctx.DebtManager.CreateDraftFromTool(argsJSON)

	case "approve_and_start_debt_campaign":
		if ctx.DebtManager == nil {
			return "", fmt.Errorf("محرك متابعة المديونيات غير مهيأ")
		}
		var args struct {
			CampaignID      int64  `json:"campaign_id"`
			CronExpr        string `json:"cron_expr"`
			MessageTemplate string `json:"message_template"`
			AdminPhone      string `json:"admin_phone"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		return ctx.DebtManager.ApproveAndStartFromTool(args.CampaignID, args.CronExpr, args.MessageTemplate, args.AdminPhone)

	case "get_debt_campaign_report":
		if ctx.DebtManager == nil {
			return "", fmt.Errorf("محرك متابعة المديونيات غير مهيأ")
		}
		var args struct {
			CampaignID    int64 `json:"campaign_id"`
			SendToManager bool  `json:"send_to_manager"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		return ctx.DebtManager.GetReportFromTool(args.CampaignID, args.SendToManager)

	case "manage_debt_campaign":
		if ctx.DebtManager == nil {
			return "", fmt.Errorf("محرك متابعة المديونيات غير مهيأ")
		}
		var args struct {
			CampaignID int64  `json:"campaign_id"`
			Action     string `json:"action"`
			TargetID   int64  `json:"target_id"`
		}
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		return ctx.DebtManager.ManageFromTool(args.CampaignID, args.Action, args.TargetID)

	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}
