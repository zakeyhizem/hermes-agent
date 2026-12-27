(function () {
    const STORAGE_KEY = 'orvio_lang';
    const AR_MAP = {
    "The browser blocks microphone access on insecure origins. Please open the app over HTTPS (e.g., https://your-domain.com) or localhost.": "المتصفح يمنع الوصول للميكروفون على هذا الرابط غير المشفر. يرجى فتح النظام عبر HTTPS (مثل https://your-domain.com) أو localhost.",
    "Microphone permission was denied by the browser. Please allow microphone access and try again.": "تم رفض إذن الميكروفون من المتصفح. يرجى السماح بالوصول للميكروفون والمحاولة مجدداً.",
    "Could not start microphone: ": "تعذر تشغيل الميكروفون: ",
    "A voice connection error occurred.": "حدث خطأ في الاتصال الصوتي",
    "Live voice stream disconnected from the server.": "انقطع اتصال البث الصوتي بالخادم.",
    "Switch to Light Mode": "التبديل إلى الوضع الفاتح",
    "Switch to Dark Mode": "التبديل إلى الوضع الداكن",
    "Sign in to Orvio AI": "تسجيل الدخول إلى Orvio AI",
    "Enter your username, email, or phone number to continue": "أدخل اسم المستخدم أو البريد أو رقم الهاتف للمتابعة",
    "Username / Email / Phone": "اسم المستخدم / البريد / رقم الهاتف",
    "Enter your phone number, username, or email": "أدخل رقم هاتفك أو اسم المستخدم أو البريد",
    "Password": "كلمة المرور",
    "Remember me for faster sign-in": "حفظ بياناتي لتسجيل الدخول بشكل أسرع",
    "Sign In": "تسجيل الدخول",
    "Expand Sidebar": "توسيع القائمة الجانبية",
    "New Chat": "دردشة جديدة",
    "Search Chats": "بحث في المحادثات",
    "Recent Chats": "المحادثات الأخيرة",
    "Profile": "الملف الشخصي",
    "Hide Sidebar": "إخفاء القائمة الجانبية",
    "Search chats...": "بحث في المحادثات...",
    "Scheduled Tasks": "المهام المجدولة",
    "Debt Follow-Up": "متابعة المديونيات",
    "Archived Chats": "المحادثات المؤرشفة",
    "Images": "الصور",
    "Library": "المكتبة",
    "Plugins": "المكونات الإضافية",
    "Explore": "استكشاف",
    "results": "نتيجة",
    "New conversation": "محادثة جديدة",
    "WhatsApp": "واتساب",
    "Telegram": "تليجرام",
    "Pinned to top": "مثبتة في الأعلى",
    "Processing response and analysis in this chat...": "جاري معالجة الرد والتحليل في هذه المحادثة...",
    "Response completed! Click to open chat": "اكتملت الإجابة بنجاح! انقر لفتح المحادثة",
    "Completed": "اكتملت",
    "More options": "المزيد من الخيارات",
    "Unpin": "إلغاء التثبيت",
    "Pin": "تثبيت",
    "Rename": "تعديل",
    "Archive": "أرشفة",
    "Delete": "حذف",
    "No chats match your search": "لا توجد محادثات تطابق البحث",
    "Profile Settings": "البيانات الشخصية",
    "Settings": "الإعدادات",
    "Sign Out": "تسجيل الخروج",
    "Admin": "المدير",
    "Super Admin (Owner)": "المدير العام (المؤسس)",
    "Demo User": "مستخدم تجريبي (Demo)",
    "Drag to resize sidebar (double-click to reset)": "اسحب لتكبير أو تصغير القائمة الجانبية (انقر مرتين للضبط الافتراضي)",
    "Sidebar & Conversations": "القائمة الجانبية والمحادثات",
    "User:": "المستخدم:",
    "Started:": "بدأت المحادثة:",
    "Demo Mode": "نسخة تجريبية (Demo)",
    "Export chat as JSON": "تصدير المحادثة بصيغة JSON",
    "Click to jump to question": "انقر للانتقال للسؤال",
    "Processing and analyzing...": "جاري المعالجة والتحليل...",
    "Click to jump": "انقر للانتقال",
    "Question group": "مجموعة أسئلة",
    "Jump to bottom": "الانتقال لأسفل",
    "Ready when you are.": "جاهز عندما تكون جاهزًا.",
    "Refresh smart suggestions based on your data": "تحديث واستكشاف أسئلة ذكية جديدة بحسب بياناتك",
    "Copied": "تم النسخ",
    "Copy question": "نسخ السؤال",
    "Regenerate response": "إعادة توليد الإجابة",
    "Edit question": "تعديل السؤال",
    "Rollback (remove following replies and restore question to input)": "تراجع (حذف الردود اللاحقة وإعادة السؤال لحقل الإدخال)",
    "Worked for ": "استغرق العمل ",
    "Copy command": "نسخ الأمر",
    "Copied!": "تم النسخ!",
    "Copy response": "نسخ الرد",
    "Regenerate": "إعادة التوليد",
    "Thinking... ": "جاري التفكير... ",
    "Analyzing request and exploring database...": "جاري تحليل الطلب واستكشاف قاعدة البيانات...",
    "Remove attachment": "إزالة الملف",
    "Queued questions (": "طابور الأسئلة قيد الانتظار (",
    "Clear queue": "مسح الطابور",
    "Cancel question": "إلغاء السؤال",
    "Attach file": "إرفاق ملف",
    "Ask Orvio AI...": "اسأل Orvio AI...",
    "Stop response immediately": "إيقاف الإجابة فوراً",
    "Open active live voice call": "فتح نافذة المحادثة الصوتية النشطة",
    "Start live voice conversation": "بدء محادثة صوتية مباشرة",
    "Add to question queue (Enter)": "إضافة إلى طابور الأسئلة (Enter)",
    "Send (Enter)": "إرسال (Enter)",
    "You: ": "أنت: ",
    "Retry": "إعادة المحاولة",
    "Connecting...": "جاري الاتصال...",
    "Assistant is speaking...": "المساعد يتحدث الآن...",
    "Running system action...": "جاري التنفيذ في النظام...",
    "Voice connection failed": "تعذر الاتصال الصوتي",
    "Microphone muted": "الميكروفون مكتوم",
    "Live voice active — go ahead and speak": "بث صوتي مباشر — تفضل بالحديث",
    "Interrupt assistant": "مقاطعة المساعد",
    "Unmute microphone": "إلغاء كتم الميكروفون",
    "Mute microphone": "كتم الميكروفون",
    "Chat & Live Voice settings": "إعدادات الدردشة والصوت المباشر",
    "Expand voice call window": "توسيع نافذة المحادثة الصوتية",
    "Expand": "توسيع",
    "End voice conversation": "إيقاف المحادثة الصوتية",
    "Orvio AI can make mistakes. Verify important information.": "قد يخطئ Orvio AI. تحقق من المعلومات المهمة.",
    "Back to chat": "العودة للدردشة",
    "Scheduled Tasks & Proactive Monitoring": "المهام المجدولة والمراقبة الاستباقية",
    "Periodic checks and automated reports via WhatsApp or Telegram.": "فحص دوري وإرسال تقارير عبر واتساب أو تليجرام.",
    "Add Task": "إضافة مهمة",
    "Run Now": "تشغيل الآن",
    "Add Recurring Task": "إضافة مهمة دورية",
    "Task Name": "اسم المهمة",
    "Invoice Audit": "فحص الفواتير",
    "Cron Expression": "تعبير Cron",
    "@hourly or @daily": "@hourly أو @daily",
    "Channel": "القناة",
    "Recipient": "رقم المستلم",
    "Prompt or Instruction": "الأمر أو السؤال",
    "Save": "حفظ",
    "Cancel": "إلغاء",
    "Back": "عودة",
    "Debt Follow-Up & Reconciliation Campaigns": "حملات متابعة المديونيات والمطابقة",
    "Automated daily WhatsApp follow-ups, instant stop on promise-to-pay, and isolated customer reconciliation.": "جدولة يومية تلقائية عبر واتساب، إيقاف فوري عند الوعد بالسداد، ومطابقة نصية معزولة للعملاء.",
    "Refresh": "تحديث",
    "Follow up on customers who owe more than 10,000 and prepare a WhatsApp campaign draft": "تابع لي العملاء المديونين لنا بمبلغ أكثر من 10000 وجهز مسودة للمراسلة عبر الواتساب",
    "New AI Campaign": "حملة جديدة بالذكاء الاصطناعي",
    "No debt follow-up campaigns yet": "لا توجد حملات متابعة مديونيات بعد",
    "Ask the agent in chat: \"Follow up with debtors owing over 10,000 and draft messages\" to discover balances and prepare a campaign.": "اطلب من الوكيل في الدردشة: «تابع لي المديونين بأكثر من 10000 وأرسل لهم رسائل» ليبدأ بالاكتشاف وتجهيز المسودة.",
    "Draft awaiting approval": "مسودة بانتظار الموافقة",
    "Active (Daily)": "نشطة (يومية)",
    "Paused": "متوقفة مؤقتاً",
    "Cancelled": "ملغاة",
    "Customers: ": "العملاء: ",
    "Promised to pay: ": "وعدوا بالسداد: ",
    "Statement requests: ": "طلبات كشف حساب: ",
    "Active follow-up: ": "قيد المتابعة: ",
    "Details": "التفاصيل",
    "Chat Log": "سجل المحادثة",
    "Approve & Schedule": "موافقة وبدء الجدولة",
    "Pause": "إيقاف مؤقت",
    "Resume": "استئناف",
    "Send promise-to-pay report to manager WhatsApp": "إرسال تقرير الوعود بالسداد لواتساب المدير",
    "Manager Report": "تقرير المدير",
    "Total Customers": "إجمالي العملاء",
    "Promised to Pay (Stopped)": "وعدوا بالسداد (موقوف)",
    "Stamped Statement Requests": "طلبات كشف مختوم",
    "Daily Follow-Up": "قيد المتابعة اليومية",
    "Disputes": "اعتراضات",
    "All": "الكل",
    "Promised to Pay": "وعدوا بالسداد",
    "Statement Requests": "طلبات كشف حساب",
    "Paid": "تم السداد",
    "Send Promise Report to Manager": "إرسال تقرير الوعود للمدير الآن",
    "Customer": "العميل",
    "Phone": "الهاتف",
    "Balance": "الرصيد",
    "Status": "الحالة",
    "Promise Details / Last Reply": "تفاصيل الوعد / آخر رد",
    "Messages": "الرسائل",
    "Actions": "إجراء",
    "No phone": "بدون رقم",
    "Due: ": "الموعد: ",
    " | Amount: ": " | المبلغ: ",
    "View full conversation history with this customer": "عرض تفاصيل المحادثة الكاملة مع هذا العميل",
    "Re-enable messaging for this customer": "إعادة تفعيل مراسلة هذا العميل",
    "Enable": "تفعيل",
    "Stop messaging this customer": "إيقاف مراسلة هذا العميل",
    "Stop": "إيقاف",
    "Mark as paid": "تحديد كمسدد",
    "Customer Conversation Log": "سجل محادثة العميل",
    "Refresh log": "تحديث السجل",
    "Close": "إغلاق",
    "Promise date: ": "موعد السداد: ",
    "Note: ": "ملاحظة: ",
    "Stamped official statement requested": "طلب كشف حساب رسمي مختوم",
    "Loading conversation history...": "جاري تحميل سجل المحادثة...",
    "No messages recorded in this log yet": "لا توجد رسائل مسجلة في السجل بعد",
    "Previous follow-up messages sent: ": "عدد رسائل المتابعة المرسلة سابقاً: ",
    "Last reply from customer: ": "آخر رد من العميل: ",
    "AI Agent": "الوكيل الذكي",
    "Isolated from main chat conversations": "سجل محادثة معزول عن المحادثات الرئيسية",
    " messages": " رسالة",
    "Live Voice Stream": "بث صوتي مباشر",
    "Minimize to bottom chat bar": "تصغير إلى شريط المحادثة السفلي",
    "Minimize": "تصغير",
    "Connecting to live voice...": "جاري الاتصال بالمحادثة الصوتية...",
    "Assistant is speaking now...": "يتحدث المساعد الآن...",
    "Searching and executing in the system...": "جاري البحث والتنفيذ في النظام...",
    "Could not complete voice connection": "تعذر إكمال الاتصال الصوتي",
    "Listening... go ahead and speak": "أتصنت إليك... تفضل بالحديث",
    "Your live transcript will appear here, and data/reports are saved automatically to the chat.": "سيظهر هنا النص المباشر لما تتحدثان به، وتُحفظ البيانات والتقارير تلقائياً في الدردشة.",
    "Unmute audio": "إلغاء كتم الصوت",
    "Stop assistant speech and listen to you": "إيقاف حديث المساعد والاستماع لك",
    "Interrupt": "مقاطعة",
    "Open live voice settings": "فتح إعدادات الصوت المباشر",
    "Open Settings": "فتح الإعدادات",
    "Retry voice connection": "إعادة محاولة الاتصال الصوتي",
    "End call": "إنهاء المحادثة الصوتية",
    "End": "إنهاء",
    "You can restore any conversation at any time back to your active list": "يمكنك استعادة أي محادثة في أي وقت لتعود إلى قائمتك النشطة",
    "Previous conversation": "محادثة سابقة",
    "Restore conversation to active list": "استعادة المحادثة للقائمة النشطة",
    "Restore": "استعادة",
    "Open conversation": "فتح المحادثة",
    "Delete permanently": "حذف نهائي",
    "No archived conversations yet": "لا توجد محادثات مؤرشفة حالياً",
    "Databases": "قواعد البيانات",
    "Demo preview mode": "وضع العرض التجريبي",
    "AI Engine": "الذكاء الاصطناعي",
    "Live Voice": "الصوت المباشر",
    "Channels & Security": "القنوات والأمان",
    "Self-Learning": "التعلم الذاتي",
    "Schema Memory": "ذاكرة الجداول",
    "Users": "المستخدمين",
    "Editing disabled in Demo Mode": "تعديل البيانات معطل في النسخة التجريبية",
    "Database Connection Settings": "إعدادات الاتصال بقواعد البيانات",
    "AI Engine Configuration": "إعدادات محرك الذكاء الاصطناعي",
    "Live Voice Model Settings (Gemini Live)": "إعدادات نماذج الصوت المباشر (Gemini Live)",
    "Messaging Channels & Security Settings": "إعدادات قنوات المراسلة والأمان",
    "Self-Learning Rules & Knowledge (Golden Rules)": "قواعد ومعارف التعلم الذاتي (قواعد ذهبية)",
    "Discovered Schema Memory": "ذاكرة الجداول المستكشفة",
    "System User Management": "إدارة مستخدمي النظام",
    "Preview Only": "للمعاينة فقط",
    "Settings and credentials are masked to protect the demo environment. Only administrators can make changes.": "الإعدادات والبيانات معروضة بشكل مموه ومحمية لحماية بيئة العرض التجريبية، والتعديل متاح للمدير العام فقط.",
    "Read-Only": "للقراءة فقط",
    "Query Guard Protection": "وضع حماية الاستعلامات",
    "Block UPDATE, DELETE, and INSERT statements in Read-Only mode.": "منع استعلامات التعديل والحذف في وضع القراءة فقط.",
    "Read-Only Mode (Safe)": "وضع القراءة فقط (آمن)",
    "Read & Write Mode": "وضع القراءة والكتابة",
    "Choose database type to load defaults:": "اختر نوع القاعدة لتحميل الإعدادات الافتراضية:",
    "Host": "المضيف (Host)",
    "Port": "المنفذ (Port)",
    "Database Name": "اسم القاعدة",
    "Username": "المستخدم",
    "Database File Path": "مسار ملف قاعدة البيانات (File Path)",
    "View Tables →": "عرض الجداول ←",
    "Current table: ": "الجدول الحالي: ",
    "Progress: ": "التقدم: ",
    "This database is already indexed: ": "هذه القاعدة مستكشفة مسبقاً: تم تلخيص وحفظ ",
    " tables summarized and stored in memory.": " جدولاً في ذاكرة النظام.",
    "Manage Discovered Tables →": "إدارة الجداول المستكشفة ←",
    "Test Connection": "اختبار الاتصال",
    "Save & Connect": "حفظ وتفعيل الاتصال",
    "Explore & Analyze Tables Now": "استكشاف وتحليل الجداول الآن",
    "Database settings are protected and read-only in Demo Mode.": "إعدادات قاعدة البيانات محمية ومتاحة للاستعراض فقط في وضع Demo.",
    "Company & Employee Identity": "هوية الشركة والموظف",
    "Company / Organization Name": "اسم الشركة / المنشأة",
    "e.g., Horizon Trading Co.": "مثال: شركة الأفق للتجارة",
    "Display Name (used when asked \"Who are you?\")": "الاسم (يرد به عند السؤال «من أنت»)",
    "e.g., Alex Morgan": "مثال: أحمد خالد",
    "Job Title / Role": "المسمى الوظيفي",
    "e.g., Accounts Officer or Collections Lead": "مثال: موظف حسابات أو مسؤول التحصيل",
    "Identity preview when asked \"Who are you?\":": "معاينة التعريف عند السؤال «من أنت؟»:",
    "Primary Chat & Reasoning Provider": "مزود الدردشة والتحليل الأساسي (Chat Provider)",
    "Local Ollama": "Ollama محلي",
    "Custom": "مخصص (Custom)",
    "Chat API Key": "مفتاح مزود الدردشة (Chat API Key)",
    "Shared for chat & Google services (unless overridden below)": "موحّد للمحادثة وخدمات Google (ما لم تضع مفتاحاً مستقلاً)",
    "Optional — Local Ollama works without an API key": "اختياري — Ollama المحلي يعمل بدون مفتاح API",
    "Chat provider only — independent from Google auxiliary key": "خاص بمزود الدردشة فقط — مستقل عن مفتاح خدمات Google",
    "Optional for local server...": "اختياري للخادم المحلي...",
    "AIzaSy... or sk-...": "AIzaSy... أو sk-...",
    "Base URL Endpoint": "رابط الواجهة (Base URL Endpoint)",
    "Primary Chat Model": "نموذج المحادثة الأساسي",
    "Google Gemini 3.5 Flash Lite (Fast & Stable)": "Google Gemini 3.5 Flash Lite (المستقر والسريع)",
    "Ollama Qwen 2.5 (14B Local)": "Ollama Qwen 2.5 (14B محلي)",
    "Ollama Qwen 3 (14B Local)": "Ollama Qwen 3 (14B محلي)",
    "Ollama Llama 3.1 (8B Local)": "Ollama Llama 3.1 (8B محلي)",
    "Escalation Model for Complex Analysis": "نموذج الترقية للتحليل المعقد",
    "Optional (leave blank for local model)": "اختياري (اتركه فارغاً للنموذج المحلي)",
    "Temperature: ": "درجة الإبداع (Temperature): ",
    "Google Auxiliary Services Key (Independent from Chat)": "مفتاح خدمات Google المساندة (مستقل عن الدردشة)",
    "Decision 2 • Embedding 2 • Live Voice • WhatsApp Media": "Decision 2 • Embedding 2 • الصوت المباشر • وسائط واتساب",
    "Optional here (chat API key is reused automatically)": "اختياري هنا (يُستخدم مفتاح الدردشة تلقائياً)",
    "Enter a Google Gemini key for Live Voice/Decision/Embeddings (or leave blank for 100% local mode)": "أدخل مفتاح Google Gemini هنا لاستمرار الصوت والقرارات (أو اتركه فارغاً للوضع المحلي الكامل)",
    "When using another chat provider (OpenAI, DeepSeek, or local Ollama), this key keeps Live Voice, Decision routing, and media active independently. Leave empty and disable Decision/Embedding below for 100% local privacy with Ollama.": "عند اختيار مزود دردشة آخر (مثل OpenAI أو DeepSeek أو Ollama محلي)، يبقى هذا المفتاح لتشغيل الصوت المباشر والقرارات والملفات بشكل مستقل؛ ولخصوصية 100% محلياً مع Ollama اترك هذا الحقل فارغاً وأوقف القرارات والتضمين أدناه.",
    "Decision & Routing Model (Gemini Decision 2)": "نموذج القرارات والتوجيه (Gemini Decision 2)",
    "Active (Phase 1)": "مفعّل بالمرحلة 1",
    "Routes requests in ~150ms with zero output tokens and classifies WhatsApp debtor replies.": "يوجّه الطلبات خلال ~150ms بصفر توكنات إخراج، ويصنّف ردود المدينين على الواتساب.",
    "Decision Model ID": "معرف نموذج القرارات",
    "Testing Decision 2...": "جاري اختبار Decision 2...",
    "Test Gemini Decision 2": "اختبار Gemini Decision 2",
    "Auto-escalate complex analytics to stronger model": "ترقية تلقائية للنموذج الأقوى عند التحليلات المعقدة",
    "Auto-classify WhatsApp debtor replies": "تصنيف ردود المدينين في الواتساب تلقائياً",
    "Semantic Search & Files (Embedding 2)": "البحث والملفات (Embedding 2)",
    "Live Voice (Gemini 4 Live)": "الصوت المباشر (Gemini 4 Live)",
    "Ready with shared key": "جاهز بالمفتاح الموحّد",
    "Waiting for Gemini key": "بانتظار مفتاح Gemini",
    "Configure voice & tone (": "ضبط الصوت والنبرة (",
    "Test Model": "اختبار الموديل",
    "Save Settings": "حفظ الإعدادات",
    "AI engine settings are protected in Demo Mode and cannot be modified.": "إعدادات محرك الذكاء الاصطناعي محمية في النسخة التجريبية ولا يمكن تعديلها.",
    "Enable Live Voice Conversation (Gemini 4 Live)": "تفعيل المحادثة الصوتية المباشرة (Gemini 4 Live)",
    "Independent live voice settings connected to the same database and agent tools.": "إعدادات مستقلة لنماذج الصوت المباشر تتصل بنفس قاعدة البيانات وأدوات الوكيل.",
    "Use the same API key as the chat model (Unified Platform Key)": "استخدام نفس مفتاح API الخاص بنموذج المحادثة (مفتاح المنصة الموحّد)",
    "Automatically linked to the primary Google Gemini key saved in the AI Engine tab.": "مربوط تلقائياً بمفتاح Google Gemini الرئيسي المحفوظ في تبويب «الذكاء الاصطناعي».",
    "Google Gemini Live API Key (Custom)": "مفتاح Google Gemini Live API Key (مخصص)",
    "Live Voice Model ID": "نموذج الصوت المباشر (Live Model ID)",
    "Google Gemini 4 Live (Latest & Fastest)": "Google Gemini 4 Live (الأحدث والأسرع)",
    "Voice Tone & Speaker Gender": "نبرة الصوت وجنس المتحدث",
    "Aoede — Female (Warm & Balanced)": "Aoede — أنثى (ناعم ومتزن)",
    "Kore — Female (Clear & Formal)": "Kore — أنثى (واضح ورسمي)",
    "Zephyr — Female (Bright & Smooth)": "Zephyr — أنثى (مشرق وسلس)",
    "Leda — Female (Youthful & Calm)": "Leda — أنثى (شبابي وهادئ)",
    "Puck — Male (Energetic & Fast)": "Puck — ذكر (حيوي وسريع)",
    "Charon — Male (Deep & Calm)": "Charon — ذكر (عميق وهادئ)",
    "Fenrir — Male (Strong & Bold)": "Fenrir — ذكر (قوي وحماسي)",
    "Orus — Male (Firm & Formal)": "Orus — ذكر (حازم ورسمي)",
    "WhatsApp Voice & Reply Settings": "إعدادات الصوت والردود عبر الواتساب",
    "WhatsApp Reply Mode": "طريقة الرد على الواتساب",
    "Smart Auto — text for text, voice note for voice note (Recommended)": "تلقائي ذكي — النص بنص، والصوت برسالة صوتية (موصى به)",
    "Always send WhatsApp voice notes": "رسائل صوتية دائماً عبر الواتساب",
    "Always send text messages (still understands voice notes)": "رسائل نصية دائماً (مع فهم الصوتيات الواردة)",
    "Text-to-Speech Model (WhatsApp TTS)": "نموذج تحويل النص إلى صوت (WhatsApp TTS)",
    "Voice Conversation Language": "لغة المحادثة الصوتية",
    "Arabic (Default)": "العربية (الافتراضي)",
    "Auto-detect speaker language": "تلقائي حسب لغة المتحدث",
    "English": "الإنجليزية (English)",
    "Auto-save live voice transcript to chat history": "حفظ سجل المحادثة الصوتية تلقائياً في الدردشة",
    "WebSocket Endpoint URL": "رابط WebSocket Endpoint",
    "Additional Voice Persona Instructions (Optional)": "توجيهات إضافية لشخصية المساعد الصوتي (اختياري)",
    "e.g., Address the user by name and round large amounts to thousands or millions...": "مثال: خاطب المستخدم باسمه واختصر الأرقام الكبيرة بالملايين والآلاف...",
    "Testing...": "جاري الفحص...",
    "Test Live Connection": "اختبار الاتصال المباشر",
    "Saving...": "جاري الحفظ...",
    "Save Voice Settings": "حفظ إعدادات الصوت المباشر",
    "Live voice settings are protected in Demo Mode and cannot be modified.": "إعدادات نماذج الصوت المباشر محمية في النسخة التجريبية ولا يمكن تعديلها.",
    "Connected": "متصل",
    "Disconnected": "غير متصل",
    "Connected & Ready": "متصل وجاهز",
    "Connected local phone": "الرقم المحلي المتصل",
    "Click Generate QR to start": "اضغط توليد QR للبدء",
    "Reply mode: ": "وضع الرد: ",
    "Always Voice Notes": "رسائل صوتية دائماً",
    "Always Text": "نصي دائماً",
    "Auto (Voice → Voice)": "تلقائي (الصوت بصوت)",
    "Change →": "تغيير ←",
    "Generate QR": "توليد QR",
    "Logout": "خروج",
    "Active": "نشط",
    "Stopped": "متوقف",
    "Start": "تشغيل",
    "Authorized Admin Whitelist": "القائمة البيضاء للمديرين (Whitelist)",
    "Define authorized names and phone numbers so Orvio AI addresses them properly.": "تحديد أسماء وأرقام المسؤولين ليخاطبهم Orvio AI بأسمائهم.",
    "Add Number": "إضافة رقم",
    "Delete authorization": "حذف التفويض",
    "Add authorized phone numbers or Telegram IDs to personalize greetings and restrict access.": "مسموح لجميع الأرقام بالتواصل افتراضياً. أضف رقمك لتخصيص الهوية والاسم.",
    "Self-Learning Knowledge & Rules": "قواعد ومعارف التعلم الذاتي",
    "Golden rules, table relationships, and accounting logic learned automatically.": "القواعد الذهبية، العلاقات بين الجداول، والمنطق المحاسبي المكتسب ذاتياً.",
    "Add Rule Manually": "إضافة معرفة يدوياً",
    "Clear All": "مسح الكل",
    "Read-Only (Demo)": "للقراءة فقط (Demo)",
    "Search learned knowledge (title, SQL, or details)...": "بحث في المعارف المستفادة (بالاسم، الاستعلام، أو التفاصيل)...",
    "Accounting": "محاسبة",
    "Schemas": "هياكل الجداول",
    "Business Logic": "منطق النظام",
    "Accounting & Finance": "محاسبة ومالية",
    "Schema & Relations": "هيكل وعلاقات",
    "⚡ Auto-Discovered": "⚡ اكتشاف ذاتي",
    "✍️ Manual Entry": "✍️ إدخال يدوي",
    "Edit": "تعديل",
    "Sample SQL Query:": "مثال الاستعلام النموذجي:",
    "No learned insights yet": "لا توجد معارف مسجلة بعد",
    "Orvio AI learns automatically during conversations, or you can add rules manually.": "سيتعلم هيرمس تلقائياً أثناء المحادثات أو يمكنك إضافة معرفة يدوياً الآن.",
    "Edit Saved Insight": "تعديل المعرفة المحفوظة",
    "Add New Knowledge / Accounting Rule": "إضافة معرفة / قاعدة محاسبية جديدة",
    "Category:": "تصنيف المعرفة:",
    "Accounting & Finance (Accounting)": "محاسبة ومالية (Accounting)",
    "Schema & Table Relations (Schema)": "هيكل وعلاقات الجداول (Schema)",
    "Query Pattern": "طريقة استعلام مخصصة (Query Pattern)",
    "Rule or Insight Title:": "عنوان المعرفة أو القاعدة:",
    "e.g., Customer ledger mapping in DETAIL_JOURNAL_V": "مثال: ربط كشوفات العملاء في جدول DETAIL_JOURNAL_V",
    "Details & guidance for Orvio AI:": "تفاصيل المعرفة وما يجب على هيرمس فهمه:",
    "Explain how the table works, what codes mean, and how it joins other tables...": "اشرح بالتفصيل كيف يعمل الجدول، ماذا يعني كل كود، وكيف يرتبط بغيره...",
    "Sample SQL Query (Optional):": "استعلام SQL النموذجي (اختياري):",
    "Save Insight": "حفظ المعرفة",
    " tables discovered": " جدول مستكشف",
    "Semantic index of key tables and roles for fast, accurate SQL generation.": "فهرس دلالي للجداول الحيوية وأدوارها لتمكين الوكيل من الاستعلام الفوري بدقة.",
    "Analyzing...": "جاري التحليل...",
    "Start Discovery Now": "بدء استكشاف القاعدة الآن",
    "Discovering and summarizing database tables with AI...": "جاري استكشاف وفهم بنية الجداول بالذكاء الاصطناعي...",
    "Analyzed ": "تم تحليل ",
    " of ": " من أصل ",
    " tables": " جدولاً",
    "Search discovered table names and descriptions...": "بحث في أسماء وشروحات الجداول المستكشفة...",
    "Remove table from memory": "حذف الجدول من الذاكرة",
    "Memory is currently empty": "الذاكرة فارغة حالياً",
    "Click \"Start Discovery Now\" so Orvio AI inspects your database schema and indexes it automatically.": "اضغط على \"بدء استكشاف القاعدة الآن\" ليقوم Orvio AI بفحص جداول النظام وفهم طبيعتها التشغيلية وتخزينها هنا تلقائياً.",
    "Start Discovering Tables Now": "بدء تحليل واستكشاف الجداول الآن",
    "Add and authorize users to access Orvio AI.": "إضافة وتفويض المستخدمين للوصول واستخدام نظام Orvio AI.",
    "Add New User": "إضافة مستخدم جديد",
    "Name": "الاسم",
    "Email / Phone": "البريد / الهاتف",
    "Role": "الدور",
    "View Only": "عرض فقط",
    "No users registered yet.": "لا يوجد مستخدمون مسجلون حالياً.",
    "Update your personal account information and password.": "تعديل معلومات الحساب الشخصي وكلمة المرور الخاصة بك.",
    "Full Name (English or Arabic)": "الاسم الكامل (عربي أو إنجليزي)",
    "e.g., Full Name": "مثال: الاسم الكامل",
    "Username (English or Arabic)": "اسم المستخدم (عربي أو إنجليزي)",
    "e.g., admin": "مثال: admin",
    "Email Address": "البريد الإلكتروني",
    "Phone Number": "رقم الهاتف",
    "Change Password (Optional)": "تغيير كلمة المرور (اختياري)",
    "Current Password": "كلمة المرور الحالية",
    "New Password": "كلمة المرور الجديدة",
    "Save Profile Changes": "حفظ التعديلات الشخصية",
    "Profile editing is disabled in Demo Mode to protect the demo account.": "تعديل البيانات الشخصية معطل في النسخة التجريبية (Demo Mode) لحماية الحساب التجريبي.",
    "Authorize New Contact": "تفويض مستخدم جديد",
    "Add a phone number or ID authorized to message the agent.": "إضافة رقم مصرح له بالتواصل مع الوكيل.",
    "Contact Name or Role (used by Orvio AI)": "اسم الشخص أو صفته (يقرأه Orvio AI ويخاطبه به)",
    "e.g., Eng. Alex - Operations Manager": "مثال: المهندس أحمد - مدير العمليات",
    "Orvio AI will recognize this sender and greet them by name on WhatsApp/Telegram.": "سيعرف Orvio AI هوية المتصل ويرحب به باسمه عند استلام رسائل منه عبر واتساب/تليجرام.",
    "Country & Phone Number": "الدولة ورقم الهاتف",
    "Select country": "اختر الدولة",
    "Search by name or dial code (+967...)": "ابحث بالاسم أو رمز الدولة (+967...)",
    "Full International Number:": "الرقم الدولي الكامل:",
    "Authorized Channel": "القناة المصرح بها",
    "All Channels": "جميع القنوات",
    "Save & Authorize Contact": "حفظ وتفويض المستخدم",
    "Images & Charts": "الصور والرسوم البيانية",
    "Generate visual charts and analytics for your database.": "إنشاء وتوليد الرسوم البيانية والصور لقواعد البيانات.",
    "Select a chart type or ask the agent to generate one instantly:": "اختر نوع الرسم أو اطلب من الوكيل توليد مخطط فوري لبياناتك:",
    "Create a bar chart showing total monthly sales": "ارسم لي مخطط بياني يوضح إجمالي المبيعات الشهرية",
    "Sales Chart": "مخطط المبيعات",
    "Generate revenue bar chart": "توليد رسم بياني للإيرادات",
    "Create a pie chart showing customer distribution by city and region": "ارسم مخطط دائري لتوزيع العملاء حسب المحافظات والمدن",
    "Customer Distribution": "توزيع العملاء",
    "Geographic pie chart": "مخطط دائري جغرافي",
    "Attach an image or file for analysis": "إرفاق صورة أو ملف لفحصه",
    "Edit User": "تعديل بيانات المستخدم",
    "Full Name": "الاسم الكامل",
    "Username (supports EN & AR)": "اسم المستخدم (يقبل عربي وإنجليزي)",
    "e.g., alex": "مثال: ahmed أو أحمد",
    "New Password (leave blank to keep current)": "كلمة المرور الجديدة (اتركها فارغة لعدم التغيير)",
    "Role / Permissions": "الدور / الصلاحية",
    "Standard User (query & analytics only)": "مستخدم عادي (تحليل واستعلام فقط)",
    "Administrator (full access)": "مدير (صلاحيات إضافية)",
    "Save User": "حفظ المستخدم",
    "File Preview": "معاينة الملف",
    "Official PDF Document": "مستند PDF رسمي",
    "Excel Spreadsheet XLSX": "جدول إكسل XLSX",
    "Toggle drawing mode": "تفعيل / إيقاف وضع الرسم",
    "Drawing Active": "الرسم مفعل",
    "Draw Tools": "أدوات الرسم",
    "Pen tool": "قلم كتابة",
    "Eraser": "ممحاة",
    "Red": "أحمر",
    "Blue": "أزرق",
    "Green": "أخضر",
    "Amber": "أصفر",
    "Black": "أسود",
    "Clear all drawings": "مسح كافة الرسومات والتعديلات",
    "Save & download annotated image": "حفظ وتنزيل التعديلات كصورة",
    "Save Copy": "حفظ التعديل",
    "Download original file": "تحميل الملف الأصلي",
    "Open in full window": "فتح في نافذة كاملة",
    "Close preview": "إغلاق المعاينة",
    "Official Excel spreadsheet (.xlsx) compatible with Excel and accounting software": "جدول بيانات إكسل رسمي (.xlsx) متوافق مع كافة برامج المحاسبة والأوفيس",
    "Download & Open in Excel": "تنزيل وفتح في برنامج Excel",
    "Security Warning: Disable Query Guard": "تحذير أمني: إيقاف وضع حماية الاستعلامات",
    "You are about to allow the agent to execute write and delete SQL statements on the database.": "أنت على وشك السماح للوكيل بتنفيذ استعلامات التعديل والحذف على قاعدة البيانات.",
    "Important warning & potential risks:": "تنبيه هام ومخاطر محتملة:",
    "Direct execution of ": "سيتم السماح بتنفيذ أوامر ",
    " and ": " و ",
    " will be allowed.": " مباشرة.",
    "An unintended prompt could alter or delete live production data.": "قد يؤدي أي طلب غير مقصود إلى تعديل أو حذف بيانات حقيقية داخل قاعدة البيانات.",
    "Keeping Read-Only mode enabled is strongly recommended to protect data integrity.": "يُنصح بشدة بإبقاء وضع القراءة فقط مفعلاً للحفاظ على سلامة البيانات.",
    "I acknowledge full responsibility for allowing write and delete operations on the database and wish to proceed.": "أقر وأتحمل كامل المسؤولية عن السماح بعمليات التعديل والحذف على قاعدة البيانات وأرغب في المتابعة.",
    "Cancel & Keep Safe": "إلغاء والتراجع (آمن)",
    "Confirm Disable": "تأكيد الإيقاف",
    "Response completed in background": "اكتملت الإجابة في الخلفية",
    "View": "عرض",
    "table_data": "بيانات_الجدول",
    "Data": "البيانات",
    "OK": "موافق",
    "Edit Data": "تعديل البيانات",
    "Confirm Delete": "تأكيد الحذف أو المسح",
    "Confirm Action": "تأكيد الإجراء",
    "Error Alert": "تنبيه خطأ",
    "System Warning": "تنبيه النظام",
    "Success": "تم بنجاح",
    "System Notification": "إشعار النظام",
    "Type here...": "اكتب هنا...",
    "Confirm": "تأكيد",
    "Orvio AI is thinking and analyzing your request...": "يفكر Orvio AI ويحلل المطلوب...",
    "Conversation in progress...": "محادثة قيد المعالجة...",
    "Rename conversation:": "تعديل اسم المحادثة:",
    "Delete this entire conversation?": "هل تريد حذف هذه المحادثة بالكامل؟",
    "Could not read the attached file.": "تعذر قراءة محتوى الملف المرفق.",
    "⏹️ Response stopped by user.": "⏹️ تم إيقاف الإجابة بواسطة المستخدم.",
    "Rollback to this question? Later replies will be removed and the question restored to the input box.": "هل تريد التراجع إلى هذا السؤال؟ سيتم مسح الإجابة والرسائل اللاحقة وإعادة السؤال إلى حقل الإدخال.",
    "Please inspect and analyze this file.": "يرجى فحص وتحليل هذا الملف.",
    "Failed to process request": "فشلت معالجة الطلب",
    "Clear the entire history of this conversation?": "هل تريد مسح سجل المحادثة الحالية بالكامل؟",
    "System User": "مستخدم النظام",
    "No messages to export in this conversation yet.": "لا توجد رسائل لتصديرها في هذه المحادثة بعد.",
    "Your browser does not support text-to-speech.": "المتصفح لا يدعم نطق الصوت",
    "Previous questions": "سجل الأسئلة السابقة",
    "Just now": "الآن",
    "Question without text": "سؤال بدون نص",
    "Explore database and analyze results": "استكشاف قاعدة البيانات وتحليل النتائج",
    "Explore tables": "استكشاف الجداول",
    "Inspect schema & columns": "فحص البنية والأعمدة",
    "Run SQL data queries": "تنفيذ استعلامات البيانات",
    "Run analysis steps": "تنفيذ خطوات التحليل",
    "Compose final answer": "صياغة النتيجة النهائية",
    "Fetch and analyze data from database": "جلب وتحليل البيانات من قاعدة البيانات",
    "Search database table and column catalog": "البحث في قاموس جداول وأعمدة قاعدة البيانات",
    "Extract and review data": "استخراج ومراجعة البيانات",
    "Count records": "احتساب عدد السجلات",
    "Calculate totals & KPIs": "احتساب الإجماليات والمؤشرات",
    "Aggregate and analyze data": "تجميع وتحليل البيانات",
    "Sort and retrieve top records": "ترتيب وجلب أبرز السجلات",
    "Filter and search data": "تصفية والبحث في البيانات",
    "Execute analysis step": "تنفيذ خطوة تحليل",
    "Create & export report file": "إنشاء وتصدير ملف التقرير",
    "List available database tables": "استعراض قائمة الجداول المتاحة في قاعدة البيانات",
    "Inspect table columns": "فحص أعمدة الجدول",
    "Search semantic schema memory": "البحث في ذاكرة الجداول الدلالية",
    "Save table summary to memory": "حفظ بنية الجدول في الذاكرة",
    "Smart search in database catalog": "البحث الذكي في كتالوج قاعدة البيانات",
    "Prepare debt follow-up campaign draft (no messages sent)": "تجهيز مسودة حملة متابعة المديونيات (بدون إرسال)",
    "Approve & schedule daily WhatsApp debt follow-ups": "اعتماد وجدولة متابعة المديونيات اليومية عبر واتساب",
    "Generate promise-to-pay & follow-up report": "إعداد تقرير الوعود بالسداد وحالة المتابعة",
    "Update debt campaign status": "تحديث حالة حملة متابعة المديونيات",
    "Generate & export file (PDF / Excel)": "إنشاء وتصدير ملف (PDF / Excel)",
    "Run SQL database query": "استعلام قاعدة البيانات SQL",
    "List all tables": "فحص جميع الجداول",
    "Preview sample rows": "استعراض عينة بيانات",
    "Search schema memory": "بحث في ذاكرة المخطط",
    "Save table to memory": "حفظ جدول بالذاكرة",
    "Save scheduled task": "حفظ مهمة مجدولة",
    "System command": "أمر نظام",
    "Interactive Smart UI": "واجهة تفاعلية ذكية",
    "Preparing interactive options...": "جاري تجهيز الخيارات التفاعلية...",
    "Preparing chart...": "جاري تجهيز الرسم البياني...",
    "Run": "تنفيذ",
    "Other... type your custom answer or request here": "أخرى... اكتب إجابتك أو طلبك بنفسك هنا",
    "Send": "إرسال",
    "Tab ": "تبويب ",
    "Data Table": "جدول البيانات",
    "Download as Excel": "تنزيل كملف Excel",
    "Copy table for Excel": "نسخ بيانات الجدول لبرنامج Excel",
    "Chart Overview": "رسم بياني توضيحي",
    "Bar Chart": "أعمدة بيانية",
    "Line Chart": "منحنى زمني",
    "Pie Chart": "مخطط دائري",
    "Doughnut Chart": "مخطط حلقي",
    "Chart": "رسم بياني",
    "Account Statement (PDF)": "كشف الحساب (ملف PDF)",
    "Data Spreadsheet (Excel)": "جدول البيانات (ملف Excel)",
    "Official Verified Document": "مستند رسمي معتمد",
    "Preview Document": "معاينة المستند",
    "Download File": "تحميل الملف",
    "Changing Query Guard mode is disabled in Demo Mode.": "تغيير وضع الحماية معطل في النسخة التجريبية (Demo Mode).",
    "Connection testing is disabled in Demo Mode.": "اختبار الاتصال معطل في النسخة التجريبية (Demo Mode).",
    "Saving settings is disabled in Demo Mode.": "حفظ الإعدادات معطل في النسخة التجريبية (Demo Mode).",
    "Automatically discovering and analyzing database tables...": "جاري استكشاف وتحليل جداول القاعدة تلقائياً...",
    "Model testing is disabled in Demo Mode.": "اختبار الموديل معطل في النسخة التجريبية (Demo Mode).",
    "Test failed": "تعذر الاختبار",
    "Live voice test is disabled in Demo Mode.": "اختبار الصوت المباشر معطل في النسخة التجريبية (Demo Mode).",
    "Could not verify connection": "تعذر التحقق من الاتصال",
    "Saving live voice settings is disabled in Demo Mode.": "حفظ إعدادات الصوت المباشر معطل في النسخة التجريبية (Demo Mode).",
    "Live voice is not enabled yet. Would you like to open Live Voice settings to enable it now?": "المحادثة الصوتية المباشرة غير مفعّلة بعد. هل تريد فتح إعدادات الصوت المباشر لتفعيلها الآن؟",
    "Live voice conversation is currently disabled by the administrator.": "المحادثة الصوتية المباشرة غير مفعّلة حالياً من قِبل مدير النظام.",
    "Could not load the live voice engine. Please refresh the page.": "تعذر تحميل محرك الصوت المباشر. يرجى تحديث الصفحة.",
    "Live voice connection error occurred.": "حدث خطأ في الاتصال الصوتي المباشر",
    "Live voice disconnected. Click Retry or check your settings.": "انقطع الاتصال بالمحادثة الصوتية المباشرة. يرجى الضغط على «إعادة المحاولة» أو مراجعة الإعدادات.",
    "Failed to restart WhatsApp": "فشل إعادة تشغيل الواتساب",
    "Log out from WhatsApp?": "تسجيل الخروج من واتساب؟",
    "Logout failed": "فشل تسجيل الخروج",
    "Enter Bot Token first": "أدخل Bot Token أولاً",
    "Failed to stop Telegram bot": "فشل إيقاف البوت",
    "Please enter the contact name or role so Orvio AI can address them properly.": "يرجى كتابة اسم الشخص أو صفته ليقرأه Orvio AI ويخاطبه به",
    "Please enter a phone number or ID.": "يرجى إدخال رقم الهاتف أو المعرف",
    "Failed to add authorization": "فشلت إضافة التفويض",
    "Delete this contact?": "حذف هذا المعرف؟",
    "Delete failed": "فشل الحذف",
    "Adding learning rules is disabled in Demo Mode.": "إضافة قواعد التعلم معطلة في النسخة التجريبية (Demo Mode).",
    "Editing learning rules is disabled in Demo Mode.": "تعديل قواعد التعلم معطل في النسخة التجريبية (Demo Mode).",
    "Please enter both a title and detailed explanation.": "يرجى كتابة عنوان المعرفة وشرحها بالتفصيل",
    "Failed to save insight": "فشل حفظ المعرفة",
    "Are you sure you want to delete this learned insight?": "هل أنت متأكد من حذف هذه المعرفة من ذاكرة التعلم الذاتي؟",
    "Failed to delete insight": "فشل حذف المعرفة",
    "An error occurred while deleting": "حدث خطأ أثناء الحذف",
    "Clearing self-learning knowledge is disabled in Demo Mode.": "مسح معارف التعلم الذاتي معطل في النسخة التجريبية (Demo Mode).",
    "Warning: Are you sure you want to clear all learned rules and insights?": "تحذير: هل أنت متأكد من مسح جميع المعارف والقواعد المستفادة في التعلم الذاتي؟",
    "Failed to clear insights": "فشل مسح المعارف",
    "Failed to update summary": "فشل تحديث الوصف",
    "Delete this table from agent memory?": "حذف هذا الجدول من ذاكرة الوكيل؟",
    "Clearing schema memory is disabled in Demo Mode.": "مسح ذاكرة الجداول معطل في النسخة التجريبية (Demo Mode).",
    "Clear all discovered tables and re-scan?": "مسح جميع الجداول المكتشفة لإعادة الفحص؟",
    "Schema memory cleared successfully": "تم مسح ذاكرة الجداول بنجاح",
    "Failed to clear memory": "فشل مسح الذاكرة",
    "Table discovery is disabled in Demo Mode.": "استكشاف الجداول معطل في النسخة التجريبية (Demo Mode).",
    "Scanning and classifying database tables...": "جاري فحص وتصنيف جداول قاعدة البيانات...",
    "Failed to start analysis": "فشل بدء التحليل",
    "Pending": "قيد الانتظار",
    "Reminded": "تم التذكير",
    "Customer Replied": "رد العميل",
    "Disputed": "اعتراض للمراجعة",
    "Manually Stopped": "موقوف يدوياً",
    "Approve this campaign and schedule daily WhatsApp follow-up reminders?": "هل تريد اعتماد الحملة وبدء إرسال رسائل التذكير وجدولتها يومياً عبر الواتساب؟",
    "Campaign approved and daily follow-up started successfully": "تم اعتماد الحملة وبدء المتابعة اليومية بنجاح",
    "Could not approve campaign": "تعذر اعتماد الحملة",
    "Server connection error": "خطأ في الاتصال بالخادم",
    "Are you sure you want to permanently delete this campaign?": "هل أنت متأكد من حذف هذه الحملة بالكامل؟",
    "Cancel this campaign and permanently stop scheduling?": "هل تريد إلغاء الحملة وإيقاف جدولتها نهائياً؟",
    "Action completed successfully": "تم تنفيذ الإجراء بنجاح",
    "Action failed": "فشل تنفيذ الإجراء",
    "Could not update customer status": "تعذر تحديث حالة العميل",
    "Could not load customer conversation log": "تعذر تحميل سجل محادثة العميل",
    "Server connection error while loading conversation log": "خطأ في الاتصال بالخادم أثناء تحميل سجل المحادثة",
    "Please fill in all required fields": "يرجى ملء جميع الحقول المطلوبة",
    "Failed to add task": "فشل إضافة المهمة",
    "Failed to toggle task status": "فشل تعديل حالة المهمة",
    "Delete this scheduled task?": "حذف هذه المهمة المجدولة؟",
    "Task started": "بدأ تشغيل المهمة",
    "Failed to start task": "فشل تشغيل المهمة",
    "Please enter your username, email, or phone and password": "يرجى إدخال اسم المستخدم أو البريد أو الهاتف وكلمة المرور",
    "Sign-in failed": "فشل تسجيل الدخول",
    "Adding users is restricted to administrators.": "إضافة المستخدمين مقتصرة على المدير العام.",
    "Editing users is restricted to administrators.": "تعديل المستخدمين مقتصر على المدير العام.",
    "You are not authorized to make changes.": "غير مصرح لك بإجراء تعديلات.",
    "Full name and username are required": "الاسم الكامل واسم المستخدم مطلوبان",
    "Password must be at least 4 characters": "كلمة المرور يجب أن لا تقل عن 4 خانات",
    "Error saving user": "حدث خطأ أثناء حفظ المستخدم",
    "User management and deletion are restricted to administrators.": "إدارة وحذف المستخدمين محصورة بالمدير العام فقط.",
    "Are you sure you want to delete this user?": "هل أنت متأكد من حذف هذا المستخدم؟",
    "Not authorized. User management is restricted to administrators.": "غير مصرح لك بتنفيذ هذا الإجراء. إدارة وحذف المستخدمين محصورة بالمدير العام فقط.",
    "Failed to delete user": "فشل حذف المستخدم",
    "Profile editing is disabled in Demo Mode. Only administrators can edit.": "تعديل البيانات الشخصية معطل في النسخة التجريبية (Demo Mode). التعديل متاح للمدير فقط.",
    "Profile updated successfully": "تم تحديث البيانات الشخصية بنجاح",
    "Failed to update profile": "فشل تحديث البيانات",
    "Copied ✓": "تم النسخ ✓",
    "Copy Code": "نسخ الكود",
    "Today": "اليوم",
    "Transfers & Operations": "الحوالات والعمليات",
    "Customers & Balances": "العملاء والوكلاء",
    "Accounting & Ledger": "الحسابات والمالية",
    "Currencies & FX": "العملات والأسعار",
    "Transfers Summary": "ملخص الحوالات الصادرة",
    "Show a summary of recent transfers with totals and currencies": "اعرض لي ملخصاً لآخر الحوالات والتحويلات مع إجمالي المبالغ والعملات",
    "Customer Balances": "أرصدة حسابات العملاء",
    "List top customer accounts and their current balances": "استعرض أهم حسابات العملاء وأرصدتهم الحالية المسجلة",
    "Recent Ledger Entries": "حركة القيود الحديثة",
    "Analyze recent journal entries and transactions with totals": "حلل حركة القيود والعمليات المسجلة خلال الفترة الأخيرة مع المبالغ",
    "Exchange Rates": "أسعار صرف العملات",
    "Show active currencies and their current exchange rates": "استعرض قائمة العملات المعتمدة وأسعار الصرف الحالية المسجلة",
    "Connection error: ": "خطأ اتصال: ",
    "Save error: ": "خطأ حفظ: ",
    "Connection failed: ": "فشل الاتصال: ",
    "Save failed: ": "فشل الحفظ: ",
    "Failed to start Telegram: ": "فشل تشغيل التليجرام: ",
    "Server unreachable: ": "تعذر الاتصال بالخادم: ",
    "Error: ": "خطأ: ",
    "Attachment:": "مرفق:",
    "Edit description for table ": "قم بتعديل وصف جدول ",
    "Export file: ": "تصدير ملف: ",
    "Inspect columns for table: ": "فحص بنية وأعمدة جدول: ",
    "Search schema memory for: ": "البحث في ذاكرة الجداول عن: ",
    "Save description and schema for table ": "حفظ وصف وبنية جدول ",
    "Run tool: ": "تنفيذ أداة: ",
    " from table ": " من جدول ",
    " from database": " من قاعدة البيانات",
    "I am ": "أنا ",
    " at ": " لدى ",
    "Employee": "موظف",
    "User": "مستخدم",
    "Copy code": "نسخ الكود",
    "Statement Request": "طلب كشف مختوم",
    "Standard": "عادي",
    "No phone number": "بدون رقم هاتف"
};

    // Track original English strings so EN <-> AR toggling is 100% lossless
    const origTextMap = new WeakMap();
    const ATTRS = ['placeholder', 'title', 'aria-label'];
    const SKIP_TAGS = new Set(['SCRIPT', 'STYLE', 'CODE', 'PRE', 'TEXTAREA']);

    let observer = null;
    let applying = false;

    function getLang() {
        try {
            const saved = localStorage.getItem(STORAGE_KEY);
            return saved === 'ar' ? 'ar' : 'en';
        } catch (_) {
            return 'en';
        }
    }

    function translateExact(str) {
        if (!str || typeof str !== 'string') return str;
        if (getLang() !== 'ar') return str;
        if (Object.prototype.hasOwnProperty.call(AR_MAP, str)) return AR_MAP[str];
        const trimmed = str.trim();
        if (!trimmed) return str;
        if (Object.prototype.hasOwnProperty.call(AR_MAP, trimmed)) {
            return str.replace(trimmed, AR_MAP[trimmed]);
        }
        return str;
    }

    function t(str) {
        return translateExact(str);
    }

    function applyToTextNode(node, lang) {
        const parent = node.parentElement;
        if (!parent || SKIP_TAGS.has(parent.tagName)) return;
        if (parent.closest('[data-i18n-skip]')) return;
        if (parent.closest('.markdown-body')) return;

        let orig = origTextMap.get(node);
        const current = node.nodeValue || '';
        if (orig === undefined) {
            const trimmed = current.trim();
            if (!trimmed) return;
            orig = current;
            origTextMap.set(node, orig);
        } else if (lang === 'en' && current !== orig) {
            // If Alpine updated the English text dynamically, refresh baseline
            if (!Object.values(AR_MAP).includes(current.trim())) {
                orig = current;
                origTextMap.set(node, orig);
            }
        }

        if (lang === 'ar') {
            const trimmed = orig.trim();
            if (Object.prototype.hasOwnProperty.call(AR_MAP, trimmed)) {
                const target = orig.replace(trimmed, AR_MAP[trimmed]);
                if (node.nodeValue !== target) node.nodeValue = target;
            }
        } else {
            if (node.nodeValue !== orig) node.nodeValue = orig;
        }
    }

    function applyToElementAttrs(el, lang) {
        if (!el || el.nodeType !== 1) return;
        if (el.hasAttribute('data-i18n-skip')) return;
        for (const attr of ATTRS) {
            if (!el.hasAttribute(attr)) continue;
            const dataKey = 'orvioEn' + attr.replace(/-([a-z])/g, (_, c) => c.toUpperCase()).replace(/^./, c => c.toUpperCase());
            let orig = el.dataset[dataKey];
            const current = el.getAttribute(attr) || '';
            if (orig === undefined) {
                if (!current.trim()) continue;
                orig = current;
                el.dataset[dataKey] = orig;
            } else if (lang === 'en' && current !== orig) {
                if (!Object.values(AR_MAP).includes(current.trim())) {
                    orig = current;
                    el.dataset[dataKey] = orig;
                }
            }
            if (lang === 'ar') {
                const trimmed = orig.trim();
                if (Object.prototype.hasOwnProperty.call(AR_MAP, trimmed)) {
                    const target = orig.replace(trimmed, AR_MAP[trimmed]);
                    if (current !== target) el.setAttribute(attr, target);
                }
            } else {
                if (current !== orig) el.setAttribute(attr, orig);
            }
        }
    }

    function applyTree(root, lang) {
        if (!root || applying) return;
        applying = true;
        try {
            if (root.nodeType === 3) {
                applyToTextNode(root, lang);
                return;
            }
            if (root.nodeType === 1) {
                applyToElementAttrs(root, lang);
            }
            const walker = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT, null);
            let node;
            while ((node = walker.nextNode())) {
                if (node.nodeType === 3) {
                    applyToTextNode(node, lang);
                } else if (node.nodeType === 1) {
                    applyToElementAttrs(node, lang);
                }
            }
        } finally {
            applying = false;
        }
    }

    function applyDocumentLang(lang) {
        document.documentElement.lang = lang;
        document.documentElement.dir = lang === 'ar' ? 'rtl' : 'ltr';
        if (document.body) {
            applyTree(document.body, lang);
        }
    }

    function setLang(lang) {
        const normalized = lang === 'ar' ? 'ar' : 'en';
        try {
            localStorage.setItem(STORAGE_KEY, normalized);
        } catch (_) {}
        applyDocumentLang(normalized);
        window.dispatchEvent(new CustomEvent('orvio-lang-changed', { detail: { lang: normalized } }));
        return normalized;
    }

    function toggleLang() {
        return setLang(getLang() === 'ar' ? 'en' : 'ar');
    }

    function observeDOM() {
        if (observer || !document.body || typeof MutationObserver === 'undefined') return;
        observer = new MutationObserver((mutations) => {
            if (applying || getLang() !== 'ar') return;
            for (const m of mutations) {
                if (m.type === 'characterData' && m.target) {
                    applyTree(m.target, 'ar');
                } else if (m.type === 'attributes' && m.target) {
                    applyToElementAttrs(m.target, 'ar');
                } else if (m.addedNodes && m.addedNodes.length) {
                    for (const n of m.addedNodes) {
                        applyTree(n, 'ar');
                    }
                }
            }
        });
        observer.observe(document.body, {
            childList: true,
            subtree: true,
            characterData: true,
            attributes: true,
            attributeFilter: ATTRS
        });
    }

    window.OrvioI18n = {
        getLang,
        setLang,
        toggleLang,
        t,
        applyDocumentLang
    };

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', () => {
            applyDocumentLang(getLang());
            observeDOM();
        });
    } else {
        applyDocumentLang(getLang());
        observeDOM();
    }
})();
