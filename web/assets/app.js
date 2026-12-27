window.copyHermesTable = function(tableId) {
    const table = document.getElementById(tableId);
    if (!table) return;
    let tsv = '';
    const rows = table.querySelectorAll('tr');
    rows.forEach(r => {
        const cells = r.querySelectorAll('th, td');
        const rowText = Array.from(cells).map(c => c.innerText.trim().replace(/\t/g, ' ')).join('\t');
        if (rowText) tsv += rowText + '\n';
    });
    navigator.clipboard.writeText(tsv).then(() => {
        const btn = document.querySelector(`[data-copy-table="${tableId}"]`);
        if (btn) {
            const orig = btn.innerHTML;
            btn.innerHTML = '<i class="fa-solid fa-check text-emerald-500 text-xs"></i>';
            btn.classList.add('border-emerald-500/50', 'bg-emerald-50/50', 'dark:bg-emerald-950/30');
            setTimeout(() => { 
                btn.innerHTML = orig; 
                btn.classList.remove('border-emerald-500/50', 'bg-emerald-50/50', 'dark:bg-emerald-950/30');
            }, 2000);
        }
    });
};

window.downloadHermesTable = function(tableId, filename) {
    const table = document.getElementById(tableId);
    if (!table) return;
    const now = new Date();
    const timestamp = now.getFullYear() + '-' + String(now.getMonth() + 1).padStart(2, '0') + '-' + String(now.getDate()).padStart(2, '0') + '_' + String(now.getHours()).padStart(2, '0') + String(now.getMinutes()).padStart(2, '0');
    const baseName = (filename || 'table_data') + '_' + timestamp;

    const showFeedback = () => {
        const btn = document.querySelector(`[data-download-table="${tableId}"]`);
        if (btn) {
            const orig = btn.innerHTML;
            btn.innerHTML = '<i class="fa-solid fa-check text-emerald-500 text-xs"></i>';
            btn.classList.add('border-emerald-500/50', 'bg-emerald-50/50', 'dark:bg-emerald-950/30');
            setTimeout(() => { 
                btn.innerHTML = orig; 
                btn.classList.remove('border-emerald-500/50', 'bg-emerald-50/50', 'dark:bg-emerald-950/30');
            }, 2000);
        }
    };

    try {
        if (typeof XLSX !== 'undefined') {
            const wb = XLSX.utils.table_to_book(table, { sheet: "Data", raw: false });
            XLSX.writeFile(wb, baseName + '.xlsx');
            showFeedback();
            return;
        }
    } catch (e) {
        console.warn('[Hermes] Native XLSX export failed, falling back to UTF-8 CSV:', e);
    }

    // High compatibility CSV with UTF-8 BOM for Microsoft Excel
    let csv = '\uFEFF';
    const rows = table.querySelectorAll('tr');
    rows.forEach(r => {
        const cells = r.querySelectorAll('th, td');
        if (cells.length === 0) return;
        const rowText = Array.from(cells).map(c => {
            let val = c.innerText.trim().replace(/"/g, '""');
            return `"${val}"`;
        }).join(',');
        csv += rowText + '\r\n';
    });
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = baseName + '.csv';
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
    showFeedback();
};

window.hermesPreviewElement = function(el) {
    if (!el) return;
    const url = el.getAttribute('data-preview-url') || '';
    const ext = el.getAttribute('data-preview-ext') || 'pdf';
    const title = el.getAttribute('data-preview-title') || 'File Preview';
    window.hermesPreviewFile(url, ext, title);
};

window.hermesPreviewFile = function(url, ext, title) {
    console.log('[Hermes] Preview requested for:', url, ext, title);
    if (!url) return;
    if (window.hermesAppInstance && typeof window.hermesAppInstance.openFilePreview === 'function') {
        window.hermesAppInstance.openFilePreview({ url: url, format: ext, title: title });
    }
    window.dispatchEvent(new CustomEvent('hermes-open-preview', {
        detail: { url: url, format: ext, title: title }
    }));
};

function hermesApp() {
    return {
        tab: 'chat',
        sidebarOpen: window.innerWidth >= 768,
        sidebarWidth: 320,
        isResizingSidebar: false,
        searchQuery: '',
        searchOpen: false,
        imageModalOpen: false,
        settingsOpen: false,
        settingsTab: 'database',
        profileMenuOpen: false,
        isDark: true,
        lang: (window.OrvioI18n ? window.OrvioI18n.getLang() : 'en'),
        copiedIdx: null,
        speakingIdx: null,

        status: {
            database: { connected: false, type: '', host: '', read_only: true },
            whatsapp: { status: 'disconnected', phone: '', phone_local: '' },
            telegram: { running: false },
            ai: { provider: '', model: '', has_key: false },
            voice: { enabled: false, has_key: false, model: 'gemini-4-live', voice_name: 'Aoede' }
        },

        // Auth & User Management
        currentUser: null,
        authChecked: false,
        loginForm: {
            identifier: (function() {
                try { return localStorage.getItem('hermes_saved_identifier') || ''; } catch(e) { return ''; }
            })(),
            password: '',
            remember: (function() {
                try { return localStorage.getItem('hermes_remember_login') === 'true'; } catch(e) { return false; }
            })(),
            error: '',
            loading: false
        },
        usersList: [],
        userModalOpen: false,
        editingUser: null,
        userForm: {
            id: 0,
            username: '',
            name: '',
            email: '',
            phone: '',
            password: '',
            role: 'user'
        },
        userFormError: '',
        profileForm: {
            username: '',
            name: '',
            email: '',
            phone: '',
            current_password: '',
            new_password: '',
            success: '',
            error: '',
            loading: false
        },

        // Chat state
        messages: [],
        chatInput: '',
        attachment: null,
        isThinking: false,
        copiedUserIdx: null,
        questionQueue: [],
        abortController: null,
        currentThought: '',
        sessionID: 'web_dashboard',
        sessions: [],
        runningSessions: {},
        completedSessions: {},
        backgroundToast: null,
        showArchivedModal: false,
        activeSessionMenu: null,

        // Today's Date info (Day name, Hijri, Gregorian)
        todayDate: {
            weekday: '',
            hijri: '',
            gregorian: ''
        },

        // Context-Aware Dynamic Starter Cards (Concise, Clean & Business-focused)
        suggestedCards: [
            { title: 'Transfers Summary', prompt: 'Show a summary of recent transfers with totals and currencies', icon: 'fa-solid fa-money-bill-transfer', category: 'Transfers & Operations' },
            { title: 'Customer Balances', prompt: 'List top customer accounts and their current balances', icon: 'fa-solid fa-users', category: 'Customers & Balances' },
            { title: 'Recent Ledger Entries', prompt: 'Analyze recent journal entries and transactions with totals', icon: 'fa-solid fa-scale-balanced', category: 'Accounting & Ledger' },
            { title: 'Exchange Rates', prompt: 'Show active currencies and their current exchange rates', icon: 'fa-solid fa-coins', category: 'Currencies & FX' }
        ],
        loadingSuggestions: false,

        // Navigation Dots & Execution Transparency
        showScrollBottom: false,
        activeQuestionMsgIdx: null,
        liveExecutingCommand: null,
        liveSteps: [],
        liveShowThoughts: false,
        liveElapsedStr: "0.0s",
        previewModalOpen: false,
        previewFileURL: '',
        previewFileTitle: '',
        previewFileFormat: 'pdf',
        previewDrawingMode: false,
        previewPenColor: '#ef4444',
        previewPenSize: 3,
        previewTool: 'pen',
        previewHasDrawing: false,

        // Database state
        dbForm: {
            type: 'mysql',
            host: 'localhost',
            port: 3306,
            database: '',
            user: 'root',
            password: '',
            file_path: '',
            read_only: true
        },
        readOnlyWarningModalOpen: false,
        readOnlyWarningAcknowledged: false,
        testingDB: false,
        savingDB: false,
        dbMessage: '',
        dbSuccess: false,

        // AI state
        aiForm: {
            provider: 'gemini',
            api_key: '',
            gemini_api_key: '',
            base_url: 'https://generativelanguage.googleapis.com/v1beta/openai',
            model: 'gemini-3.5-flash-lite',
            complex_model: 'gemini-3.5-flash',
            company_name: '',
            assistant_name: 'Orvio AI',
            assistant_role: '',
            temperature: 0.2,
            decision_enabled: true,
            decision_model: 'gemini-decision-2',
            decision_endpoint: 'https://generativelanguage.googleapis.com/v1beta/decisions',
            auto_escalate_complex: true,
            classify_debt_replies: true,
            embedding_enabled: false,
            embedding_model: 'gemini-embedding-2',
            embedding_dimensions: 768
        },
        showApiKey: false,
        testingAI: false,
        savingAI: false,
        aiMessage: '',
        aiSuccess: false,
        testingDecision: false,
        decisionMessage: '',
        decisionSuccess: false,

        // Live Voice (Gemini Live API) state
        voiceForm: {
            enabled: true,
            use_main_api_key: true,
            provider: 'gemini_live',
            api_key: '',
            model: 'gemini-4-live',
            voice_name: 'Aoede',
            endpoint: 'wss://generativelanguage.googleapis.com/ws/google.ai.generativelanguage.v1beta.GenerativeService.BidiGenerateContent',
            language: 'ar',
            system_instruction: '',
            auto_log_to_chat: true,
            whatsapp_reply_mode: 'auto',
            whatsapp_tts_model: 'gemini-2.5-flash-preview-tts',
            has_key: false
        },
        savingVoice: false,
        testingVoice: false,
        voiceMessage: '',
        voiceSuccess: false,
        voiceStatus: { enabled: false, has_key: false, model: 'gemini-4-live', voice_name: 'Aoede' },
        voiceCallOpen: false,
        voiceCallMinimized: true,
        voiceCallState: 'idle',
        voiceMuted: false,
        voiceAudioLevel: 0,
        voiceAudioBars: [0.22, 0.35, 0.5, 0.7, 0.85, 0.7, 0.5, 0.35, 0.22],
        voiceUserCaption: '',
        voiceAssistantCaption: '',
        voiceToolTitle: '',
        voiceError: '',
        voiceClient: null,
        voiceCallElapsed: '00:00',
        _voiceTimer: null,
        _voiceStartTs: 0,
        _voiceUserEnded: false,

        // Channels & Security
        whatsappQR: '',
        telegramToken: '',
        whitelist: [],
        showAddWhitelist: false,
        newWhitelist: { label: '', channel: 'all', localNumber: '', identifier: '' },
        countries: [
            { name: 'اليمن', nameEn: 'Yemen', code: 'YE', dialCode: '+967', flag: '🇾🇪' },
            { name: 'المملكة العربية السعودية', nameEn: 'Saudi Arabia', code: 'SA', dialCode: '+966', flag: '🇸🇦' },
            { name: 'الإمارات العربية المتحدة', nameEn: 'United Arab Emirates', code: 'AE', dialCode: '+971', flag: '🇦🇪' },
            { name: 'مصر', nameEn: 'Egypt', code: 'EG', dialCode: '+20', flag: '🇪🇬' },
            { name: 'الأردن', nameEn: 'Jordan', code: 'JO', dialCode: '+962', flag: '🇯🇴' },
            { name: 'الكويت', nameEn: 'Kuwait', code: 'KW', dialCode: '+965', flag: '🇰🇼' },
            { name: 'قطر', nameEn: 'Qatar', code: 'QA', dialCode: '+974', flag: '🇶🇦' },
            { name: 'سلطنة عُمان', nameEn: 'Oman', code: 'OM', dialCode: '+968', flag: '🇴🇲' },
            { name: 'البحرين', nameEn: 'Bahrain', code: 'BH', dialCode: '+973', flag: '🇧🇭' },
            { name: 'العراق', nameEn: 'Iraq', code: 'IQ', dialCode: '+964', flag: '🇮🇶' },
            { name: 'سوريا', nameEn: 'Syria', code: 'SY', dialCode: '+963', flag: '🇸🇾' },
            { name: 'لبنان', nameEn: 'Lebanon', code: 'LB', dialCode: '+961', flag: '🇱🇧' },
            { name: 'فلسطين', nameEn: 'Palestine', code: 'PS', dialCode: '+970', flag: '🇵🇸' },
            { name: 'السودان', nameEn: 'Sudan', code: 'SD', dialCode: '+249', flag: '🇸🇩' },
            { name: 'ليبيا', nameEn: 'Libya', code: 'LY', dialCode: '+218', flag: '🇱🇾' },
            { name: 'تونس', nameEn: 'Tunisia', code: 'TN', dialCode: '+216', flag: '🇹🇳' },
            { name: 'الجزائر', nameEn: 'Algeria', code: 'DZ', dialCode: '+213', flag: '🇩🇿' },
            { name: 'المغرب', nameEn: 'Morocco', code: 'MA', dialCode: '+212', flag: '🇲🇦' },
            { name: 'تركيا', nameEn: 'Turkey', code: 'TR', dialCode: '+90', flag: '🇹🇷' },
            { name: 'الولايات المتحدة', nameEn: 'United States', code: 'US', dialCode: '+1', flag: '🇺🇸' },
            { name: 'المملكة المتحدة', nameEn: 'United Kingdom', code: 'GB', dialCode: '+44', flag: '🇬🇧' },
            { name: 'ألمانيا', nameEn: 'Germany', code: 'DE', dialCode: '+49', flag: '🇩🇪' },
            { name: 'فرنسا', nameEn: 'France', code: 'FR', dialCode: '+33', flag: '🇫🇷' },
            { name: 'كندا', nameEn: 'Canada', code: 'CA', dialCode: '+1', flag: '🇨🇦' },
            { name: 'ماليزيا', nameEn: 'Malaysia', code: 'MY', dialCode: '+60', flag: '🇲🇾' },
            { name: 'إندونيسيا', nameEn: 'Indonesia', code: 'ID', dialCode: '+62', flag: '🇮🇩' },
            { name: 'الهند', nameEn: 'India', code: 'IN', dialCode: '+91', flag: '🇮🇳' },
            { name: 'باكستان', nameEn: 'Pakistan', code: 'PK', dialCode: '+92', flag: '🇵🇰' },
            { name: 'الصين', nameEn: 'China', code: 'CN', dialCode: '+86', flag: '🇨🇳' },
        ],
        selectedCountry: null,
        countrySearch: '',
        countryDropdownOpen: false,

        // Schema Memory & Autonomous Analysis
        schemaItems: [],
        analysisStatus: {
            state: 'idle',
            total_tables: 0,
            analyzed_tables: 0,
            current_table: '',
            progress: 0,
            message: '',
            error: ''
        },

        // Self-Learning Insights State
        learningInsights: [],
        learningSearch: '',
        learningCategoryFilter: 'all',
        learningModalOpen: false,
        editingInsight: null,
        insightForm: {
            id: 0,
            category: 'accounting',
            title: '',
            insight: '',
            sample_sql: '',
            source: 'manual'
        },
        insightFormError: '',
        savingInsight: false,

        // Scheduled Tasks
        tasks: [],
        showAddTask: false,
        newTask: { name: '', cron_expr: '@daily', prompt: '', channel: 'whatsapp', target_recipient: '' },

        // Debt Collection & Follow-Up Campaigns
        debtCampaigns: [],
        selectedDebtCampaign: null,
        selectedDebtTargets: [],
        debtFilter: 'all',
        debtLoading: false,
        debtChatModalOpen: false,
        debtChatLoading: false,
        debtChatCampaign: null,
        debtChatTarget: null,
        debtChatMessages: [],

        // WebSocket
        ws: null,

        // Global In-App Dialog Modal (replaces browser alert/confirm/prompt)
        uiDialog: {
            open: false,
            mode: 'alert', // 'alert' | 'confirm' | 'prompt'
            variant: 'info', // 'info' | 'warning' | 'danger' | 'success'
            title: '',
            message: '',
            inputValue: '',
            inputPlaceholder: '',
            confirmText: 'OK',
            cancelText: 'Cancel',
            _resolve: null
        },

        _inferDialogVariant(message, mode) {
            const m = String(message || '');
            if (/warning|delete|clear|error|fail|unauthorized|could not|disabled|demo mode|stop|rollback|تحذير|حذف|مسح|خطأ|فشل|غير مصرح|تعذر|معطل|إيقاف|تراجع/i.test(m)) {
                if (/delete|clear|error|fail|unauthorized|could not|حذف|مسح|خطأ|فشل|غير مصرح|تعذر/i.test(m)) return 'danger';
                return 'warning';
            }
            if (/success|completed|approved|updated|saved|started|نجاح|تم |بدأ تشغيل/i.test(m)) return 'success';
            return mode === 'confirm' ? 'warning' : 'info';
        },

        _inferDialogTitle(mode, variant) {
            if (mode === 'prompt') return 'Edit Data';
            if (mode === 'confirm') {
                return variant === 'danger' ? 'Confirm Delete' : 'Confirm Action';
            }
            if (variant === 'danger') return 'Error Alert';
            if (variant === 'warning') return 'System Warning';
            if (variant === 'success') return 'Success';
            return 'System Notification';
        },

        openUIDialog(opts = {}) {
            if (this.uiDialog._resolve) {
                const prevResolve = this.uiDialog._resolve;
                this.uiDialog._resolve = null;
                prevResolve(this.uiDialog.mode === 'prompt' ? null : false);
            }
            const mode = opts.mode || 'alert';
            const variant = opts.variant || this._inferDialogVariant(opts.message, mode);
            const title = opts.title || this._inferDialogTitle(mode, variant);

            return new Promise((resolve) => {
                this.uiDialog = {
                    open: true,
                    mode,
                    variant,
                    title,
                    message: String(opts.message || ''),
                    inputValue: opts.defaultValue !== undefined && opts.defaultValue !== null ? String(opts.defaultValue) : '',
                    inputPlaceholder: this.t(opts.placeholder || 'Type here...'),
                    confirmText: this.t(opts.confirmText || (mode === 'confirm' && variant === 'danger' ? 'Confirm' : 'OK')),
                    cancelText: this.t(opts.cancelText || 'Cancel'),
                    _resolve: resolve
                };
                this.$nextTick(() => {
                    if (mode === 'prompt') {
                        const inp = document.getElementById('orvioDialogInput');
                        if (inp) {
                            inp.focus();
                            inp.select();
                        }
                    } else {
                        const btn = document.getElementById('orvioDialogConfirmBtn');
                        if (btn) btn.focus();
                    }
                });
            });
        },

        closeUIDialog(accepted) {
            const resolve = this.uiDialog._resolve;
            const mode = this.uiDialog.mode;
            const val = this.uiDialog.inputValue;
            this.uiDialog._resolve = null;
            this.uiDialog.open = false;
            if (resolve) {
                if (mode === 'prompt') {
                    resolve(accepted ? val : null);
                } else if (mode === 'confirm') {
                    resolve(!!accepted);
                } else {
                    resolve(true);
                }
            }
        },

        uiAlert(message, opts = {}) {
            return this.openUIDialog({ ...opts, mode: 'alert', message });
        },

        uiConfirm(message, opts = {}) {
            return this.openUIDialog({ ...opts, mode: 'confirm', message });
        },

        uiPrompt(message, defaultValue = '', opts = {}) {
            return this.openUIDialog({ ...opts, mode: 'prompt', message, defaultValue });
        },

        t(str) {
            return window.OrvioI18n ? window.OrvioI18n.t(str) : str;
        },

        toggleLang() {
            if (window.OrvioI18n) {
                this.lang = window.OrvioI18n.toggleLang();
            }
        },

        async init() {
            window.addEventListener('orvio-lang-changed', (ev) => {
                this.lang = (ev && ev.detail && ev.detail.lang) ? ev.detail.lang : (window.OrvioI18n ? window.OrvioI18n.getLang() : 'en');
                if (typeof this.loadStarterPrompts === 'function') this.loadStarterPrompts();
            });
            window.hermesAppInstance = this;
            if (!window._orvioGlobalListenersBound) {
                window._orvioGlobalListenersBound = true;
                window.addEventListener('hermes-open-preview', (e) => {
                    if (e && e.detail && window.hermesAppInstance) {
                        window.hermesAppInstance.openFilePreview(e.detail);
                    }
                });
                window.addEventListener('orvio-ui-action', (e) => {
                    if (e && e.detail && window.hermesAppInstance) {
                        window.hermesAppInstance.handleGenerativeUIAction(e.detail);
                    }
                });
            }
            // Theme setup
            try {
                const savedTheme = localStorage.getItem('hermes_theme');
                if (savedTheme !== null) {
                    this.isDark = savedTheme === 'dark';
                } else {
                    this.isDark = true;
                }
            } catch (_) {
                this.isDark = true;
            }
            this.applyTheme();

            try {
                const savedW = parseInt(localStorage.getItem('hermes_sidebar_width'), 10);
                if (!isNaN(savedW) && savedW >= 260 && savedW <= 600) {
                    this.sidebarWidth = savedW;
                } else {
                    this.sidebarWidth = 320;
                }
            } catch (_) {
                this.sidebarWidth = 320;
            }

            await this.checkAuth();
            if (!this.currentUser) {
                return;
            }

            await this.loadAppServices();
        },

        async loadAppServices() {
            await this.fetchStatus();
            await this.loadSessions();
            if (this.sessions && this.sessions.length > 0) {
                this.sessionID = this.sessions[0].session_id;
            } else {
                const uid = this.currentUser ? this.currentUser.id : 1;
                this.sessionID = 'web:u' + uid + ':chat_' + Date.now();
            }
            await this.loadChatHistory(true);
            await this.loadDBConfig();
            await this.loadAIConfig();
            await this.loadVoiceConfig();
            await this.loadTelegramConfig();
            await this.loadWhitelist();
            await this.loadSchemaMemory();
            await this.checkAnalysisStatus();
            await this.loadLearningInsights();
            await this.loadTasks();
            await this.loadDebtCampaigns();
            this.updateTodayDate();
            this.loadSuggestedPrompts();
            this.setupWebSocket();

            // Refresh status periodically
            if (!this.statusInterval) {
                this.statusInterval = setInterval(() => {
                    if (this.currentUser) this.fetchStatus();
                }, 8000);
            }
        },

        toggleTheme() {
            this.isDark = !this.isDark;
            try {
                localStorage.setItem('hermes_theme', this.isDark ? 'dark' : 'light');
            } catch (_) {}
            this.applyTheme();
        },

        applyTheme() {
            if (this.isDark) {
                document.documentElement.classList.add('dark');
            } else {
                document.documentElement.classList.remove('dark');
            }
        },

        setupWebSocket() {
            const loc = window.location;
            const wsProtocol = loc.protocol === 'https:' ? 'wss:' : 'ws:';
            const wsURL = `${wsProtocol}//${loc.host}/ws`;

            this.ws = new WebSocket(wsURL);

            this.ws.onmessage = (event) => {
                try {
                    const data = JSON.parse(event.data);
                    this.handleWSEvent(data);
                } catch (e) {
                    console.error('WS parse error:', e);
                }
            };

            this.ws.onclose = () => {
                setTimeout(() => this.setupWebSocket(), 3000);
            };
        },

        async handleWSEvent(event) {
            switch (event.type) {
                case 'whatsapp_status':
                    if (event.payload) {
                        this.status.whatsapp.status = event.payload.status;
                        if (event.payload.phone) this.status.whatsapp.phone = event.payload.phone;
                        if (event.payload.phone_local) this.status.whatsapp.phone_local = event.payload.phone_local;
                        if (event.payload.qr) {
                            this.whatsappQR = event.payload.qr;
                        } else if (event.payload.status === 'logged_in') {
                            this.whatsappQR = '';
                        }
                    }
                    break;
                case 'db_status':
                    if (event.payload) {
                        this.status.database.connected = event.payload.connected;
                        this.status.database.type = event.payload.type;
                        this.status.database.read_only = event.payload.read_only;
                    }
                    break;
                case 'schema_analysis_progress':
                    if (event.payload) {
                        this.analysisStatus = event.payload;
                    }
                    break;
                case 'schema_analysis_done':
                    if (event.payload) {
                        this.analysisStatus = event.payload;
                        this.loadSchemaMemory();
                        this.loadSuggestedPrompts(true);
                    }
                    break;
                case 'chat_started':
                    if (event.payload && event.payload.session_id) {
                        const sid = event.payload.session_id;
                        if (!this.runningSessions[sid]) {
                            this.runningSessions[sid] = {
                                startTime: Date.now(),
                                liveSteps: [],
                                currentThought: 'Orvio AI is thinking and analyzing your request...',
                                liveElapsedStr: '0.0s'
                            };
                        }
                        if (sid === this.sessionID) {
                            this.isThinking = true;
                        }
                        this.loadSessions();
                    }
                    break;

                case 'thought_step':
                    if (event.payload && event.payload.session_id) {
                        const sid = event.payload.session_id;
                        const step = event.payload.step;
                        if (!this.runningSessions[sid]) {
                            this.runningSessions[sid] = {
                                startTime: Date.now(),
                                liveSteps: [],
                                currentThought: step.title,
                                liveElapsedStr: '0.0s'
                            };
                        }
                        const rInfo = this.runningSessions[sid];
                        rInfo.currentThought = step.title;
                        const ex = rInfo.liveSteps.find(s => s.index === step.index);
                        if (ex) {
                            ex.output = step.output;
                            ex.title = step.title;
                            ex.input = step.input;
                        } else {
                            rInfo.liveSteps.push(step);
                        }

                        if (sid === this.sessionID) {
                            this.isThinking = true;
                            this.currentThought = step.title;
                            this.liveExecutingCommand = {
                                tool: step.tool,
                                title: step.title,
                                input: step.input,
                                output: step.output
                            };
                            const existing = this.liveSteps.find(s => s.index === step.index);
                            if (existing) {
                                existing.output = step.output;
                                existing.title = step.title;
                                existing.input = step.input;
                            } else {
                                this.liveSteps.push(step);
                            }
                        }
                    }
                    break;

                case 'chat_stopped':
                    if (event.payload && event.payload.session_id) {
                        const sid = event.payload.session_id;
                        delete this.runningSessions[sid];
                        if (sid === this.sessionID) {
                            this.isThinking = false;
                            this.abortController = null;
                            this.currentThought = '';
                            this.liveExecutingCommand = null;
                            this.liveSteps = [];
                            if (this._activeStreamTimer) {
                                clearInterval(this._activeStreamTimer);
                                this._activeStreamTimer = null;
                            }
                            if (this.elapsedTimer) {
                                clearInterval(this.elapsedTimer);
                                this.elapsedTimer = null;
                            }
                        }
                    }
                    break;

                case 'session_title_updated':
                    if (event.payload && event.payload.session_id && event.payload.title) {
                        const sid = event.payload.session_id;
                        const targetSess = (this.sessions || []).find(s => s.session_id === sid);
                        if (targetSess) {
                            targetSess.title = event.payload.title;
                        } else {
                            this.loadSessions();
                        }
                    }
                    break;

                case 'chat_completed':
                    if (event.payload && event.payload.session_id) {
                        const sid = event.payload.session_id;
                        delete this.runningSessions[sid];
                        await this.loadSessions();

                        if (sid === this.sessionID) {
                            this.isThinking = false;
                            this.currentThought = '';
                            this.liveExecutingCommand = null;
                            this.liveSteps = [];
                            // Do not reload chat history or scroll here; sendMessage handles streaming & viewport anchoring
                        } else {
                            const sObj = this.sessions.find(s => s.session_id === sid);
                            const title = sObj ? sObj.title : 'Previous conversation';
                            this.completedSessions[sid] = {
                                time: new Date().toLocaleTimeString((this.lang === 'ar' ? 'ar-EG' : 'en-US'), { hour: '2-digit', minute: '2-digit' }),
                                title: title
                            };
                            this.showBackgroundToast(sid, title);
                        }
                    }
                    break;
            }
        },

        async fetchStatus() {
            try {
                const res = await fetch('/api/status');
                if (res.ok) {
                    const data = await res.json();
                    this.status = data;
                    if (data && data.voice) {
                        this.voiceStatus = data.voice;
                    }
                }
            } catch (e) {
                console.error('Failed to fetch status:', e);
            }
        },

        startNewChat() {
            this.tab = 'chat';
            const uid = this.currentUser ? this.currentUser.id : 1;
            this.sessionID = 'web:u' + uid + ':chat_' + Date.now();
            this.messages = [];
            this.chatInput = '';
            this.attachment = null;
            this.isThinking = false;
            this.abortController = null;
            this.currentThought = '';
            this.liveExecutingCommand = null;
            this.liveSteps = [];
            if (window.innerWidth < 640) this.sidebarOpen = false;
        },

        stripInjectedMetadata(str) {
            if (!str) return '';
            let s = str.trim();
            while (s.startsWith('[')) {
                const closeIdx = s.indexOf(']');
                if (closeIdx === -1) break;
                s = s.substring(closeIdx + 1).trim();
            }
            const lastBracket = s.lastIndexOf('[');
            if (lastBracket !== -1) {
                const tag = s.substring(lastBracket);
                if (tag.includes('تنبيه:') || tag.includes('ملاحظة') || tag.includes('ملاحظة هامة:')) {
                    s = s.substring(0, lastBracket).trim();
                }
            }
            return s;
        },

        async loadSessions() {
            try {
                const res = await fetch('/api/chat/sessions');
                if (res.ok) {
                    const data = await res.json() || [];
                    const mapped = data
                        .filter(s => !(s.session_id || '').startsWith('debt_customer:'))
                        .map(s => {
                            let title = this.stripInjectedMetadata(s.title || '');
                            title = title.replace(/\n+/g, ' ').trim();
                            if (!title || title.startsWith('??')) {
                                title = 'New conversation';
                            }
                            return {
                                ...s,
                                title: title,
                                is_pinned: !!s.is_pinned,
                                is_archived: !!s.is_archived
                            };
                        });

                    // Ensure all running sessions are present in the list
                    for (const rsid in this.runningSessions) {
                        if (rsid.startsWith('debt_customer:')) continue;
                        if (!mapped.some(s => s.session_id === rsid)) {
                            mapped.unshift({
                                session_id: rsid,
                                title: this.runningSessions[rsid].title || 'Conversation in progress...',
                                channel: 'web',
                                is_pinned: false,
                                is_archived: false,
                                updated_at: new Date().toISOString()
                            });
                        }
                    }

                    this.sessions = mapped;
                }
            } catch (e) {
                console.error('Failed to load chat sessions:', e);
            }
        },

        getFilteredSessions() {
            let list = (this.sessions || []).filter(s => !s.is_archived && !(s.session_id || '').startsWith('debt_customer:'));
            if (this.searchQuery && this.searchQuery.trim()) {
                const q = this.searchQuery.trim().toLowerCase();
                list = list.filter(s => 
                    (s.title && s.title.toLowerCase().includes(q)) ||
                    (s.sender_label && s.sender_label.toLowerCase().includes(q)) ||
                    (s.session_id && s.session_id.toLowerCase().includes(q))
                );
            }
            // Pinned conversations stay at the top
            return list.sort((a, b) => (b.is_pinned ? 1 : 0) - (a.is_pinned ? 1 : 0));
        },

        getArchivedSessions() {
            return (this.sessions || []).filter(s => !!s.is_archived);
        },

        async renameSession(sid, currentTitle) {
            const newTitle = await this.uiPrompt('Rename conversation:', currentTitle || '');
            if (!newTitle || !newTitle.trim() || newTitle.trim() === currentTitle) return;
            try {
                const res = await fetch('/api/chat/session/update', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ session_id: sid, title: newTitle.trim() })
                });
                if (res.ok) {
                    await this.loadSessions();
                }
            } catch (e) {
                console.error('Rename session error:', e);
            }
        },

        async togglePinSession(sid, isPinned) {
            try {
                const res = await fetch('/api/chat/session/update', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ session_id: sid, is_pinned: !isPinned })
                });
                if (res.ok) {
                    await this.loadSessions();
                }
            } catch (e) {
                console.error('Toggle pin session error:', e);
            }
        },

        async toggleArchiveSession(sid, isArchived) {
            try {
                const res = await fetch('/api/chat/session/update', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ session_id: sid, is_archived: !isArchived })
                });
                if (res.ok) {
                    await this.loadSessions();
                    // If the active session was archived, switch to first active or new chat
                    if (!isArchived && this.sessionID === sid) {
                        const active = this.getFilteredSessions();
                        if (active.length > 0) {
                            await this.switchSession(active[0].session_id);
                        } else {
                            this.startNewChat();
                        }
                    }
                }
            } catch (e) {
                console.error('Toggle archive session error:', e);
            }
        },

        toggleSearch() {
            this.searchOpen = !this.searchOpen;
            if (this.searchOpen) {
                setTimeout(() => {
                    const input = document.getElementById('sidebarSearchInput');
                    if (input) input.focus();
                }, 100);
            } else {
                this.searchQuery = '';
            }
        },

        startSidebarResize(e) {
            e.preventDefault();
            this.isResizingSidebar = true;
            document.body.classList.add('select-none', 'cursor-col-resize');

            const onPointerMove = (ev) => {
                // Support both LTR (sidebar on left) and RTL (sidebar on right)
                const rawWidth = document.documentElement.dir === 'rtl'
                    ? (window.innerWidth - ev.clientX)
                    : ev.clientX;
                const newWidth = Math.max(220, Math.min(rawWidth, Math.min(600, window.innerWidth * 0.75)));
                this.sidebarWidth = Math.round(newWidth);
            };

            const onPointerUp = () => {
                this.isResizingSidebar = false;
                document.body.classList.remove('select-none', 'cursor-col-resize');
                window.removeEventListener('pointermove', onPointerMove);
                window.removeEventListener('pointerup', onPointerUp);
                try {
                    localStorage.setItem('hermes_sidebar_width', this.sidebarWidth);
                } catch (_) {}
            };

            window.addEventListener('pointermove', onPointerMove);
            window.addEventListener('pointerup', onPointerUp);
        },

        resetSidebarWidth() {
            this.sidebarWidth = 280;
            try {
                localStorage.setItem('hermes_sidebar_width', 280);
            } catch (_) {}
        },

        async switchSession(sid) {
            this.tab = 'chat';
            this.sessionID = sid;
            
            // Clear background completion badge when user opens this session
            if (this.completedSessions[sid]) {
                delete this.completedSessions[sid];
            }

            // Restore running thinking state if this session is currently executing
            if (this.runningSessions[sid]) {
                this.isThinking = true;
                const r = this.runningSessions[sid];
                this.abortController = r.abortController || null;
                this.currentThought = r.currentThought || 'Orvio AI is thinking and analyzing your request...';
                this.liveExecutingCommand = null;
                this.liveSteps = r.liveSteps || [];
                this.liveElapsedStr = r.liveElapsedStr || '0.0s';
            } else {
                this.isThinking = false;
                this.abortController = null;
                this.currentThought = '';
                this.liveExecutingCommand = null;
                this.liveSteps = [];
            }

            if (window.innerWidth < 640) this.sidebarOpen = false;
            await this.loadChatHistory(true);
        },

        async deleteSession(sid, event) {
            if (event) event.stopPropagation();
            if (!await this.uiConfirm('Delete this entire conversation?')) return;
            try {
                await fetch('/api/chat/session/delete', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ session_id: sid })
                });
                await this.loadSessions();
                if (this.sessionID === sid) {
                    if (this.sessions && this.sessions.length > 0) {
                        await this.switchSession(this.sessions[0].session_id);
                    } else {
                        this.startNewChat();
                    }
                }
            } catch (e) {
                console.error('Delete session error:', e);
            }
        },

        // Chat methods
        async loadChatHistory(shouldScrollBottom = false) {
            try {
                const res = await fetch(`/api/chat/history?session_id=${encodeURIComponent(this.sessionID)}`);
                if (res.ok) {
                    const data = await res.json();
                    this.messages = (data || []).map(m => {
                        let thoughts = [];
                        if (m.thought_steps_json && m.thought_steps_json !== 'null') {
                            try {
                                const parsed = JSON.parse(m.thought_steps_json);
                                if (Array.isArray(parsed)) {
                                    thoughts = parsed;
                                }
                            } catch (_) {}
                        }
                        const timeStr = m.created_at ? new Date(m.created_at).toLocaleTimeString((this.lang === 'ar' ? 'ar-EG' : 'en-US'), { hour: '2-digit', minute: '2-digit' }) : '';
                        let cleanContent = m.content || '';
                        if (m.role === 'user') {
                            cleanContent = this.stripInjectedMetadata(cleanContent);
                        }
                        let durationStr = '2.1s';
                        if (thoughts && thoughts.length > 0) {
                            durationStr = (thoughts.length * 1.3).toFixed(1) + 's';
                        }
                        return {
                            id: m.id,
                            role: m.role,
                            content: cleanContent,
                            thought_steps: thoughts.map(t => ({ ...t, expanded: false })),
                            showThoughts: false,
                            duration: durationStr,
                            time: timeStr,
                            created_at: m.created_at
                        };
                    });
                    const items = this.getNavigationRailItems();
                    if (items.length > 0) {
                        const last = items[items.length - 1];
                        this.activeQuestionMsgIdx = last.msgIndex !== undefined ? last.msgIndex : (last.turns ? last.turns[last.turns.length - 1].msgIndex : null);
                    }
                    if (shouldScrollBottom) {
                        this.scrollChat();
                    }
                }
            } catch (e) {
                console.error('Failed to load chat history:', e);
            }
        },

        updateTodayDate() {
            try {
                const now = new Date();
                const weekday = new Intl.DateTimeFormat('ar-SA', { weekday: 'long' }).format(now);
                let hijri = new Intl.DateTimeFormat('ar-SA-u-ca-islamic-umalqura-nu-latn', {
                    day: 'numeric',
                    month: 'long',
                    year: 'numeric'
                }).format(now);
                // Strip any pre-existing AH suffix before standardizing
                hijri = hijri.replace(/(?:\s*(?:هـ|ه|AH|ah))+\s*$/g, '').trim() + ' هـ';

                let gregorian = new Intl.DateTimeFormat((this.lang === 'ar' ? 'ar-EG-u-nu-latn' : 'en-US'), {
                    day: 'numeric',
                    month: 'long',
                    year: 'numeric'
                }).format(now);
                gregorian = gregorian.replace(/(?:\s*(?:م|AD|ad))+\s*$/g, '').trim() + ' م';

                this.todayDate = { weekday, hijri, gregorian };
            } catch (e) {
                const now = new Date();
                this.todayDate = {
                    weekday: 'Today',
                    hijri: '',
                    gregorian: now.toLocaleDateString((this.lang === 'ar' ? 'ar-EG' : 'en-US'))
                };
            }
        },

        quickAsk(text) {
            this.tab = 'chat';
            // Clean any accidental technical table names from summary text
            let clean = (text || '')
                .replace(/(?:من|في)?\s*جدول\s*\[?[a-zA-Z0-9_]+\]?/gi, '')
                .replace(/\s{2,}/g, ' ')
                .trim();
            this.chatInput = clean || text;
            this.sendMessage();
        },

        async loadSuggestedPrompts(forceRefresh = false) {
            if (this.loadingSuggestions) return;
            this.loadingSuggestions = true;
            try {
                const url = '/api/chat/suggested-prompts' + (forceRefresh ? '?refresh=true' : '');
                const res = await fetch(url);
                if (res.ok) {
                    const data = await res.json();
                    if (data.cards && Array.isArray(data.cards) && data.cards.length >= 4) {
                        this.suggestedCards = data.cards;
                    }
                }
            } catch (e) {
                console.error('Failed to load suggested prompts:', e);
            } finally {
                this.loadingSuggestions = false;
            }
        },

        handleFileSelect(event) {
            const file = event.target.files && event.target.files[0];
            if (!file) return;

            const sizeFormatted = file.size > 1024 * 1024
                ? (file.size / (1024 * 1024)).toFixed(2) + ' MB'
                : (file.size / 1024).toFixed(1) + ' KB';

            const reader = new FileReader();
            reader.onload = (e) => {
                this.attachment = {
                    name: file.name,
                    size: sizeFormatted,
                    type: file.type || 'text/plain',
                    content: e.target.result
                };
            };
            reader.onerror = () => {
                this.uiAlert('Could not read the attached file.');
            };

            // Read file as text (ideal for SQL, CSV, JSON, logs, code, text)
            reader.readAsText(file);
            event.target.value = '';
        },

        removeAttachment() {
            this.attachment = null;
        },

        async handleFormSubmit() {
            if (this.isThinking) {
                if (this.chatInput.trim()) {
                    this.addToQueue(this.chatInput.trim());
                    this.chatInput = '';
                } else {
                    this.stopGeneration();
                }
                return;
            }
            await this.sendMessage();
        },

        addToQueue(text) {
            if (!text || !text.trim()) return;
            this.questionQueue.push({
                id: Date.now() + Math.random(),
                text: text.trim()
            });
        },

        removeQueuedQuestion(idx) {
            this.questionQueue.splice(idx, 1);
        },

        editQueuedQuestion(idx) {
            if (idx < 0 || idx >= this.questionQueue.length) return;
            const item = this.questionQueue.splice(idx, 1)[0];
            this.chatInput = item.text;
            this.$nextTick(() => {
                const el = document.getElementById('chatMainInput');
                if (el) el.focus();
            });
        },

        clearQuestionQueue() {
            this.questionQueue = [];
        },

        stopGeneration(targetSid = null) {
            const sid = targetSid || this.sessionID;
            if (this.runningSessions[sid] && this.runningSessions[sid].abortController) {
                this.runningSessions[sid].abortController.abort();
            } else if (this.abortController) {
                this.abortController.abort();
            }
            delete this.runningSessions[sid];

            // Inform backend to cancel session reasoning immediately
            fetch('/api/chat/stop', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ session_id: sid })
            }).catch(() => {});

            if (sid === this.sessionID) {
                this.isThinking = false;
                this.abortController = null;
                this.currentThought = '';
                this.liveExecutingCommand = null;
                this.liveSteps = [];
                if (this._activeStreamTimer) {
                    clearInterval(this._activeStreamTimer);
                    this._activeStreamTimer = null;
                }
                if (this.elapsedTimer) {
                    clearInterval(this.elapsedTimer);
                    this.elapsedTimer = null;
                }
                this.messages.push({
                    role: 'assistant',
                    content: '⏹️ Response stopped by user.',
                    thought_steps: [],
                    time: new Date().toLocaleTimeString((this.lang === 'ar' ? 'ar-EG' : 'en-US'), { hour: '2-digit', minute: '2-digit' }),
                    created_at: new Date().toISOString()
                });
            }
        },

        showBackgroundToast(sid, title) {
            this.backgroundToast = {
                sessionId: sid,
                title: title || 'Previous conversation',
                time: new Date().toLocaleTimeString((this.lang === 'ar' ? 'ar-EG' : 'en-US'), { hour: '2-digit', minute: '2-digit' })
            };
            clearTimeout(this._toastTimeout);
            this._toastTimeout = setTimeout(() => {
                this.backgroundToast = null;
            }, 8000);
        },

        copyUserMessage(content, idx) {
            navigator.clipboard.writeText(content).then(() => {
                this.copiedUserIdx = idx;
                setTimeout(() => { this.copiedUserIdx = null; }, 2000);
            });
        },

        async retryUserMessage(idxOrContent) {
            if (this.isThinking) return;
            let idx = typeof idxOrContent === 'number' ? idxOrContent : -1;
            let targetText = typeof idxOrContent === 'string' ? idxOrContent : '';
            if (idx >= 0 && idx < this.messages.length) {
                const targetMsg = this.messages[idx];
                targetText = targetMsg.content || '';
                const targetID = targetMsg.id;
                if (targetID) {
                    try {
                        await fetch('/api/chat/rollback', {
                            method: 'POST',
                            headers: { 'Content-Type': 'application/json' },
                            body: JSON.stringify({
                                session_id: this.sessionID,
                                message_id: targetID
                            })
                        });
                    } catch (e) {
                        console.error('Failed to rollback before retry:', e);
                    }
                }
                this.messages = this.messages.slice(0, idx);
            }
            if (!targetText || !targetText.trim()) return;
            await this.sendMessage(targetText);
        },

        editUserMessage(idx) {
            if (idx < 0 || idx >= this.messages.length) return;
            const text = this.messages[idx].content || '';
            this.chatInput = text;
            this.$nextTick(() => {
                const el = document.getElementById('chatMainInput');
                if (el) el.focus();
            });
        },

        async rollbackUserMessage(idx) {
            if (idx < 0 || idx >= this.messages.length) return;
            const targetMsg = this.messages[idx];
            const targetText = targetMsg.content || '';
            const targetID = targetMsg.id;

            if (!await this.uiConfirm('Rollback to this question? Later replies will be removed and the question restored to the input box.')) return;

            // 1. Instantly and completely terminate reasoning if bot is currently thinking
            if (this.runningSessions[this.sessionID] && this.runningSessions[this.sessionID].abortController) {
                this.runningSessions[this.sessionID].abortController.abort();
            } else if (this.abortController) {
                this.abortController.abort();
            }
            delete this.runningSessions[this.sessionID];

            this.isThinking = false;
            this.abortController = null;
            this.currentThought = '';
            this.liveExecutingCommand = null;
            this.liveSteps = [];
            if (this._activeStreamTimer) {
                clearInterval(this._activeStreamTimer);
                this._activeStreamTimer = null;
            }
            if (this.elapsedTimer) {
                clearInterval(this.elapsedTimer);
                this.elapsedTimer = null;
            }

            // 2. Immediately stop backend reasoning goroutine
            fetch('/api/chat/stop', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ session_id: this.sessionID })
            }).catch(() => {});

            // 3. Rollback database records from message onwards
            if (targetID) {
                try {
                    await fetch('/api/chat/rollback', {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({
                            session_id: this.sessionID,
                            message_id: targetID
                        })
                    });
                } catch(e) {
                    console.error('Failed to rollback in database:', e);
                }
            }

            // 4. Update UI state cleanly
            this.messages = this.messages.slice(0, idx);
            this.chatInput = targetText;
            this.$nextTick(() => {
                const el = document.getElementById('chatMainInput');
                if (el) el.focus();
            });
        },

        async sendMessage(overrideText = null) {
            let text = overrideText !== null ? overrideText.trim() : this.chatInput.trim();
            const hasAttachment = !overrideText && !!this.attachment;
            if (!text && !hasAttachment) return;
            
            if (this.isThinking) {
                this.addToQueue(text);
                if (overrideText === null) this.chatInput = '';
                return;
            }

            const activeSid = this.sessionID;
            let promptPayload = text;
            let displayMessage = text;

            if (hasAttachment) {
                const attachBadge = `📎 **Attachment:** \`${this.attachment.name}\` (${this.attachment.size})`;
                if (text) {
                    displayMessage = `${text}\n\n${attachBadge}`;
                    promptPayload = `${text}\n\n[Attached file content: ${this.attachment.name}]\n\`\`\`\n${this.attachment.content || ''}\n\`\`\``;
                } else {
                    displayMessage = `${attachBadge}\n\nPlease inspect and analyze this file.`;
                    promptPayload = `Please inspect and analyze the following attached file (${this.attachment.name}):\n\`\`\`\n${this.attachment.content || ''}\n\`\`\``;
                }
            }

            // Optimistically add user message to active view
            const nowTime = new Date().toLocaleTimeString(this.lang === 'ar' ? (this.lang === 'ar' ? 'ar-EG' : 'en-US') : 'en-US', { hour: '2-digit', minute: '2-digit' });
            const userMsgIdx = this.messages.length;
            this.messages.push({
                role: 'user',
                content: displayMessage,
                time: nowTime,
                created_at: new Date().toISOString()
            });

            // Immediately scroll container so user sees their new question at the top!
            this.$nextTick(() => {
                this.scrollToQuestion(userMsgIdx);
            });
            setTimeout(() => {
                this.scrollToQuestion(userMsgIdx);
            }, 40);
            setTimeout(() => {
                this.scrollToQuestion(userMsgIdx);
            }, 160);

            if (overrideText === null) {
                this.chatInput = '';
                this.attachment = null;
            }

            const sessionAbort = new AbortController();
            const reqStartTime = Date.now();

            // Track this session in runningSessions map
            let sessionSummaryTitle = text ? (text.length > 35 ? text.slice(0, 32) + '...' : text) : 'New conversation';
            this.runningSessions[activeSid] = {
                startTime: reqStartTime,
                title: sessionSummaryTitle,
                abortController: sessionAbort,
                liveSteps: [],
                currentThought: 'Orvio AI is thinking and analyzing your request...',
                liveElapsedStr: '0.0s'
            };

            // If user is currently looking at activeSid, enable active view thinking
            if (this.sessionID === activeSid) {
                this.isThinking = true;
                this.abortController = sessionAbort;
                this.liveShowThoughts = false;
                this.liveElapsedStr = "0.0s";
                this.currentThought = 'Orvio AI is thinking and analyzing your request...';
                this.liveExecutingCommand = null;
                this.liveSteps = [];
                this.$nextTick(() => {
                    this.scrollToQuestion(userMsgIdx);
                });
            }

            // Live timer updating all running sessions
            if (this._liveTimer) clearInterval(this._liveTimer);
            this._liveTimer = setInterval(() => {
                const anyRunning = Object.keys(this.runningSessions).length > 0;
                if (!anyRunning) {
                    clearInterval(this._liveTimer);
                    return;
                }
                for (const sid in this.runningSessions) {
                    const r = this.runningSessions[sid];
                    r.liveElapsedStr = ((Date.now() - r.startTime) / 1000).toFixed(1) + 's';
                }
                if (this.runningSessions[this.sessionID]) {
                    this.liveElapsedStr = this.runningSessions[this.sessionID].liveElapsedStr;
                }
            }, 100);

            // Update session list in sidebar immediately
            this.loadSessions();

            try {
                const res = await fetch('/api/chat/message', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    signal: sessionAbort.signal,
                    body: JSON.stringify({
                        session_id: activeSid,
                        message: promptPayload
                    })
                });

                const data = await res.json();
                const isStillSameView = (this.sessionID === activeSid);

                delete this.runningSessions[activeSid];

                if (res.ok) {
                    const ansTime = new Date().toLocaleTimeString((this.lang === 'ar' ? 'ar-EG' : 'en-US'), { hour: '2-digit', minute: '2-digit' });
                    const elapsedMs = Date.now() - reqStartTime;
                    const durationStr = elapsedMs < 60000 
                        ? (elapsedMs / 1000).toFixed(1) + 's' 
                        : Math.floor(elapsedMs / 60000) + 'm ' + Math.round((elapsedMs % 60000) / 1000) + 's';
                    
                    if (isStillSameView) {
                        const rawSteps = (data.thought_steps && data.thought_steps.length > 0) ? data.thought_steps : this.liveSteps;
                        const fullReply = data.reply || '';

                        // Cancel any previous stream timer
                        if (this._activeStreamTimer) {
                            clearInterval(this._activeStreamTimer);
                            this._activeStreamTimer = null;
                        }

                        // Add assistant message to Alpine reactive array
                        this.messages.push({
                            id: data.id || null,
                            role: 'assistant',
                            content: '',
                            thought_steps: (rawSteps || []).map(t => ({ ...t, expanded: false })),
                            showThoughts: false,
                            duration: durationStr,
                            time: ansTime,
                            created_at: new Date().toISOString()
                        });
                        const assistantIdx = this.messages.length - 1;

                        // Ensure viewport stays anchored to user question and top of reply
                        this.$nextTick(() => {
                            this.scrollToQuestion(userMsgIdx);
                        });
                        setTimeout(() => {
                            this.scrollToQuestion(userMsgIdx);
                        }, 50);

                        // Word-by-word animated typewriter streaming
                        const tokens = fullReply.split(/(\s+)/);
                        let tokenIdx = 0;
                        const tokensPerTick = Math.max(1, Math.ceil(tokens.length / 75));

                        this._activeStreamTimer = setInterval(() => {
                            tokenIdx = Math.min(tokens.length, tokenIdx + tokensPerTick);
                            if (this.messages[assistantIdx]) {
                                this.messages[assistantIdx].content = tokens.slice(0, tokenIdx).join('');
                            }
                            if (tokenIdx >= tokens.length) {
                                clearInterval(this._activeStreamTimer);
                                this._activeStreamTimer = null;
                                if (this.messages[assistantIdx]) {
                                    this.messages[assistantIdx].content = fullReply;
                                }
                            }
                        }, 22);
                    } else {
                        // User has switched to another session! Mark as completed with notification
                        const sObj = this.sessions.find(s => s.session_id === activeSid);
                        const sTitle = sObj ? sObj.title : sessionSummaryTitle;
                        this.completedSessions[activeSid] = {
                            time: ansTime,
                            title: sTitle
                        };
                        this.showBackgroundToast(activeSid, sTitle);
                    }

                    this.loadSchemaMemory();
                    await this.loadSessions();
                } else {
                    if (isStillSameView) {
                        this.messages.push({
                            role: 'assistant',
                            content: `⚠️ Error: ${data.error || 'Failed to process request'}`,
                            thought_steps: [],
                            time: new Date().toLocaleTimeString((this.lang === 'ar' ? 'ar-EG' : 'en-US'), { hour: '2-digit', minute: '2-digit' })
                        });
                    }
                    await this.loadSessions();
                }
            } catch (e) {
                delete this.runningSessions[activeSid];
                const isStillSameView = (this.sessionID === activeSid);
                if (e.name === 'AbortError') {
                    if (isStillSameView) {
                        // Handled in stopGeneration
                    }
                } else {
                    if (isStillSameView) {
                        this.messages.push({
                            role: 'assistant',
                            content: `⚠️ Server unreachable: ${e.message}`,
                            thought_steps: [],
                            time: new Date().toLocaleTimeString((this.lang === 'ar' ? 'ar-EG' : 'en-US'), { hour: '2-digit', minute: '2-digit' })
                        });
                    }
                }
            } finally {
                if (this.sessionID === activeSid) {
                    this.isThinking = false;
                    this.abortController = null;
                    this.currentThought = '';
                    this.liveExecutingCommand = null;
                    this.liveSteps = [];
                }
                await this.loadSessions();

                // Process question queue if any for this active view
                if (this.sessionID === activeSid && this.questionQueue.length > 0) {
                    const nextQ = this.questionQueue.shift();
                    setTimeout(() => {
                        this.sendMessage(nextQ.text);
                    }, 350);
                }
            }
        },

        async clearChat() {
            if (!await this.uiConfirm('Clear the entire history of this conversation?')) return;
            try {
                await fetch('/api/chat/clear', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ session_id: this.sessionID })
                });
                this.messages = [];
                await this.loadSessions();
            } catch (e) {
                console.error('Clear chat error:', e);
            }
        },

        getCurrentSessionInfo() {
            const s = (this.sessions || []).find(x => x.session_id === this.sessionID);
            let title = '';
            if (this.messages && this.messages.length > 0) {
                const firstUser = this.messages.find(m => m.role === 'user');
                if (firstUser && firstUser.content) {
                    title = this.stripInjectedMetadata(firstUser.content).replace(/\n+/g, ' ').trim();
                }
            }
            if (!title && s && s.title) {
                title = s.title;
            }
            if (!title || title.startsWith('??')) {
                title = 'New conversation';
            }

            // User name
            let userName = 'System User';
            if (this.currentUser) {
                userName = this.currentUser.name || this.currentUser.username || 'System User';
            }

            // Start date / time
            let startDateStr = '';
            let startTimestamp = null;
            if (this.messages && this.messages.length > 0) {
                const firstMsg = this.messages[0];
                if (firstMsg.created_at) {
                    startTimestamp = new Date(firstMsg.created_at);
                }
            }
            if ((!startTimestamp || isNaN(startTimestamp.getTime())) && s) {
                if (s.started_at) {
                    startTimestamp = new Date(s.started_at);
                } else if (s.last_activity) {
                    startTimestamp = new Date(s.last_activity);
                }
            }
            if ((!startTimestamp || isNaN(startTimestamp.getTime())) && this.sessionID && this.sessionID.includes('chat_')) {
                const parts = this.sessionID.split('chat_');
                if (parts.length > 1) {
                    const ts = parseInt(parts[1], 10);
                    if (!isNaN(ts) && ts > 0) startTimestamp = new Date(ts);
                }
            }

            if (startTimestamp && !isNaN(startTimestamp.getTime())) {
                startDateStr = startTimestamp.toLocaleString((this.lang === 'ar' ? 'ar-EG' : 'en-US'), {
                    year: 'numeric',
                    month: 'long',
                    day: 'numeric',
                    hour: '2-digit',
                    minute: '2-digit'
                });
            } else {
                startDateStr = new Date().toLocaleString((this.lang === 'ar' ? 'ar-EG' : 'en-US'), {
                    year: 'numeric',
                    month: 'long',
                    day: 'numeric',
                    hour: '2-digit',
                    minute: '2-digit'
                });
            }

            return {
                title: title,
                userName: userName,
                startDateStr: startDateStr
            };
        },

        exportChatJSON() {
            if (!this.messages || this.messages.length === 0) {
                this.uiAlert('No messages to export in this conversation yet.');
                return;
            }

            const info = this.getCurrentSessionInfo();
            const exportData = {
                title: info.title,
                session_id: this.sessionID,
                user: info.userName,
                exported_at: new Date().toISOString(),
                started_at: info.startDateStr,
                total_messages: this.messages.length,
                messages: this.messages.map(m => ({
                    id: m.id,
                    role: m.role,
                    content: m.content,
                    time: m.time || '',
                    created_at: m.created_at || null,
                    thought_steps: m.thought_steps || []
                }))
            };

            // Format safe filename with conversation title
            let safeTitle = (info.title || 'chat')
                .replace(/[\\/:*?"<>|]+/g, '_')
                .replace(/\s+/g, '_')
                .slice(0, 60)
                .trim();
            if (!safeTitle || safeTitle === '_') {
                safeTitle = 'chat_' + this.sessionID;
            }

            const filename = `${safeTitle}.json`;
            const jsonStr = JSON.stringify(exportData, null, 2);
            const blob = new Blob([jsonStr], { type: 'application/json;charset=utf-8' });
            const url = URL.createObjectURL(blob);
            const link = document.createElement('a');
            link.href = url;
            link.download = filename;
            document.body.appendChild(link);
            link.click();
            document.body.removeChild(link);
            URL.revokeObjectURL(url);
        },

        copyResponse(content, idx) {
            navigator.clipboard.writeText(content).then(() => {
                this.copiedIdx = idx;
                setTimeout(() => {
                    this.copiedIdx = null;
                }, 2000);
            });
        },

        readAloud(content, idx) {
            if (!('speechSynthesis' in window)) {
                this.uiAlert('Your browser does not support text-to-speech.');
                return;
            }
            if (this.speakingIdx === idx) {
                window.speechSynthesis.cancel();
                this.speakingIdx = null;
                return;
            }
            window.speechSynthesis.cancel();
            const utterance = new SpeechSynthesisUtterance(content);
            utterance.lang = 'ar-SA';
            utterance.onend = () => {
                this.speakingIdx = null;
            };
            this.speakingIdx = idx;
            window.speechSynthesis.speak(utterance);
        },

        regenerate() {
            if (this.messages.length < 2 || this.isThinking) return;
            for (let i = this.messages.length - 1; i >= 0; i--) {
                if (this.messages[i].role === 'user') {
                    this.retryUserMessage(i);
                    break;
                }
            }
        },

        scrollChat() {
            setTimeout(() => {
                const el = this.$refs.chatContainer || document.getElementById('chatContainer');
                if (el) el.scrollTop = el.scrollHeight;
            }, 100);
        },

        scrollToMessageTop(msgIdx) {
            setTimeout(() => {
                const el = document.getElementById('msg-' + msgIdx);
                if (el) {
                    el.scrollIntoView({ behavior: 'smooth', block: 'start' });
                }
            }, 100);
        },

        scrollToBottom() {
            const el = this.$refs.chatContainer || document.getElementById('chatContainer');
            if (el) {
                el.scrollTo({ top: el.scrollHeight, behavior: 'smooth' });
                this.showScrollBottom = false;
            }
        },

        onChatScroll(e) {
            const el = e.target;
            const dist = el.scrollHeight - el.scrollTop - el.clientHeight;
            this.showScrollBottom = dist > 140;

            // Update active question dot on scroll
            const userMsgEls = el.querySelectorAll('[data-role="user"]');
            let currentActive = null;
            userMsgEls.forEach(item => {
                const rect = item.getBoundingClientRect();
                const containerRect = el.getBoundingClientRect();
                if (rect.top <= containerRect.top + 280) {
                    const idx = parseInt(item.getAttribute('data-msg-idx'), 10);
                    if (!isNaN(idx)) currentActive = idx;
                }
            });
            if (currentActive !== null) {
                this.activeQuestionMsgIdx = currentActive;
            }
        },

        formatDateTimeFull(isoStr) {
            if (!isoStr) return '';
            try {
                const d = new Date(isoStr);
                if (isNaN(d.getTime())) return '';
                const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
                const month = months[d.getMonth()];
                const day = d.getDate();
                const year = d.getFullYear();
                let hours = d.getHours();
                const minutes = d.getMinutes().toString().padStart(2, '0');
                const ampm = hours >= 12 ? 'PM' : 'AM';
                hours = hours % 12 || 12;
                return `${month} ${day}, ${year} at ${hours}:${minutes} ${ampm}`;
            } catch (_) {
                return '';
            }
        },

        formatGroupSubtitle(startIso, endIso, turnsCount) {
            let timeStr = '';
            try {
                const d1 = startIso ? new Date(startIso) : null;
                const d2 = endIso ? new Date(endIso) : null;
                if (d1 && !isNaN(d1.getTime())) {
                    const days = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
                    const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
                    const dayName = days[d1.getDay()];
                    const monthName = months[d1.getMonth()];
                    const day = d1.getDate();
                    
                    const formatTime = (d) => {
                        let h = d.getHours();
                        const m = d.getMinutes().toString().padStart(2, '0');
                        const ampm = h >= 12 ? 'PM' : 'AM';
                        h = h % 12 || 12;
                        return `${h}:${m} ${ampm}`;
                    };

                    const t1 = formatTime(d1);
                    if (d2 && !isNaN(d2.getTime())) {
                        const t2 = formatTime(d2);
                        timeStr = `${dayName}, ${monthName} ${day}, ${t1} – ${t2}`;
                    } else {
                        timeStr = `${dayName}, ${monthName} ${day}, ${t1}`;
                    }
                }
            } catch (_) {}
            
            if (!timeStr) timeStr = 'Previous questions';
            return `${timeStr} • ${turnsCount} turns`;
        },

        formatTurnTime(isoStr) {
            if (!isoStr) return '';
            try {
                const d = new Date(isoStr);
                if (isNaN(d.getTime())) return '';
                let h = d.getHours();
                const m = d.getMinutes().toString().padStart(2, '0');
                const ampm = h >= 12 ? 'PM' : 'AM';
                h = h % 12 || 12;
                return `${h}:${m} ${ampm}`;
            } catch (_) {
                return '';
            }
        },

        isProcessingDot(p, pIdx) {
            if (!this.isThinking) return false;
            const items = this.getNavigationRailItems();
            return pIdx === items.length - 1;
        },

        isGroupActive(group) {
            if (!group || !group.turns) return false;
            return group.turns.some(t => t.msgIndex === this.activeQuestionMsgIdx);
        },

        getQuestionPoints() {
            return this.getNavigationRailItems();
        },

        getNavigationRailItems() {
            const list = [];
            let qNum = 0;
            const userMessages = this.messages.filter(m => m.role === 'user');
            const total = userMessages.length;
            if (total === 0) return [];

            for (let i = 0; i < this.messages.length; i++) {
                if (this.messages[i].role === 'user') {
                    qNum++;
                    const userMsg = this.messages[i];
                    let ansSnippet = '';
                    for (let j = i + 1; j < this.messages.length; j++) {
                        if (this.messages[j].role === 'assistant') {
                            if (this.messages[j].content) {
                                let c = this.messages[j].content
                                    .replace(/```[\s\S]*?```/g, '')
                                    .replace(/[#*_`>]/g, '')
                                    .replace(/\s+/g, ' ')
                                    .trim();
                                ansSnippet = c.slice(0, 240);
                                if (!ansSnippet && this.messages[j].content) {
                                    ansSnippet = this.messages[j].content.slice(0, 200);
                                }
                            }
                            break;
                        }
                    }

                    const fullTime = userMsg.created_at ? this.formatDateTimeFull(userMsg.created_at) : (userMsg.time || 'Just now');
                    const shortTime = userMsg.created_at ? this.formatTurnTime(userMsg.created_at) : (userMsg.time || '');

                    list.push({
                        index: qNum,
                        total: total,
                        msgIndex: i,
                        question: userMsg.content ? userMsg.content.trim() : 'Question without text',
                        answerSnippet: ansSnippet,
                        time: fullTime,
                        shortTime: shortTime,
                        createdAt: userMsg.created_at || null
                    });
                }
            }

            // If total questions is small (<= 12), keep every item as a single dot
            if (total <= 12) {
                return list.map(q => ({
                    type: 'single',
                    ...q
                }));
            }

            // When questions are many (> 12):
            // Keep the most recent 6-8 questions as individual dots
            // Group older questions into clusters of 5-8 questions (vertical capsule bars)
            const recentCount = Math.min(8, Math.max(5, Math.floor(total * 0.25)));
            const olderQuestions = list.slice(0, total - recentCount);
            const recentQuestions = list.slice(total - recentCount);

            const railItems = [];
            const groupSize = 6;

            for (let i = 0; i < olderQuestions.length; i += groupSize) {
                const chunk = olderQuestions.slice(i, i + groupSize);
                const firstQ = chunk[0];
                const lastQ = chunk[chunk.length - 1];

                let groupTitle = firstQ.question.replace(/\n+/g, ' ');
                if (groupTitle.length > 40) {
                    groupTitle = groupTitle.slice(0, 37) + '...';
                }

                const subtitle = this.formatGroupSubtitle(firstQ.createdAt, lastQ.createdAt, chunk.length);

                railItems.push({
                    type: 'group',
                    title: groupTitle,
                    subtitle: subtitle,
                    turnsCount: chunk.length,
                    startIdx: firstQ.index,
                    endIdx: lastQ.index,
                    turns: chunk.map(c => ({
                        index: c.index,
                        msgIndex: c.msgIndex,
                        time: c.shortTime,
                        question: c.question.replace(/\n+/g, ' ')
                    }))
                });
            }

            for (const rq of recentQuestions) {
                railItems.push({
                    type: 'single',
                    ...rq
                });
            }

            return railItems;
        },

        scrollToQuestion(msgIdx) {
            if (msgIdx === null || msgIdx === undefined || msgIdx < 0) {
                for (let i = this.messages.length - 1; i >= 0; i--) {
                    if (this.messages[i].role === 'user') {
                        msgIdx = i;
                        break;
                    }
                }
            }
            if (msgIdx === null || msgIdx === undefined || msgIdx < 0) return;
            this.activeQuestionMsgIdx = msgIdx;

            const performScroll = () => {
                const container = document.getElementById('chatContainer');
                const el = document.getElementById('msg-' + msgIdx);
                if (container && el) {
                    const containerRect = container.getBoundingClientRect();
                    const elRect = el.getBoundingClientRect();
                    const targetScrollTop = container.scrollTop + (elRect.top - containerRect.top) - 16;
                    container.scrollTo({ top: Math.max(0, targetScrollTop), behavior: 'smooth' });
                    return true;
                } else if (el) {
                    el.scrollIntoView({ behavior: 'smooth', block: 'start' });
                    return true;
                }
                return false;
            };

            if (!performScroll()) {
                requestAnimationFrame(() => {
                    performScroll();
                });
            }
        },

        getThoughtSummary(steps) {
            if (!steps || steps.length === 0) return 'Explore database and analyze results';
            const tools = new Set(steps.map(s => s.tool));
            const parts = [];
            if (tools.has('list_all_tables') || tools.has('search_memory_schema')) parts.push('Explore tables');
            if (tools.has('inspect_table_columns')) parts.push('Inspect schema & columns');
            if (tools.has('run_database_query') || tools.has('run_sql_query')) parts.push('Run SQL data queries');
            if (parts.length === 0) parts.push('Run analysis steps');
            parts.push('Compose final answer');
            return parts.join(', ');
        },

        _describeSqlActionInArabic(rawQuery) {
            const sql = String(rawQuery || '').replace(/\s+/g, ' ').trim();
            if (!sql) return 'Fetch and analyze data from database';
            const upper = sql.toUpperCase();

            // Check system dictionary / catalog lookups
            if (/\b(ALL_TABLES|USER_TABLES|ALL_TAB_COLUMNS|USER_TAB_COLUMNS|ALL_VIEWS|DBA_TABLES|INFORMATION_SCHEMA)\b/i.test(upper)) {
                return 'Search database table and column catalog';
            }

            // Extract primary table name after FROM or JOIN
            let tableName = '';
            const fromMatch = sql.match(/\bFROM\s+([A-Za-z0-9_.$"]+)/i);
            if (fromMatch && fromMatch[1]) {
                const candidate = fromMatch[1].replace(/"/g, '').trim();
                if (candidate && candidate.toUpperCase() !== 'DUAL' && !candidate.startsWith('(')) {
                    tableName = candidate.includes('.') ? candidate.split('.').pop() : candidate;
                }
            }

            let action = 'Extract and review data';
            if (/\bCOUNT\s*\(/i.test(upper)) {
                action = 'Count records';
            } else if (/\b(SUM|AVG|MAX|MIN)\s*\(/i.test(upper)) {
                action = 'Calculate totals & KPIs';
            } else if (/\bGROUP\s+BY\b/i.test(upper)) {
                action = 'Aggregate and analyze data';
            } else if (/\bORDER\s+BY\b/i.test(upper) && /\b(ROWNUM|FETCH\s+FIRST|LIMIT|TOP)\b/i.test(upper)) {
                action = 'Sort and retrieve top records';
            } else if (/\bWHERE\b/i.test(upper)) {
                action = 'Filter and search data';
            }

            return tableName ? `${action} from table ${tableName}` : `${action} from database`;
        },

        getFriendlyStepName(step) {
            if (!step) return 'Execute analysis step';
            let parsed = null;
            try {
                parsed = typeof step.input === 'string' ? JSON.parse(step.input) : step.input;
            } catch (_) {}

            if (step.tool === 'export_data_report') {
                const title = parsed && parsed.title ? parsed.title : '';
                return title ? `Export file: ${title}` : 'Create & export report file';
            }
            if (step.tool === 'run_database_query' || step.tool === 'run_sql_query') {
                if (parsed && parsed.reason) return parsed.reason;
                if (parsed && parsed.purpose) return parsed.purpose;
                const q = parsed && (parsed.query || parsed.sql) ? (parsed.query || parsed.sql) : '';
                return this._describeSqlActionInArabic(q);
            }
            if (step.tool === 'list_all_tables') {
                return 'List available database tables';
            }
            if (step.tool === 'inspect_table_columns') {
                const tbl = parsed && parsed.table_name ? parsed.table_name : '';
                return tbl ? `Inspect columns for table: ${tbl}` : 'Inspect table columns';
            }
            if (step.tool === 'search_memory_schema') {
                const kw = parsed && parsed.keyword ? parsed.keyword : '';
                return kw ? `Search schema memory for: ${kw}` : 'Search semantic schema memory';
            }
            if (step.tool === 'save_table_to_memory') {
                const tbl = parsed && parsed.table_name ? parsed.table_name : '';
                return tbl ? `Save description and schema for table ${tbl} to memory` : 'Save table summary to memory';
            }
            if (step.tool === 'discover_database_schema' || step.tool === 'smart_search_schema') {
                return 'Smart search in database catalog';
            }
            if (step.tool === 'create_debt_campaign_draft') {
                return 'Prepare debt follow-up campaign draft (no messages sent)';
            }
            if (step.tool === 'approve_and_start_debt_campaign') {
                return 'Approve & schedule daily WhatsApp debt follow-ups';
            }
            if (step.tool === 'get_debt_campaign_report') {
                return 'Generate promise-to-pay & follow-up report';
            }
            if (step.tool === 'manage_debt_campaign') {
                return 'Update debt campaign status';
            }
            return step.title || `Run tool: ${step.tool}`;
        },

        copyStepInput(step, e) {
            if (e) e.stopPropagation();
            const text = this.formatToolInput(step.input);
            navigator.clipboard.writeText(text).then(() => {
                step._copied = true;
                setTimeout(() => { step._copied = false; }, 1800);
            }).catch(() => {
                const ta = document.createElement('textarea');
                ta.value = text;
                document.body.appendChild(ta);
                ta.select();
                try { document.execCommand('copy'); step._copied = true; setTimeout(() => { step._copied = false; }, 1800); } catch (_) {}
                document.body.removeChild(ta);
            });
        },

        formatToolInput(inputStr) {
            if (!inputStr) return '';
            try {
                const obj = typeof inputStr === 'string' ? JSON.parse(inputStr) : inputStr;
                if (obj.query) return obj.query;
                if (obj.table_name) return `TABLE: ${obj.table_name}`;
                if (obj.prompt) return `PROMPT: ${obj.prompt}`;
                return JSON.stringify(obj, null, 2);
            } catch (_) {
                return inputStr;
            }
        },

        getToolBadge(toolName) {
            switch (toolName) {
                case 'export_data_report':
                    return { icon: 'fa-file-arrow-down text-purple-400', label: 'Generate & export file (PDF / Excel)' };
                case 'run_database_query':
                    return { icon: 'fa-database text-emerald-400', label: 'Run SQL database query' };
                case 'list_all_tables':
                    return { icon: 'fa-table-list text-blue-400', label: 'List all tables' };
                case 'inspect_table_columns':
                    return { icon: 'fa-table-columns text-purple-400', label: 'Inspect table columns' };
                case 'sample_table_data':
                    return { icon: 'fa-chart-simple text-amber-400', label: 'Preview sample rows' };
                case 'search_memory_schema':
                    return { icon: 'fa-brain text-pink-400', label: 'Search schema memory' };
                case 'save_table_to_memory':
                    return { icon: 'fa-floppy-disk text-indigo-400', label: 'Save table to memory' };
                case 'save_schedule_task':
                    return { icon: 'fa-clock text-cyan-400', label: 'Save scheduled task' };
                default:
                    return { icon: 'fa-terminal text-blue-400', label: toolName || 'System command' };
            }
        },

        copyCommandText(text, btn) {
            if (!text) return;
            navigator.clipboard.writeText(text).then(() => {
                const originalHTML = btn.innerHTML;
                btn.innerHTML = '<i class="fa-solid fa-check text-emerald-400 text-xs"></i> <span>Copied</span>';
                btn.classList.add('bg-emerald-950', 'text-emerald-300');
                setTimeout(() => {
                    btn.innerHTML = originalHTML;
                    btn.classList.remove('bg-emerald-950', 'text-emerald-300');
                }, 2000);
            });
        },

        sanitizeRenderedHtml(html) {
            if (!html) return '';
            try {
                const doc = new DOMParser().parseFromString(html, 'text/html');
                const forbiddenTags = new Set(['script', 'iframe', 'object', 'embed', 'base', 'meta', 'link', 'style', 'svg', 'math', 'template']);
                const trustedOnclickRe = /^window\.(orvioTriggerUIAction|orvioSubmitCustomUIAction|orvioSwitchUITab|downloadHermesTable|copyHermesTable|hermesPreviewElement|copyCodeSnippet)\([^;{}]*\)$/;
                const trustedKeydown = "if(event.key==='Enter'){event.preventDefault();window.orvioSubmitCustomUIAction(this);}";

                const walk = (node) => {
                    const children = Array.from(node.children || []);
                    for (const el of children) {
                        const tag = el.tagName ? el.tagName.toLowerCase() : '';
                        if (forbiddenTags.has(tag)) {
                            el.remove();
                            continue;
                        }
                        const attrs = Array.from(el.attributes || []);
                        for (const attr of attrs) {
                            const name = attr.name.toLowerCase();
                            const val = (attr.value || '').trim();
                            if (name.startsWith('on')) {
                                const isTrustedClick = name === 'onclick' && trustedOnclickRe.test(val);
                                const isTrustedKey = name === 'onkeydown' && tag === 'input' && val === trustedKeydown;
                                if (!isTrustedClick && !isTrustedKey) {
                                    el.removeAttribute(attr.name);
                                }
                                continue;
                            }
                            if ((name === 'href' || name === 'src' || name === 'action' || name === 'formaction' || name === 'xlink:href') &&
                                /^(javascript|vbscript|data\s*:\s*text\/html)/i.test(val.replace(/[\u0000-\u0020]+/g, ''))) {
                                el.removeAttribute(attr.name);
                            }
                        }
                        walk(el);
                    }
                };
                walk(doc.body);
                return doc.body.innerHTML;
            } catch (_) {
                return this.escapeHtml(html);
            }
        },

        renderMarkdown(md) {
            if (!md) return '';
            try {
                let processedMd = this.preprocessChartsAndWidgets(md);
                let html = marked.parse(processedMd);
                html = this.transformExportLinksToFileCards(html);
                html = this.enhanceTables(html);
                html = this.sanitizeRenderedHtml(html);
                this.scheduleChartRendering();
                return html;
            } catch (e) {
                return this.escapeHtml(md);
            }
        },

        preprocessChartsAndWidgets(md) {
            if (!md) return '';

            // 1. Match both ```chart ... ``` and `chart ... ` (triple or single backtick)
            const chartRegex = /(?:```|`)(?:chart|json:chart|chart:json)\s*([\s\S]*?)(?:```|`)/gi;
            md = md.replace(chartRegex, (match, jsonStr) => {
                const parsed = this.tryParseChartJson(jsonStr);
                if (parsed) {
                    const encoded = encodeURIComponent(JSON.stringify(parsed));
                    return `\n\n<div class="hermes-chart-placeholder my-3" data-chart="${encoded}"></div>\n\n`;
                }
                return match;
            });

            // 2. Also match JSON blocks containing chart types
            const jsonChartRegex = /(?:```|`)(?:json)?\s*(\{\s*"type"\s*:\s*"(?:bar|line|pie|doughnut)"[\s\S]*?\})\s*(?:```|`)/gi;
            md = md.replace(jsonChartRegex, (match, jsonStr) => {
                const parsed = this.tryParseChartJson(jsonStr);
                if (parsed) {
                    const encoded = encodeURIComponent(JSON.stringify(parsed));
                    return `\n\n<div class="hermes-chart-placeholder my-3" data-chart="${encoded}"></div>\n\n`;
                }
                return match;
            });

            // 3. Match Declarative Generative UI blocks (A2UI / Open-JSON-UI style: ```ui ... ```)
            const genUIRegex = /```(?:ui|json:ui|ui:json|a2ui)\s*([\s\S]*?)```/gi;
            md = md.replace(genUIRegex, (match, jsonStr) => {
                const parsed = this.tryParseGenerativeUIJson(jsonStr);
                if (parsed) {
                    const rendered = this.renderGenerativeUIComponents(parsed);
                    if (rendered) {
                        return `\n\n${rendered}\n\n`;
                    }
                }
                return match;
            });

            // 4. Match legacy interactive cards (backward compatibility)
            const interactiveRegex = /(?:```|`)(?:html:interactive|interactive)\s*([\s\S]*?)(?:```|`)/gi;
            md = md.replace(interactiveRegex, (match, htmlContent) => {
                return `\n\n<div class="hermes-interactive-card my-3.5 p-4 rounded-2xl bg-slate-50 dark:bg-[#11141c] border border-slate-200 dark:border-[#272d38] shadow-sm dark:shadow-xl text-start select-none"><div class="flex items-center gap-2 mb-3 pb-2 border-b border-slate-200 dark:border-slate-800 text-xs font-bold text-blue-500"><i class="fa-solid fa-wand-magic-sparkles"></i><span>Interactive Smart UI</span></div>${htmlContent.trim()}</div>\n\n`;
            });

            // 5. Hide unclosed streaming ```ui or ```chart blocks behind a clean loading indicator
            const unclosedGenUIRegex = /```(?:ui|json:ui|ui:json|a2ui)(?![\s\S]*```)[\s\S]*$/i;
            md = md.replace(unclosedGenUIRegex, () => {
                return `\n\n<div class="my-3 flex items-center gap-2.5 px-4 py-3 rounded-2xl border border-slate-200/80 dark:border-[#272d38] bg-slate-50/80 dark:bg-[#14171f]/80 text-xs font-medium text-slate-600 dark:text-slate-300 shadow-xs select-none"><span class="w-2 h-2 rounded-full bg-blue-500 animate-pulse shrink-0"></span><span>Preparing interactive options...</span></div>\n\n`;
            });

            const unclosedChartRegex = /```(?:chart|json:chart|chart:json|json\s*\{\s*"type"\s*:\s*"(?:bar|line|pie|doughnut)")(?![\s\S]*```)[\s\S]*$/i;
            md = md.replace(unclosedChartRegex, () => {
                return `\n\n<div class="my-3 flex items-center gap-2.5 px-4 py-3 rounded-2xl border border-slate-200/80 dark:border-[#272d38] bg-slate-50/80 dark:bg-[#14171f]/80 text-xs font-medium text-slate-600 dark:text-slate-300 shadow-xs select-none"><span class="w-2 h-2 rounded-full bg-emerald-500 animate-pulse shrink-0"></span><span>Preparing chart...</span></div>\n\n`;
            });

            return md;
        },

        escapeHtml(str) {
            if (str === null || str === undefined) return '';
            return String(str)
                .replace(/&/g, '&amp;')
                .replace(/</g, '&lt;')
                .replace(/>/g, '&gt;')
                .replace(/"/g, '&quot;')
                .replace(/'/g, '&#39;');
        },

        tryParseGenerativeUIJson(str) {
            if (!str) return null;
            let s = str.trim().replace(/^`+|`+$/g, '').trim();
            const tryParse = (txt) => {
                try {
                    const obj = JSON.parse(txt);
                    if (Array.isArray(obj)) return obj;
                    if (obj && Array.isArray(obj.components)) return obj.components;
                    if (obj && (obj.component || obj.type)) return [obj];
                } catch (_) {}
                return null;
            };
            let res = tryParse(s);
            if (res) return res;
            const cleaned = s.replace(/[\u201C\u201D]/g, '"').replace(/,\s*([\]}])/g, '$1');
            return tryParse(cleaned);
        },

        renderGenerativeUIComponents(components) {
            if (!Array.isArray(components) || components.length === 0) return '';
            const htmlParts = components.map(comp => {
                if (!comp || typeof comp !== 'object') return '';
                const kind = String(comp.component || comp.type || '').toLowerCase();
                if (kind === 'kpi_grid') return this.renderGenUIKpiGrid(comp);
                if (kind === 'action_bar') return this.renderGenUIActionBar(comp);
                if (kind === 'status_banner') return this.renderGenUIStatusBanner(comp);
                if (kind === 'tabs_card') return this.renderGenUITabsCard(comp);
                return '';
            }).filter(Boolean);
            if (htmlParts.length === 0) return '';
            return `<div class="orvio-genui-stack my-4 space-y-3.5">${htmlParts.join('')}</div>`;
        },

        renderGenUIKpiGrid(comp) {
            const items = Array.isArray(comp.items) ? comp.items : [];
            if (items.length === 0) return '';
            const colorMap = {
                blue: { badge: 'bg-blue-500/10 text-blue-600 dark:text-blue-400 border-blue-500/20', accent: 'border-r-blue-500' },
                emerald: { badge: 'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/20', accent: 'border-r-emerald-500' },
                amber: { badge: 'bg-amber-500/10 text-amber-600 dark:text-amber-400 border-amber-500/20', accent: 'border-r-amber-500' },
                rose: { badge: 'bg-rose-500/10 text-rose-600 dark:text-rose-400 border-rose-500/20', accent: 'border-r-rose-500' },
                purple: { badge: 'bg-purple-500/10 text-purple-600 dark:text-purple-400 border-purple-500/20', accent: 'border-r-purple-500' },
                slate: { badge: 'bg-slate-500/10 text-slate-600 dark:text-slate-400 border-slate-500/20', accent: 'border-r-slate-400' }
            };
            const cardsHtml = items.map(item => {
                const c = colorMap[String(item.color || 'blue').toLowerCase()] || colorMap.blue;
                const label = this.escapeHtml(item.label || '');
                const value = this.escapeHtml(item.value ?? '');
                const unit = this.escapeHtml(item.unit || '');
                const change = this.escapeHtml(item.change || '');
                const subtitle = this.escapeHtml(item.subtitle || '');
                const trend = String(item.trend || '').toLowerCase();
                let trendHtml = '';
                if (change) {
                    const trendCls = trend === 'up'
                        ? 'text-emerald-600 dark:text-emerald-400 bg-emerald-500/10'
                        : (trend === 'down' ? 'text-rose-600 dark:text-rose-400 bg-rose-500/10' : 'text-slate-600 dark:text-slate-300 bg-slate-500/10');
                    const trendIcon = trend === 'up' ? 'fa-arrow-trend-up' : (trend === 'down' ? 'fa-arrow-trend-down' : 'fa-minus');
                    trendHtml = `<span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-bold font-mono ${trendCls}"><i class="fa-solid ${trendIcon} text-[10px]"></i><span>${change}</span></span>`;
                }
                return `<div class="p-3.5 sm:p-4 rounded-2xl bg-slate-50/90 dark:bg-[#14171f] border border-slate-200/80 dark:border-[#272d38] border-r-4 ${c.accent} shadow-xs flex flex-col justify-between gap-2">` +
                    `<div class="flex items-center justify-between gap-2"><span class="text-xs font-semibold text-slate-500 dark:text-slate-400 truncate">${label}</span>${trendHtml}</div>` +
                    `<div class="flex items-baseline gap-1.5 flex-wrap"><span class="text-lg sm:text-xl font-extrabold text-slate-900 dark:text-white font-mono tracking-tight">${value}</span>${unit ? `<span class="text-xs font-medium text-slate-500 dark:text-slate-400">${unit}</span>` : ''}</div>` +
                    (subtitle ? `<div class="text-[11px] text-slate-400 dark:text-slate-500 truncate">${subtitle}</div>` : '') +
                    `</div>`;
            }).join('');
            const titleHtml = comp.title ? `<div class="text-xs font-bold text-slate-700 dark:text-slate-300 mb-2 flex items-center gap-1.5"><i class="fa-solid fa-chart-simple text-blue-500"></i><span>${this.escapeHtml(comp.title)}</span></div>` : '';
            const colsCls = items.length === 1 ? 'grid-cols-1' : (items.length === 2 ? 'grid-cols-1 sm:grid-cols-2' : 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-3');
            return `<div class="orvio-genui-kpi-block">${titleHtml}<div class="grid ${colsCls} gap-2.5 sm:gap-3">${cardsHtml}</div></div>`;
        },

        renderGenUIActionBar(comp) {
            const actions = Array.isArray(comp.actions) ? comp.actions : [];
            if (actions.length === 0) return '';
            const btnsHtml = actions.map((act, idx) => {
                const label = this.escapeHtml(act.label || 'Run');
                const payloadAttr = this.escapeHtml(encodeURIComponent(JSON.stringify({
                    type: act.type || 'prompt',
                    prompt: act.prompt || act.label || '',
                    text: act.text || ''
                })));
                return `<button type="button" onclick="window.orvioTriggerUIAction(this)" data-action="${payloadAttr}" class="w-full flex items-center justify-between gap-3 px-3.5 py-2.5 rounded-xl border text-start bg-white dark:bg-[#171a23] hover:bg-blue-50/70 dark:hover:bg-[#1f2431] hover:border-blue-400/50 dark:hover:border-blue-500/40 text-slate-800 dark:text-slate-100 border-slate-200/90 dark:border-[#2a303d] text-xs sm:text-sm font-semibold transition cursor-pointer group active:scale-[0.99]">` +
                    `<div class="flex items-center gap-2.5 min-w-0 flex-1">` +
                        `<span class="w-6 h-6 rounded-lg bg-blue-500/10 text-blue-600 dark:text-blue-400 border border-blue-500/20 flex items-center justify-center text-[11px] font-bold font-mono shrink-0">${idx + 1}</span>` +
                        `<span class="text-start leading-snug">${label}</span>` +
                    `</div>` +
                    `<i class="fa-solid fa-arrow-left text-[11px] text-slate-400 group-hover:text-blue-500 group-hover:-translate-x-0.5 transition shrink-0"></i>` +
                `</button>`;
            }).join('');
            const customIdx = actions.length + 1;
            const customRowHtml = `<div class="orvio-genui-custom-row w-full flex items-center gap-2.5 px-3.5 py-2 rounded-xl border bg-white dark:bg-[#171a23] border-slate-200/90 dark:border-[#2a303d] focus-within:border-blue-500/70 focus-within:ring-2 focus-within:ring-blue-500/15 transition">` +
                `<span class="w-6 h-6 rounded-lg bg-slate-500/10 text-slate-600 dark:text-slate-300 border border-slate-400/20 flex items-center justify-center text-[11px] font-bold font-mono shrink-0">${customIdx}</span>` +
                `<input type="text" placeholder="Other... type your custom answer or request here" onkeydown="if(event.key==='Enter'){event.preventDefault();window.orvioSubmitCustomUIAction(this);}" class="flex-1 min-w-0 bg-transparent border-0 outline-none text-xs sm:text-sm text-slate-800 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500">` +
                `<button type="button" onclick="window.orvioSubmitCustomUIAction(this)" class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-blue-600 hover:bg-blue-500 text-white text-xs font-bold transition cursor-pointer active:scale-95 shrink-0"><i class="fa-solid fa-paper-plane text-[10px]"></i><span>Send</span></button>` +
            `</div>`;
            const titleHtml = comp.title ? `<div class="text-xs font-bold text-slate-600 dark:text-slate-300 mb-2.5 flex items-center gap-1.5"><i class="fa-solid fa-list-ol text-blue-500"></i><span>${this.escapeHtml(comp.title)}</span></div>` : '';
            return `<div class="orvio-genui-actions p-3.5 rounded-2xl bg-slate-50/80 dark:bg-[#11141c] border border-slate-200/80 dark:border-[#272d38]">${titleHtml}<div class="flex flex-col gap-2">${btnsHtml}${customRowHtml}</div></div>`;
        },

        renderGenUIStatusBanner(comp) {
            const levelMap = {
                success: { wrap: 'bg-emerald-500/10 border-emerald-500/30 text-emerald-800 dark:text-emerald-200', icon: 'fa-solid fa-circle-check text-emerald-500' },
                warning: { wrap: 'bg-amber-500/10 border-amber-500/30 text-amber-800 dark:text-amber-200', icon: 'fa-solid fa-triangle-exclamation text-amber-500' },
                error: { wrap: 'bg-rose-500/10 border-rose-500/30 text-rose-800 dark:text-rose-200', icon: 'fa-solid fa-circle-exclamation text-rose-500' },
                info: { wrap: 'bg-blue-500/10 border-blue-500/30 text-blue-800 dark:text-blue-200', icon: 'fa-solid fa-circle-info text-blue-500' }
            };
            const st = levelMap[String(comp.level || 'info').toLowerCase()] || levelMap.info;
            const title = this.escapeHtml(comp.title || '');
            const message = this.escapeHtml(comp.message || '');
            if (!title && !message) return '';
            return `<div class="p-3.5 rounded-2xl border flex items-start gap-3 ${st.wrap}"><i class="${st.icon} text-base mt-0.5 flex-shrink-0"></i><div class="min-w-0 space-y-0.5">${title ? `<div class="font-bold text-xs sm:text-sm">${title}</div>` : ''}${message ? `<div class="text-xs opacity-90 leading-relaxed">${message}</div>` : ''}</div></div>`;
        },

        renderGenUITabsCard(comp) {
            const tabs = Array.isArray(comp.tabs) ? comp.tabs : [];
            if (tabs.length === 0) return '';
            const cardId = 'gtabs_' + Math.random().toString(36).substring(2, 9);
            const headersHtml = tabs.map((t, idx) => {
                const activeCls = idx === 0
                    ? 'bg-white dark:bg-[#212633] text-blue-600 dark:text-blue-400 shadow-xs font-bold'
                    : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white';
                return `<button type="button" onclick="window.orvioSwitchUITab('${cardId}', ${idx})" data-tab-btn="${idx}" class="px-3 py-1.5 rounded-lg text-xs transition cursor-pointer ${activeCls}">${this.escapeHtml(t.label || ('Tab ' + (idx + 1)))}</button>`;
            }).join('');
            const panelsHtml = tabs.map((t, idx) => {
                const rawContent = this.escapeHtml(t.content || '');
                const formatted = typeof marked !== 'undefined' ? marked.parse(rawContent).replace(/\n+/g, ' ') : rawContent;
                return `<div data-tab-panel="${idx}" class="${idx === 0 ? 'block' : 'hidden'} text-xs sm:text-sm leading-relaxed">${formatted}</div>`;
            }).join('');
            const titleHtml = comp.title ? `<span class="text-xs font-bold text-slate-800 dark:text-slate-200">${this.escapeHtml(comp.title)}</span>` : '<span></span>';
            return `<div id="${cardId}" class="rounded-2xl bg-slate-50/80 dark:bg-[#11141c] border border-slate-200 dark:border-[#272d38] overflow-hidden shadow-xs">` +
                `<div class="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5 bg-slate-100/80 dark:bg-[#161a24] border-b border-slate-200 dark:border-[#272d38]">${titleHtml}<div class="flex items-center gap-1 bg-slate-200/70 dark:bg-[#0e1118] p-1 rounded-xl">${headersHtml}</div></div>` +
                `<div class="p-4">${panelsHtml}</div></div>`;
        },

        handleGenerativeUIAction(detail) {
            if (!detail || !detail.type) return;
            const now = Date.now();
            const actionKey = `${detail.type}:${detail.prompt || detail.text || ''}`;
            if (this._lastGenUIActionKey === actionKey && (now - (this._lastGenUIActionTs || 0)) < 450) {
                return;
            }
            this._lastGenUIActionKey = actionKey;
            this._lastGenUIActionTs = now;

            if (detail.type === 'prompt' && detail.prompt) {
                if (this.isThinking) {
                    this.addToQueue(detail.prompt);
                } else {
                    this.quickAsk(detail.prompt);
                }
            } else if (detail.type === 'prefill' && detail.prompt) {
                this.chatInput = detail.prompt;
                const inp = document.getElementById('chatMainInput');
                if (inp) inp.focus();
            } else if (detail.type === 'copy' && detail.text) {
                navigator.clipboard.writeText(detail.text).catch(() => {});
            }
        },

        tryParseChartJson(str) {
            if (!str) return null;
            let s = str.trim();
            s = s.replace(/^`+|`+$/g, '').trim();
            try {
                const obj = JSON.parse(s);
                if (obj && (obj.type || obj.labels || obj.datasets)) return obj;
            } catch(e) {}

            try {
                let cleaned = s
                    .replace(/[\u201C\u201D]/g, '"')
                    .replace(/,\s*([\]}])/g, '$1');
                const obj = JSON.parse(cleaned);
                if (obj && (obj.type || obj.labels || obj.datasets)) return obj;
            } catch(e) {}
            return null;
        },

        enhanceTables(html) {
            if (!html || !html.includes('<table')) return html;
            const tableRegex = /<table[^>]*>([\s\S]*?)<\/table>/gi;
            return html.replace(tableRegex, (match, inner) => {
                const tableId = 'htbl_' + Math.random().toString(36).substring(2, 9);

                // 1. Extract header column names to determine column semantics
                const headerMatch = inner.match(/<thead[^>]*>([\s\S]*?)<\/thead>/i) || inner.match(/<tr[^>]*>([\s\S]*?)<\/tr>/i);
                const colHeaders = [];
                if (headerMatch) {
                    const thRegex = /<th[^>]*>([\s\S]*?)<\/th>/gi;
                    let thMatch;
                    while ((thMatch = thRegex.exec(headerMatch[1])) !== null) {
                        colHeaders.push(thMatch[1].replace(/<[^>]*>/g, '').trim().toLowerCase());
                    }
                }

                // Identifier columns: Transfer numbers, General/System IDs, Phone, Voucher, Year, Dates
                // MUST NEVER have thousands commas, and must never wrap words onto multiple lines!
                const isIdentifierCol = (headerText) => {
                    if (!headerText) return false;
                    const idKeywords = [
                        'رقم', 'معرف', 'كود', 'رمز', 'تاريخ', 'سنة', 'عام', 'هاتف', 'جوال', 'تلفون',
                        'حساب', 'سند', 'قيد', 'فاتورة', 'مرجع', 'تسلسل',
                        'id', 'code', 'no', 'number', 'num', 'ref', 'phone', 'account', 'year', 'date', 'serial'
                    ];
                    return idKeywords.some(kw => headerText.includes(kw));
                };

                // Monetary / Quantitative columns: ONLY these get commas
                const isMonetaryCol = (headerText) => {
                    if (!headerText) return false;
                    const moneyKeywords = [
                        'مبلغ', 'رصيد', 'مدين', 'دائن', 'إجمالي', 'صافي', 'قيمة', 'سعر', 'تكلفة', 'فارق',
                        'عمولة', 'خصم', 'فائدة', 'ربح', 'خسارة', 'كمية',
                        'amount', 'balance', 'debit', 'credit', 'total', 'price', 'cost', 'sum', 'fee', 'qty', 'rate'
                    ];
                    return moneyKeywords.some(kw => headerText.includes(kw));
                };

                // Description / Statement / Notes columns (Never compress into vertical letter strips!)
                const isDescCol = (headerText) => {
                    if (!headerText) return false;
                    const descKeywords = [
                        'بيان', 'ملاحظ', 'وصف', 'تفاصيل', 'عنوان', 'سبب', 'شرح', 'ملاحظات',
                        'desc', 'note', 'detail', 'address', 'remark', 'memo', 'statement', 'narration'
                    ];
                    return descKeywords.some(kw => headerText.includes(kw));
                };

                // Entity / Name columns (Account name, client, branch, user, etc.)
                const isNameCol = (headerText) => {
                    if (!headerText) return false;
                    const nameKeywords = [
                        'اسم', 'عميل', 'مورد', 'موظف', 'فرع', 'مستخدم', 'مستفيد', 'طرف', 'جهة',
                        'name', 'client', 'customer', 'user', 'branch', 'vendor', 'party'
                    ];
                    return nameKeywords.some(kw => headerText.includes(kw));
                };

                // Status Badge Mapping across any domain
                const statusMap = {
                    'متوفر': 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/25',
                    'نشط': 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/25',
                    'ناجح': 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/25',
                    'مسدد': 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/25',
                    'مدفوع': 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-400 border-emerald-500/25',
                    'معلق': 'bg-amber-500/15 text-amber-600 dark:text-amber-400 border-amber-500/25',
                    'منتهي': 'bg-rose-500/15 text-rose-600 dark:text-rose-400 border-rose-500/25',
                    'ملغي': 'bg-rose-500/15 text-rose-600 dark:text-rose-400 border-rose-500/25',
                    'حرج': 'bg-rose-500/15 text-rose-600 dark:text-rose-400 border-rose-500/25',
                    'موقوف': 'bg-slate-500/15 text-slate-600 dark:text-slate-400 border-slate-500/25'
                };

                // 2. Enhance row by row and cell by cell matching column index
                const enhancedInner = inner.replace(/<tr[^>]*>([\s\S]*?)<\/tr>/gi, (trMatch, trContent) => {
                    // Header row formatting
                    if (trMatch.includes('<th')) {
                        return trMatch.replace(/<th([^>]*)>([\s\S]*?)<\/th>/gi, (m, attrs, text) => {
                            return `<th ${attrs} class="px-3.5 py-3 text-start text-xs font-bold text-slate-700 dark:text-slate-200 border-b border-slate-200 dark:border-[#272d38] whitespace-nowrap bg-slate-50/80 dark:bg-[#161b24] select-none">${text}</th>`;
                        });
                    }

                    let colIndex = 0;
                    const enhancedCells = trContent.replace(/<td([^>]*)>([\s\S]*?)<\/td>/gi, (tdMatch, tdAttrs, tdContent) => {
                        const hName = colHeaders[colIndex] || '';
                        colIndex++;

                        let cleanText = tdContent.replace(/<[^>]*>/g, '').trim();

                        // A. Check for Status Badges
                        if (statusMap[cleanText]) {
                            return `<td class="px-3 py-2.5 text-center border-b border-slate-200/60 dark:border-[#272d38] whitespace-nowrap min-w-[90px]"><span class="inline-flex items-center px-2 py-0.5 rounded-md text-xs font-semibold border ${statusMap[cleanText]}">${cleanText}</span></td>`;
                        }

                        // B. Identifier columns (account ID, entry ID, phone, date, code, year):
                        // NEVER put commas! If it has commas from markdown, strip them! Prevent wrapping!
                        if (isIdentifierCol(hName)) {
                            let rawClean = cleanText.replace(/,/g, '');
                            return `<td class="px-3.5 py-2.5 text-center font-mono font-medium text-slate-800 dark:text-slate-100 border-b border-slate-200/60 dark:border-[#272d38] whitespace-nowrap min-w-[100px]" dir="ltr">${rawClean}</td>`;
                        }

                        // C. Monetary or Amount columns:
                        if (isMonetaryCol(hName)) {
                            let numStr = cleanText.replace(/,/g, '');
                            if (/^-?\d+(\.\d+)?$/.test(numStr)) {
                                let num = parseFloat(numStr);
                                let formatted = num.toLocaleString('en-US', { maximumFractionDigits: 2 });
                                return `<td class="px-3.5 py-2.5 text-left font-mono font-bold text-emerald-600 dark:text-emerald-400 border-b border-slate-200/60 dark:border-[#272d38] whitespace-nowrap min-w-[110px]" dir="ltr">${formatted}</td>`;
                            }
                        }

                        // D. General numbers with decimals (e.g. percentages, rates, averages):
                        let numCheck = cleanText.replace(/,/g, '');
                        if (/^-?\d+\.\d+$/.test(numCheck)) {
                            let num = parseFloat(numCheck);
                            let formatted = num.toLocaleString('en-US', { maximumFractionDigits: 2 });
                            return `<td class="px-3.5 py-2.5 text-left font-mono font-medium text-slate-800 dark:text-slate-100 border-b border-slate-200/60 dark:border-[#272d38] whitespace-nowrap min-w-[100px]" dir="ltr">${formatted}</td>`;
                        }

                        // E. Description / Statement / Notes (Never compressed into vertical letter strip):
                        if (isDescCol(hName)) {
                            return `<td class="px-4 py-2.5 text-start border-b border-slate-200/60 dark:border-[#272d38] min-w-[260px] max-w-md whitespace-normal break-words leading-relaxed text-slate-700 dark:text-slate-200">${tdContent}</td>`;
                        }

                        // F. Entity Names (Account name, client, employee, branch):
                        if (isNameCol(hName)) {
                            return `<td class="px-3.5 py-2.5 text-start font-medium text-slate-800 dark:text-slate-100 border-b border-slate-200/60 dark:border-[#272d38] whitespace-nowrap min-w-[180px]">${tdContent}</td>`;
                        }

                        return `<td class="px-3.5 py-2.5 text-start border-b border-slate-200/60 dark:border-[#272d38] whitespace-nowrap min-w-[110px] text-slate-700 dark:text-slate-200">${tdContent}</td>`;
                    });

                    return `<tr class="hover:bg-slate-50/80 dark:hover:bg-white/[0.02] transition-colors">${enhancedCells}</tr>`;
                });

                return `
                <div class="my-3.5 rounded-2xl overflow-hidden border border-slate-200 dark:border-[#272d38] bg-white dark:bg-[#11141c] shadow-sm dark:shadow-xl text-start">
                    <div class="px-3.5 py-2 bg-slate-50 dark:bg-[#161b24] border-b border-slate-200 dark:border-[#272d38] flex items-center justify-between gap-2 select-none">
                        <div class="flex items-center gap-2 text-xs font-bold text-slate-700 dark:text-slate-200">
                            <i class="fa-solid fa-table-cells text-blue-500"></i>
                            <span>Data Table</span>
                        </div>
                        <div class="flex items-center gap-1.5">
                            <!-- Export Excel button -->
                            <button type="button" 
                                    data-download-table="${tableId}"
                                    onclick="window.downloadHermesTable('${tableId}')"
                                    class="w-7 h-7 sm:w-8 sm:h-8 rounded-lg bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 text-slate-600 dark:text-slate-300 hover:text-emerald-600 dark:hover:text-emerald-400 border border-slate-200 dark:border-slate-700 flex items-center justify-center transition cursor-pointer shadow-xs"
                                    title="Download as Excel">
                                <i class="fa-solid fa-file-arrow-down text-xs sm:text-sm"></i>
                            </button>
                            <!-- Copy table button -->
                            <button type="button" 
                                    data-copy-table="${tableId}"
                                    onclick="window.copyHermesTable('${tableId}')"
                                    class="w-7 h-7 sm:w-8 sm:h-8 rounded-lg bg-white dark:bg-slate-800 hover:bg-slate-100 dark:hover:bg-slate-700 text-slate-600 dark:text-slate-300 hover:text-blue-600 dark:hover:text-blue-400 border border-slate-200 dark:border-slate-700 flex items-center justify-center transition cursor-pointer shadow-xs"
                                    title="Copy table for Excel">
                                <i class="fa-regular fa-copy text-xs sm:text-sm"></i>
                            </button>
                        </div>
                    </div>
                    <div class="overflow-x-auto w-full custom-scrollbar">
                        <table id="${tableId}" class="hermes-data-table min-w-full text-sm border-collapse select-text">${enhancedInner}</table>
                    </div>
                </div>
                `;
            });
        },

        scheduleChartRendering() {
            clearTimeout(this._chartRenderTimeout);
            this._chartRenderTimeout = setTimeout(() => {
                this.renderPendingCharts();
            }, 120);
        },

        renderPendingCharts() {
            if (typeof Chart === 'undefined') return;
            const isDark = document.documentElement.classList.contains('dark') || this.isDark;
            const textColor = isDark ? '#e2e8f0' : '#334155';
            const gridColor = isDark ? 'rgba(255, 255, 255, 0.08)' : 'rgba(0, 0, 0, 0.06)';

            const modernPalette = [
                '#3b82f6', '#10b981', '#f59e0b', '#ec4899', '#8b5cf6', 
                '#06b6d4', '#14b8a6', '#f97316', '#6366f1', '#84cc16'
            ];

            const placeholders = document.querySelectorAll('.hermes-chart-placeholder');
            placeholders.forEach((el) => {
                const rawJson = decodeURIComponent(el.getAttribute('data-chart') || '{}');
                let cfg;
                try {
                    cfg = JSON.parse(rawJson);
                } catch (e) {
                    return;
                }

                const card = document.createElement('div');
                card.className = 'my-4 p-4 rounded-2xl bg-white dark:bg-[#11141c] border border-slate-200 dark:border-[#272d38] shadow-sm dark:shadow-xl select-none text-start';
                card.dir = 'rtl';

                const chartType = (cfg.type || 'bar').toLowerCase();
                const chartTitle = cfg.title || 'Chart Overview';
                const typeLabels = {
                    'bar': 'Bar Chart',
                    'line': 'Line Chart',
                    'pie': 'Pie Chart',
                    'doughnut': 'Doughnut Chart'
                };
                const typeName = typeLabels[chartType] || 'Chart';

                card.innerHTML = `
                    <div class="flex items-center justify-between gap-3 mb-3 pb-2.5 border-b border-slate-200 dark:border-[#272d38]">
                        <div class="flex items-center gap-2">
                            <span class="w-2.5 h-2.5 rounded-full bg-blue-500"></span>
                            <span class="font-bold text-sm sm:text-base text-slate-800 dark:text-white">${chartTitle}</span>
                        </div>
                        <span class="px-2.5 py-0.5 rounded-md text-[8.8px] font-bold bg-blue-500/10 text-blue-600 dark:text-blue-400 border border-blue-500/20">${typeName}</span>
                    </div>
                    <div class="relative w-full h-[280px] sm:h-[340px] flex items-center justify-center">
                        <canvas></canvas>
                    </div>
                `;

                const canvas = card.querySelector('canvas');
                el.parentNode.replaceChild(card, el);

                const isPieLike = chartType === 'pie' || chartType === 'doughnut';
                const datasets = (cfg.datasets || []).map((ds, idx) => {
                    const count = (cfg.labels || []).length;
                    return {
                        label: ds.label || 'Data',
                        data: ds.data || [],
                        backgroundColor: isPieLike 
                            ? modernPalette.slice(0, count) 
                            : (ds.backgroundColor || modernPalette[idx % modernPalette.length] + 'cc'),
                        borderColor: isPieLike ? (isDark ? '#11141c' : '#ffffff') : (ds.borderColor || modernPalette[idx % modernPalette.length]),
                        borderWidth: isPieLike ? 2 : 1.5,
                        borderRadius: chartType === 'bar' ? 6 : 0,
                        tension: chartType === 'line' ? 0.35 : 0,
                        fill: chartType === 'line' ? 'origin' : false
                    };
                });

                new Chart(canvas, {
                    type: chartType,
                    data: {
                        labels: cfg.labels || [],
                        datasets: datasets
                    },
                    options: {
                        responsive: true,
                        maintainAspectRatio: false,
                        plugins: {
                            legend: {
                                display: isPieLike || datasets.length > 1,
                                position: 'top',
                                rtl: true,
                                labels: {
                                    color: textColor,
                                    font: { family: 'IBM Plex Sans Arabic', size: 12 }
                                }
                            },
                            tooltip: {
                                rtl: true,
                                bodyFont: { family: 'IBM Plex Sans Arabic' },
                                titleFont: { family: 'IBM Plex Sans Arabic', weight: 'bold' },
                                callbacks: {
                                    label: function(context) {
                                        let label = context.dataset.label || '';
                                        if (label) label += ': ';
                                        if (context.parsed.y !== null && context.parsed.y !== undefined) {
                                            label += Number(context.parsed.y).toLocaleString('en-US');
                                        } else if (context.parsed !== null && context.parsed !== undefined) {
                                            label += Number(context.parsed).toLocaleString('en-US');
                                        }
                                        return label;
                                    }
                                }
                            }
                        },
                        scales: isPieLike ? {} : {
                            x: {
                                grid: { color: gridColor },
                                ticks: { color: textColor, font: { family: 'IBM Plex Sans Arabic', size: 11 } }
                            },
                            y: {
                                grid: { color: gridColor },
                                ticks: {
                                    color: textColor,
                                    font: { family: 'IBM Plex Sans Arabic', size: 11 },
                                    callback: function(val) {
                                        return Number(val).toLocaleString('en-US');
                                    }
                                }
                            }
                        }
                    }
                });
            });
        },
        transformExportLinksToFileCards(html) {
            if (!html || !html.includes('/api/exports/download/')) return html;

            const regex = /<a\s+href="(\/api\/exports\/download\/([^"]+\.(pdf|xlsx|xls|csv)))"[^>]*>([\s\S]*?)<\/a>/gi;
            return html.replace(regex, (match, url, filename, ext, linkText) => {
                ext = (ext || 'pdf').toLowerCase();
                const isPdf = ext === 'pdf';
                
                let title = linkText.replace(/<[^>]+>/g, '').trim();
                title = title.replace(/^[📄📊📥📎\s]+/, '').trim();
                if (!title || title.includes('/api/exports/download/')) {
                    title = isPdf ? 'Account Statement (PDF)' : 'Data Spreadsheet (Excel)';
                }
                
                const metaBadge = isPdf ? 'PDF' : 'EXCEL';
                const iconClass = isPdf ? 'fa-file-pdf' : 'fa-file-excel';
                const iconColor = isPdf ? 'text-rose-500' : 'text-emerald-500';
                const iconBg = isPdf 
                    ? 'bg-rose-50 dark:bg-rose-500/10 border-rose-200 dark:border-rose-500/20' 
                    : 'bg-emerald-50 dark:bg-emerald-500/10 border-emerald-200 dark:border-emerald-500/20';
                const badgeStyle = isPdf 
                    ? 'bg-rose-100 text-rose-700 dark:bg-rose-500/20 dark:text-rose-300' 
                    : 'bg-emerald-100 text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-300';
                const downloadBtnStyle = isPdf 
                    ? 'bg-rose-600 hover:bg-rose-700 dark:bg-rose-600 dark:hover:bg-rose-500 text-white' 
                    : 'bg-emerald-600 hover:bg-emerald-700 dark:bg-emerald-600 dark:hover:bg-emerald-500 text-white';

                const safeTitleAttr = title.replace(/"/g, '&quot;');
                const safeTitleJs = title.replace(/'/g, "\\'");

                return `
                <div class="my-3.5 p-3.5 sm:p-4 bg-slate-50 dark:bg-[#11141c] border border-slate-200 dark:border-[#272d38] rounded-2xl shadow-sm dark:shadow-xl flex items-center justify-between gap-3 sm:gap-4 max-w-xl text-start transition-all hover:border-slate-300 dark:hover:border-slate-700 select-none">
                    <div class="flex items-center gap-3 min-w-0">
                        <div class="w-11 h-11 rounded-xl flex items-center justify-center flex-shrink-0 border ${iconBg} ${iconColor}">
                            <i class="fa-solid ${iconClass} text-2xl"></i>
                        </div>
                        <div class="min-w-0 flex-1">
                            <div class="font-bold text-sm sm:text-[12px] text-slate-800 dark:text-white truncate" title="${safeTitleAttr}">
                                ${title}
                            </div>
                            <div class="flex items-center gap-2 text-xs text-slate-500 dark:text-slate-400 mt-0.5 font-mono">
                                <span class="px-1.5 py-0.5 rounded text-[8px] font-bold ${badgeStyle}">${metaBadge}</span>
                                <span>•</span>
                                <span class="text-slate-500 dark:text-slate-400 text-[8.8px]">Official Verified Document</span>
                            </div>
                        </div>
                    </div>

                    <div class="flex items-center gap-1 text-slate-400 dark:text-slate-400 flex-shrink-0 select-none">
                        <button type="button" 
                                data-preview-url="${url}"
                                data-preview-ext="${ext}"
                                data-preview-title="${safeTitleAttr}"
                                onclick="window.hermesPreviewElement(this)"
                                class="p-1.5 rounded-lg hover:bg-slate-100 dark:hover:bg-[#1a1a1a] text-slate-400 hover:text-black dark:hover:text-white transition cursor-pointer flex items-center justify-center w-8 h-8 border-0 bg-transparent"
                                style="background: transparent !important; border: none !important; box-shadow: none !important; outline: none !important;"
                                title="Preview Document">
                            <i class="fa-solid fa-eye text-sm"></i>
                        </button>
                        <a href="${url}" 
                           download="${filename}"
                           class="p-1.5 rounded-lg hover:bg-slate-100 dark:hover:bg-[#1a1a1a] text-slate-400 hover:text-black dark:hover:text-white transition cursor-pointer flex items-center justify-center w-8 h-8 border-0 bg-transparent"
                           style="background: transparent !important; border: none !important; box-shadow: none !important; outline: none !important;"
                           title="Download File">
                            <i class="fa-solid fa-download text-sm"></i>
                        </a>
                    </div>
                </div>
                `;
            });
        },

        // File Preview & Annotation Methods
        openFilePreview(detail) {
            window.hermesAppInstance = this;
            if (!detail) return;
            this.previewFileURL = detail.url || '';
            this.previewFileFormat = (detail.format || 'pdf').toLowerCase();
            this.previewFileTitle = detail.title || 'File Preview';
            this.previewModalOpen = true;
            this.previewDrawingMode = false;
            this.previewTool = 'pen';
            this.previewPenColor = '#ef4444';
            this.previewPenSize = 3;
            this.previewHasDrawing = false;
            const modalEl = document.getElementById('hermesFilePreviewModal');
            if (modalEl) {
                modalEl.style.display = 'flex';
            }
            setTimeout(() => {
                if (typeof this.initAnnotationCanvas === 'function') {
                    this.initAnnotationCanvas();
                }
            }, 100);
        },
        closeFilePreview() {
            this.previewModalOpen = false;
            this.previewDrawingMode = false;
            const modalEl = document.getElementById('hermesFilePreviewModal');
            if (modalEl) {
                modalEl.style.display = 'none';
            }
        },
        toggleDrawingMode() {
            this.previewDrawingMode = !this.previewDrawingMode;
            if (this.previewDrawingMode) {
                this.$nextTick(() => {
                    this.resizeAnnotationCanvas();
                });
            }
        },
        setPenColor(color) {
            this.previewPenColor = color;
            this.previewTool = 'pen';
        },
        setPenSize(size) {
            this.previewPenSize = size;
        },
        setTool(tool) {
            this.previewTool = tool;
        },
        initAnnotationCanvas() {
            const canvas = document.getElementById('hermesAnnotationCanvas');
            if (!canvas) return;
            this.resizeAnnotationCanvas();
            if (canvas._hasListeners) return;
            canvas._hasListeners = true;

            let isDrawing = false;
            let lastX = 0;
            let lastY = 0;

            const getPos = (e) => {
                const rect = canvas.getBoundingClientRect();
                const clientX = e.touches ? e.touches[0].clientX : e.clientX;
                const clientY = e.touches ? e.touches[0].clientY : e.clientY;
                return {
                    x: clientX - rect.left,
                    y: clientY - rect.top
                };
            };

            const startDrawing = (e) => {
                if (!this.previewDrawingMode) return;
                e.preventDefault();
                isDrawing = true;
                const pos = getPos(e);
                lastX = pos.x;
                lastY = pos.y;
            };

            const draw = (e) => {
                if (!isDrawing || !this.previewDrawingMode) return;
                e.preventDefault();
                const ctx = canvas.getContext('2d');
                const pos = getPos(e);

                ctx.beginPath();
                ctx.moveTo(lastX, lastY);
                ctx.lineTo(pos.x, pos.y);
                ctx.lineCap = 'round';
                ctx.lineJoin = 'round';

                if (this.previewTool === 'eraser') {
                    ctx.globalCompositeOperation = 'destination-out';
                    ctx.lineWidth = this.previewPenSize * 6;
                } else {
                    ctx.globalCompositeOperation = 'source-over';
                    ctx.strokeStyle = this.previewPenColor;
                    ctx.lineWidth = this.previewPenSize;
                }

                ctx.stroke();
                lastX = pos.x;
                lastY = pos.y;
                this.previewHasDrawing = true;
            };

            const stopDrawing = () => {
                isDrawing = false;
            };

            canvas.addEventListener('mousedown', startDrawing);
            canvas.addEventListener('mousemove', draw);
            window.addEventListener('mouseup', stopDrawing);

            canvas.addEventListener('touchstart', startDrawing, { passive: false });
            canvas.addEventListener('touchmove', draw, { passive: false });
            window.addEventListener('touchend', stopDrawing);

            window.addEventListener('resize', () => {
                if (this.previewModalOpen) {
                    this.resizeAnnotationCanvas();
                }
            });
        },
        resizeAnnotationCanvas() {
            const canvas = document.getElementById('hermesAnnotationCanvas');
            if (!canvas) return;
            const parent = canvas.parentElement;
            if (!parent) return;

            const rect = parent.getBoundingClientRect();
            if (rect.width === 0 || rect.height === 0) return;

            if (canvas.width !== Math.round(rect.width) || canvas.height !== Math.round(rect.height)) {
                let temp = null;
                if (canvas.width > 0 && canvas.height > 0) {
                    temp = document.createElement('canvas');
                    temp.width = canvas.width;
                    temp.height = canvas.height;
                    const tCtx = temp.getContext('2d');
                    tCtx.drawImage(canvas, 0, 0);
                }

                canvas.width = Math.round(rect.width);
                canvas.height = Math.round(rect.height);

                if (temp) {
                    const ctx = canvas.getContext('2d');
                    ctx.drawImage(temp, 0, 0);
                }
            }
        },
        clearDrawingCanvas() {
            const canvas = document.getElementById('hermesAnnotationCanvas');
            if (!canvas) return;
            const ctx = canvas.getContext('2d');
            ctx.clearRect(0, 0, canvas.width, canvas.height);
            this.previewHasDrawing = false;
        },
        downloadAnnotation() {
            const canvas = document.getElementById('hermesAnnotationCanvas');
            if (!canvas) return;
            const link = document.createElement('a');
            link.download = (this.previewFileTitle || 'document') + '_annotated.png';
            link.href = canvas.toDataURL('image/png');
            link.click();
        },

        // Read-only security confirmation methods
        toggleReadOnlyMode() {
            if (!this.isAdmin()) {
                this.uiAlert('Changing Query Guard mode is disabled in Demo Mode.');
                return;
            }
            if (this.dbForm.read_only) {
                this.readOnlyWarningAcknowledged = false;
                this.readOnlyWarningModalOpen = true;
            } else {
                this.dbForm.read_only = true;
            }
        },
        confirmDisableReadOnly() {
            if (!this.readOnlyWarningAcknowledged) return;
            this.dbForm.read_only = false;
            this.readOnlyWarningModalOpen = false;
            this.readOnlyWarningAcknowledged = false;
        },
        cancelDisableReadOnly() {
            this.readOnlyWarningModalOpen = false;
            this.readOnlyWarningAcknowledged = false;
        },

        // Database methods
        selectDBType(type) {
            if (!this.isAdmin()) return;
            this.dbForm.type = type;
            switch (type) {
                case 'mysql':
                    this.dbForm.host = 'localhost';
                    this.dbForm.port = 3306;
                    this.dbForm.user = 'root';
                    this.dbForm.database = 'company_db';
                    this.dbForm.file_path = '';
                    break;
                case 'postgres':
                    this.dbForm.host = 'localhost';
                    this.dbForm.port = 5432;
                    this.dbForm.user = 'postgres';
                    this.dbForm.database = 'postgres';
                    this.dbForm.file_path = '';
                    break;
                case 'sqlserver':
                    this.dbForm.host = 'localhost';
                    this.dbForm.port = 1433;
                    this.dbForm.user = 'sa';
                    this.dbForm.database = 'master';
                    this.dbForm.file_path = '';
                    break;
                case 'oracle':
                    this.dbForm.host = 'localhost';
                    this.dbForm.port = 1521;
                    this.dbForm.user = 'system';
                    this.dbForm.database = 'XE';
                    this.dbForm.file_path = '';
                    break;
                case 'sqlite':
                    this.dbForm.file_path = 'company_data.db';
                    this.dbForm.database = 'company_data.db';
                    this.dbForm.host = '';
                    this.dbForm.port = 0;
                    this.dbForm.user = '';
                    this.dbForm.password = '';
                    break;
            }
        },

        async loadDBConfig() {
            try {
                const res = await fetch('/api/config/db');
                if (res.ok) {
                    const data = await res.json();
                    if (data.type) {
                        this.dbForm = Object.assign(this.dbForm, data);
                    }
                }
            } catch (e) {
                console.error(e);
            }
        },

        async testDBConnection() {
            if (!this.isAdmin()) {
                this.dbSuccess = false;
                this.dbMessage = 'Connection testing is disabled in Demo Mode.';
                return;
            }
            this.testingDB = true;
            this.dbMessage = '';
            try {
                const res = await fetch('/api/config/db/test', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(this.dbForm)
                });
                const data = await res.json();
                this.dbSuccess = res.ok;
                this.dbMessage = data.message || data.error;
            } catch (e) {
                this.dbSuccess = false;
                this.dbMessage = 'Connection error: ' + e.message;
            } finally {
                this.testingDB = false;
            }
        },

        async saveDBConfig() {
            if (!this.isAdmin()) {
                this.dbSuccess = false;
                this.dbMessage = 'Saving settings is disabled in Demo Mode.';
                return;
            }
            this.savingDB = true;
            this.dbMessage = '';
            try {
                const res = await fetch('/api/config/db', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(this.dbForm)
                });
                const data = await res.json();
                this.dbSuccess = res.ok;
                this.dbMessage = data.message || data.error;
                if (res.ok) {
                    await this.fetchStatus();
                    await this.loadSuggestedPrompts(true);
                    if (data.analyzing) {
                        this.analysisStatus = {
                            state: 'running',
                            total_tables: 0,
                            analyzed_tables: 0,
                            current_table: '',
                            progress: 5,
                            message: 'Automatically discovering and analyzing database tables...',
                            error: ''
                        };
                        this.pollAnalysisStatus();
                    } else {
                        await this.loadSchemaMemory();
                    }
                }
            } catch (e) {
                this.dbSuccess = false;
                this.dbMessage = 'Save error: ' + e.message;
            } finally {
                this.savingDB = false;
            }
        },

        // AI methods
        selectAIProvider(provider) {
            if (!this.isAdmin()) return;
            const prevProvider = this.aiForm.provider;
            this.aiForm.provider = provider;
            if (prevProvider === 'gemini' && provider !== 'gemini' && !this.aiForm.gemini_api_key && this.aiForm.api_key) {
                this.aiForm.gemini_api_key = this.aiForm.api_key;
            }
            if (prevProvider !== provider && typeof this.aiForm.api_key === 'string' && (this.aiForm.api_key.includes('...') || this.aiForm.api_key.includes('***'))) {
                this.aiForm.api_key = '';
            }
            switch (provider) {
                case 'gemini':
                    this.aiForm.base_url = 'https://generativelanguage.googleapis.com/v1beta/openai';
                    this.aiForm.model = 'gemini-3.5-flash-lite';
                    this.aiForm.complex_model = 'gemini-3.5-flash';
                    break;
                case 'openai':
                    this.aiForm.base_url = 'https://api.openai.com/v1';
                    this.aiForm.model = 'gpt-4o-mini';
                    this.aiForm.complex_model = 'gpt-4o';
                    break;
                case 'deepseek':
                    this.aiForm.base_url = 'https://api.deepseek.com/v1';
                    this.aiForm.model = 'deepseek-chat';
                    this.aiForm.complex_model = 'deepseek-reasoner';
                    break;
                case 'ollama':
                    this.aiForm.base_url = 'http://localhost:11434/v1';
                    this.aiForm.model = 'qwen2.5:14b';
                    this.aiForm.complex_model = '';
                    break;
                case 'custom':
                    if (
                        !this.aiForm.base_url ||
                        this.aiForm.base_url.includes('generativelanguage.googleapis.com') ||
                        this.aiForm.base_url.includes('api.openai.com') ||
                        this.aiForm.base_url.includes('api.deepseek.com')
                    ) {
                        this.aiForm.base_url = '';
                    }
                    this.aiForm.complex_model = '';
                    break;
            }
        },

        async loadAIConfig() {
            try {
                const res = await fetch('/api/config/ai');
                if (res.ok) {
                    const data = await res.json();
                    if (data.provider) {
                        this.aiForm = Object.assign(this.aiForm, data);
                        this.aiForm.gemini_api_key = data.gemini_api_key || '';
                        this.aiForm.company_name = data.company_name || '';
                        this.aiForm.assistant_name = data.assistant_name || 'Orvio AI';
                        this.aiForm.assistant_role = data.assistant_role || '';
                    }
                }
            } catch (e) {
                console.error(e);
            }
        },

        async testAIConnection() {
            if (!this.isAdmin()) {
                this.aiSuccess = false;
                this.aiMessage = 'Model testing is disabled in Demo Mode.';
                return;
            }
            this.testingAI = true;
            this.aiMessage = '';
            try {
                const res = await fetch('/api/config/ai/test', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(this.aiForm)
                });
                const data = await res.json();
                this.aiSuccess = res.ok;
                this.aiMessage = data.message || data.error;
            } catch (e) {
                this.aiSuccess = false;
                this.aiMessage = 'Connection failed: ' + e.message;
            } finally {
                this.testingAI = false;
            }
        },

        async testDecisionConnection() {
            if (!this.isAdmin()) {
                this.decisionSuccess = false;
                this.decisionMessage = 'Model testing is disabled in Demo Mode.';
                return;
            }
            this.testingDecision = true;
            this.decisionMessage = '';
            try {
                const res = await fetch('/api/config/decision/test', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(this.aiForm)
                });
                const data = await res.json().catch(() => ({}));
                this.decisionSuccess = res.ok;
                this.decisionMessage = data.message || data.error || 'Test failed';
            } catch (e) {
                this.decisionSuccess = false;
                this.decisionMessage = 'Connection failed: ' + e.message;
            } finally {
                this.testingDecision = false;
            }
        },

        async saveAIConfig() {
            if (!this.isAdmin()) {
                this.aiSuccess = false;
                this.aiMessage = 'Saving settings is disabled in Demo Mode.';
                return;
            }
            this.savingAI = true;
            this.aiMessage = '';
            try {
                const res = await fetch('/api/config/ai', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(this.aiForm)
                });
                const data = await res.json();
                this.aiSuccess = res.ok;
                this.aiMessage = data.message || data.error;
                if (res.ok) {
                    await this.fetchStatus();
                }
            } catch (e) {
                this.aiSuccess = false;
                this.aiMessage = 'Save failed: ' + e.message;
            } finally {
                this.savingAI = false;
            }
        },

        // Live Voice (Gemini Live) Config & Conversation Methods
        async loadVoiceConfig() {
            try {
                const res = await fetch('/api/config/voice');
                if (res.ok) {
                    const data = await res.json();
                    this.voiceForm = Object.assign(this.voiceForm, data);
                }
            } catch (e) {
                console.error(e);
            }
        },

        async testVoiceConnection() {
            if (!this.isAdmin()) {
                this.voiceSuccess = false;
                this.voiceMessage = 'Live voice test is disabled in Demo Mode.';
                return;
            }
            this.testingVoice = true;
            this.voiceMessage = '';
            try {
                const res = await fetch('/api/config/voice/test', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(this.voiceForm)
                });
                const data = await res.json().catch(() => ({}));
                this.voiceSuccess = res.ok;
                this.voiceMessage = data.message || data.error || 'Could not verify connection';
            } catch (e) {
                this.voiceSuccess = false;
                this.voiceMessage = 'Connection failed: ' + e.message;
            } finally {
                this.testingVoice = false;
            }
        },

        async saveVoiceConfig() {
            if (!this.isAdmin()) {
                this.voiceSuccess = false;
                this.voiceMessage = 'Saving live voice settings is disabled in Demo Mode.';
                return;
            }
            this.savingVoice = true;
            this.voiceMessage = '';
            try {
                const res = await fetch('/api/config/voice', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(this.voiceForm)
                });
                const data = await res.json().catch(() => ({}));
                this.voiceSuccess = res.ok;
                this.voiceMessage = data.message || data.error;
                if (res.ok) {
                    if (typeof data.has_key === 'boolean') {
                        this.voiceForm.has_key = data.has_key;
                    }
                    await this.fetchStatus();
                }
            } catch (e) {
                this.voiceSuccess = false;
                this.voiceMessage = 'Save failed: ' + e.message;
            } finally {
                this.savingVoice = false;
            }
        },

        async startVoiceCall() {
            if (this.voiceCallOpen) {
                this.voiceCallMinimized = false;
                return;
            }
            const configured = !!(this.voiceStatus?.enabled || (this.voiceForm.enabled && (this.voiceForm.has_key || (this.voiceForm.use_main_api_key && this.status?.ai?.has_key))));
            if (!configured) {
                if (this.isAdmin()) {
                    const goSettings = await this.uiConfirm('Live voice is not enabled yet. Would you like to open Live Voice settings to enable it now?');
                    if (goSettings) {
                        this.settingsOpen = true;
                        this.settingsTab = 'voice';
                    }
                } else {
                    await this.uiAlert('Live voice conversation is currently disabled by the administrator.');
                }
                return;
            }
            if (typeof window.OrvioVoiceLiveClient !== 'function') {
                await this.uiAlert('Could not load the live voice engine. Please refresh the page.');
                return;
            }

            this.tab = 'chat';
            if (!this.sessionID) {
                const uid = this.currentUser ? this.currentUser.id : 1;
                this.sessionID = 'web:u' + uid + ':chat_' + Date.now();
            }

            this._voiceUserEnded = false;
            this.voiceCallOpen = true;
            this.voiceCallMinimized = true;
            this.voiceCallState = 'connecting';
            this.voiceMuted = false;
            this.voiceAudioLevel = 0;
            this.voiceAudioBars = [0.22, 0.35, 0.5, 0.7, 0.85, 0.7, 0.5, 0.35, 0.22];
            this.voiceUserCaption = '';
            this.voiceAssistantCaption = '';
            this.voiceToolTitle = '';
            this.voiceError = '';
            this.voiceCallElapsed = '00:00';
            this._voiceStartTs = Date.now();

            if (this._voiceTimer) clearInterval(this._voiceTimer);
            this._voiceTimer = setInterval(() => {
                const sec = Math.max(0, Math.floor((Date.now() - this._voiceStartTs) / 1000));
                const mm = String(Math.floor(sec / 60)).padStart(2, '0');
                const ss = String(sec % 60).padStart(2, '0');
                this.voiceCallElapsed = mm + ':' + ss;
            }, 1000);

            this.voiceClient = new window.OrvioVoiceLiveClient({
                onState: (st) => {
                    this.voiceCallState = st;
                },
                onTranscript: (role, _delta, full) => {
                    if (role === 'user') {
                        this.voiceUserCaption = full;
                    } else if (role === 'assistant') {
                        this.voiceAssistantCaption = full;
                    }
                },
                onToolStatus: (title) => {
                    this.voiceToolTitle = title || '';
                },
                onChatSynced: async () => {
                    await this.loadChatHistory(true);
                    await this.loadSessions();
                },
                onLevel: ({ input, output, bars }) => {
                    this.voiceAudioLevel = Math.max(input || 0, output || 0);
                    if (Array.isArray(bars) && bars.length) {
                        this.voiceAudioBars = bars;
                    }
                },
                onError: (msg) => {
                    this.voiceError = msg || 'Live voice connection error occurred.';
                    this.voiceCallState = 'error';
                },
                onClose: () => {
                    if (this.voiceCallOpen && !this._voiceUserEnded) {
                        if (this._voiceTimer) {
                            clearInterval(this._voiceTimer);
                            this._voiceTimer = null;
                        }
                        if (this.voiceCallState !== 'error') {
                            this.voiceCallState = 'error';
                            this.voiceError = 'Live voice disconnected. Click Retry or check your settings.';
                        }
                    }
                }
            });

            await this.voiceClient.start(this.sessionID);
        },

        async retryVoiceCall() {
            if (this.voiceClient) {
                this.voiceClient.stop(true);
                this.voiceClient = null;
            }
            if (this._voiceTimer) {
                clearInterval(this._voiceTimer);
                this._voiceTimer = null;
            }
            this.voiceCallOpen = false;
            await this.startVoiceCall();
        },

        toggleVoiceMute() {
            this.voiceMuted = !this.voiceMuted;
            if (this.voiceClient) {
                this.voiceClient.setMuted(this.voiceMuted);
            }
        },

        interruptVoiceAI() {
            if (this.voiceClient) {
                this.voiceClient.interrupt();
                this.voiceCallState = 'listening';
            }
        },

        async endVoiceCall(skipStop) {
            this._voiceUserEnded = true;
            if (this._voiceTimer) {
                clearInterval(this._voiceTimer);
                this._voiceTimer = null;
            }
            if (this.voiceClient && !skipStop) {
                this.voiceClient.stop();
            }
            this.voiceClient = null;
            this.voiceCallOpen = false;
            this.voiceCallMinimized = true;
            this.voiceCallState = 'idle';
            this.voiceMuted = false;
            this.voiceAudioLevel = 0;
            this.voiceAudioBars = [0.22, 0.35, 0.5, 0.7, 0.85, 0.7, 0.5, 0.35, 0.22];
            this.voiceToolTitle = '';
            await this.loadChatHistory(true);
            await this.loadSessions();
        },

        // Channels methods
        async reconnectWhatsApp() {
            try {
                await fetch('/api/channels/whatsapp/reconnect', { method: 'POST' });
                setTimeout(async () => {
                    const res = await fetch('/api/channels/whatsapp/qr');
                    if (res.ok) {
                        const data = await res.json();
                        if (data.qr) this.whatsappQR = data.qr;
                        this.status.whatsapp.status = data.status;
                        if (data.phone) this.status.whatsapp.phone = data.phone;
                        if (data.phone_local) this.status.whatsapp.phone_local = data.phone_local;
                    }
                }, 1200);
            } catch (e) {
                this.uiAlert('Failed to restart WhatsApp');
            }
        },

        async logoutWhatsApp() {
            if (!await this.uiConfirm('Log out from WhatsApp?')) return;
            try {
                await fetch('/api/channels/whatsapp/logout', { method: 'POST' });
                this.whatsappQR = '';
                this.status.whatsapp.status = 'disconnected';
                this.status.whatsapp.phone = '';
                this.status.whatsapp.phone_local = '';
            } catch (e) {
                this.uiAlert('Logout failed');
            }
        },

        getWhatsAppLocalPhone() {
            if (this.status && this.status.whatsapp && this.status.whatsapp.phone_local) {
                return this.status.whatsapp.phone_local;
            }
            let p = (this.status && this.status.whatsapp && this.status.whatsapp.phone) || '';
            if (!p) return '';
            p = String(p).replace(/[^0-9]/g, '');
            const prefixes = [
                "967", "966", "965", "964", "963", "962", "968", "961",
                "971", "970", "972", "973", "974", "975", "976", "977",
                "212", "213", "216", "218", "249", "222", "252", "253",
                "20", "90", "44", "33", "49", "39", "34", "81", "86", "91"
            ];
            for (const pre of prefixes) {
                if (p.startsWith(pre) && p.length > pre.length + 4) {
                    p = p.substring(pre.length);
                    break;
                }
            }
            return p;
        },

        async loadTelegramConfig() {
            try {
                const res = await fetch('/api/channels/telegram');
                if (res.ok) {
                    const data = await res.json();
                    this.telegramToken = data.token || '';
                    this.status.telegram.running = data.running;
                }
            } catch (e) {
                console.error(e);
            }
        },

        async startTelegram() {
            if (!this.telegramToken) {
                this.uiAlert('Enter Bot Token first');
                return;
            }
            try {
                const res = await fetch('/api/channels/telegram', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ token: this.telegramToken, action: 'start' })
                });
                const data = await res.json();
                if (res.ok) {
                    this.status.telegram.running = true;
                    this.uiAlert(data.message);
                } else {
                    this.uiAlert(data.error);
                }
            } catch (e) {
                this.uiAlert('Failed to start Telegram: ' + e.message);
            }
        },

        async stopTelegram() {
            try {
                const res = await fetch('/api/channels/telegram', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ action: 'stop' })
                });
                if (res.ok) {
                    this.status.telegram.running = false;
                }
            } catch (e) {
                this.uiAlert('Failed to stop Telegram bot');
            }
        },

        // Whitelist methods
        detectCurrentCountry() {
            try {
                const tz = Intl.DateTimeFormat().resolvedOptions().timeZone || '';
                const lang = (navigator.language || navigator.userLanguage || '').toLowerCase();
                
                const tzMap = {
                    'Asia/Aden': 'YE',
                    'Asia/Riyadh': 'SA',
                    'Asia/Dubai': 'AE',
                    'Africa/Cairo': 'EG',
                    'Asia/Amman': 'JO',
                    'Asia/Kuwait': 'KW',
                    'Asia/Qatar': 'QA',
                    'Asia/Muscat': 'OM',
                    'Asia/Bahrain': 'BH',
                    'Asia/Baghdad': 'IQ',
                    'Asia/Damascus': 'SY',
                    'Asia/Beirut': 'LB',
                    'Asia/Gaza': 'PS',
                    'Asia/Hebron': 'PS',
                    'Asia/Jerusalem': 'PS',
                    'Africa/Khartoum': 'SD',
                    'Africa/Tripoli': 'LY',
                    'Africa/Tunis': 'TN',
                    'Africa/Algiers': 'DZ',
                    'Africa/Casablanca': 'MA',
                    'Europe/Istanbul': 'TR',
                    'America/New_York': 'US',
                    'America/Chicago': 'US',
                    'America/Los_Angeles': 'US',
                    'Europe/London': 'GB',
                    'Europe/Berlin': 'DE',
                    'Europe/Paris': 'FR'
                };

                let foundCode = tzMap[tz];
                if (!foundCode && lang.includes('-')) {
                    const parts = lang.split('-');
                    foundCode = parts[1].toUpperCase();
                }

                if (foundCode) {
                    const match = this.countries.find(c => c.code === foundCode);
                    if (match) return match;
                }
            } catch (_) {}

            return this.countries.find(c => c.code === 'YE') || this.countries[0];
        },

        openAddWhitelist() {
            this.selectedCountry = this.detectCurrentCountry();
            this.newWhitelist = { label: '', channel: 'all', localNumber: '', identifier: '' };
            this.countrySearch = '';
            this.countryDropdownOpen = false;
            this.showAddWhitelist = true;
        },

        getFilteredCountries() {
            const q = (this.countrySearch || '').trim().toLowerCase();
            if (!q) return this.countries;
            return this.countries.filter(c => 
                c.name.toLowerCase().includes(q) ||
                c.nameEn.toLowerCase().includes(q) ||
                c.dialCode.includes(q) ||
                c.dialCode.replace('+', '').includes(q) ||
                c.code.toLowerCase().includes(q)
            );
        },

        async loadWhitelist() {
            try {
                const res = await fetch('/api/whitelist');
                if (res.ok) {
                    this.whitelist = await res.json() || [];
                }
            } catch (e) {
                console.error(e);
            }
        },

        async addWhitelist() {
            if (!this.newWhitelist.label || !this.newWhitelist.label.trim()) {
                this.uiAlert('Please enter the contact name or role so Orvio AI can address them properly.');
                return;
            }

            let num = (this.newWhitelist.localNumber || '').trim();
            if (!num && !this.newWhitelist.identifier) {
                this.uiAlert('Please enter a phone number or ID.');
                return;
            }

            // Clean & format full international phone number
            let finalIdentifier = num;
            if (this.newWhitelist.channel !== 'telegram' || /^\+?\d+$/.test(num)) {
                if (num.startsWith('+')) {
                    finalIdentifier = num.replace(/\D/g, '');
                } else if (num.startsWith('00')) {
                    finalIdentifier = num.substring(2).replace(/\D/g, '');
                } else {
                    if (num.startsWith('0')) {
                        num = num.substring(1);
                    }
                    const dial = (this.selectedCountry?.dialCode || '+967').replace('+', '');
                    if (num.startsWith(dial)) {
                        finalIdentifier = num.replace(/\D/g, '');
                    } else {
                        finalIdentifier = dial + num.replace(/\D/g, '');
                    }
                }
            } else {
                finalIdentifier = this.newWhitelist.identifier || num;
            }

            try {
                const res = await fetch('/api/whitelist/add', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        label: this.newWhitelist.label.trim(),
                        channel: this.newWhitelist.channel,
                        identifier: finalIdentifier
                    })
                });
                if (res.ok) {
                    this.newWhitelist = { label: '', channel: 'all', localNumber: '', identifier: '' };
                    this.showAddWhitelist = false;
                    await this.loadWhitelist();
                } else {
                    const d = await res.json();
                    this.uiAlert(d.error || 'Failed to add authorization');
                }
            } catch (e) {
                this.uiAlert('Error: ' + e.message);
            }
        },

        async deleteWhitelist(id) {
            if (!await this.uiConfirm('Delete this contact?')) return;
            try {
                await fetch('/api/whitelist/delete', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ id })
                });
                await this.loadWhitelist();
            } catch (e) {
                this.uiAlert('Delete failed');
            }
        },

        // Self-Learning Insights Methods
        async loadLearningInsights() {
            try {
                let url = '/api/learning/insights';
                if (this.learningSearch && this.learningSearch.trim() !== '') {
                    url += '?search=' + encodeURIComponent(this.learningSearch.trim());
                }
                const res = await fetch(url);
                if (res.ok) {
                    this.learningInsights = await res.json() || [];
                }
            } catch (e) {
                console.error('Failed to load learning insights:', e);
            }
        },

        filteredInsights() {
            if (!this.learningInsights) return [];
            let list = this.learningInsights;
            if (this.learningCategoryFilter && this.learningCategoryFilter !== 'all') {
                list = list.filter(i => i.category === this.learningCategoryFilter);
            }
            return list;
        },

        openAddInsightModal() {
            if (!this.isAdmin()) {
                this.uiAlert('Adding learning rules is disabled in Demo Mode.');
                return;
            }
            this.editingInsight = null;
            this.insightForm = {
                id: 0,
                category: 'accounting',
                title: '',
                insight: '',
                sample_sql: '',
                source: 'manual'
            };
            this.insightFormError = '';
            this.learningModalOpen = true;
        },

        openEditInsightModal(item) {
            if (!this.isAdmin()) {
                this.uiAlert('Editing learning rules is disabled in Demo Mode.');
                return;
            }
            this.editingInsight = item;
            this.insightForm = {
                id: item.id,
                category: item.category || 'accounting',
                title: item.title || '',
                insight: item.insight || '',
                sample_sql: item.sample_sql || '',
                source: item.source || 'manual'
            };
            this.insightFormError = '';
            this.learningModalOpen = true;
        },

        async saveInsight() {
            if (!this.insightForm.title.trim() || !this.insightForm.insight.trim()) {
                this.insightFormError = 'Please enter both a title and detailed explanation.';
                return;
            }
            this.savingInsight = true;
            this.insightFormError = '';
            try {
                const endpoint = this.editingInsight ? '/api/learning/insights/update' : '/api/learning/insights/add';
                const res = await fetch(endpoint, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(this.insightForm)
                });
                if (!res.ok) {
                    const err = await res.json();
                    throw new Error(err.error || 'Failed to save insight');
                }
                this.learningModalOpen = false;
                await this.loadLearningInsights();
            } catch (err) {
                this.insightFormError = err.message;
            } finally {
                this.savingInsight = false;
            }
        },

        async deleteInsight(id) {
            if (!await this.uiConfirm('Are you sure you want to delete this learned insight?')) return;
            try {
                const res = await fetch('/api/learning/insights/delete', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ id })
                });
                if (res.ok) {
                    await this.loadLearningInsights();
                } else {
                    this.uiAlert('Failed to delete insight');
                }
            } catch (e) {
                this.uiAlert('An error occurred while deleting');
            }
        },

        async clearAllInsights() {
            if (!this.isAdmin()) {
                this.uiAlert('Clearing self-learning knowledge is disabled in Demo Mode.');
                return;
            }
            if (!await this.uiConfirm('Warning: Are you sure you want to clear all learned rules and insights?')) return;
            try {
                const res = await fetch('/api/learning/insights/clear', {
                    method: 'POST'
                });
                if (res.ok) {
                    this.learningInsights = [];
                } else {
                    this.uiAlert('Failed to clear insights');
                }
            } catch (e) {
                this.uiAlert('Failed to clear insights');
            }
        },

        // Schema Memory methods
        async loadSchemaMemory() {
            try {
                const res = await fetch('/api/memory/schema');
                if (res.ok) {
                    this.schemaItems = await res.json() || [];
                }
            } catch (e) {
                console.error(e);
            }
        },

        async editSummary(item) {
            const newSummary = await this.uiPrompt('Edit description for table ' + item.table_name + ':', item.summary);
            if (newSummary !== null && newSummary.trim() !== '') {
                try {
                    await fetch('/api/memory/schema/update', {
                        method: 'POST',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({ id: item.id, summary: newSummary.trim() })
                    });
                    await this.loadSchemaMemory();
                } catch (e) {
                    this.uiAlert('Failed to update summary');
                }
            }
        },

        async deleteMemoryItem(id) {
            if (!await this.uiConfirm('Delete this table from agent memory?')) return;
            try {
                await fetch('/api/memory/schema/delete', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ id })
                });
                await this.loadSchemaMemory();
            } catch (e) {
                this.uiAlert('Delete failed');
            }
        },

        async clearAllMemory() {
            if (!this.isAdmin()) {
                this.uiAlert('Clearing schema memory is disabled in Demo Mode.');
                return;
            }
            if (!await this.uiConfirm('Clear all discovered tables and re-scan?')) return;
            try {
                await fetch('/api/memory/schema/clear', { method: 'POST' });
                this.schemaItems = [];
                this.analysisStatus = {
                    state: 'idle',
                    total_tables: 0,
                    analyzed_tables: 0,
                    current_table: '',
                    progress: 0,
                    message: 'Schema memory cleared successfully',
                    error: ''
                };
            } catch (e) {
                this.uiAlert('Failed to clear memory');
            }
        },

        async startDBAnalysis(force = false) {
            if (!this.isAdmin()) {
                this.uiAlert('Table discovery is disabled in Demo Mode.');
                return;
            }
            try {
                this.analysisStatus = {
                    state: 'running',
                    total_tables: 0,
                    analyzed_tables: 0,
                    current_table: '',
                    progress: 5,
                    message: 'Scanning and classifying database tables...',
                    error: ''
                };
                const res = await fetch('/api/db/analyze', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ force: force })
                });
                const data = await res.json();
                if (!res.ok) {
                    this.uiAlert(data.error || 'Failed to start analysis');
                    this.analysisStatus.state = 'error';
                    this.analysisStatus.message = data.error || '';
                } else {
                    this.pollAnalysisStatus();
                }
            } catch (e) {
                this.analysisStatus.state = 'error';
                this.analysisStatus.message = e.message;
            }
        },

        async checkAnalysisStatus() {
            try {
                const res = await fetch('/api/db/analyze/status');
                if (res.ok) {
                    const data = await res.json();
                    this.analysisStatus = data;
                    if (data.state === 'running') {
                        this.pollAnalysisStatus();
                    }
                }
            } catch (e) {}
        },

        pollAnalysisStatus() {
            if (this._analysisPollTimer) clearInterval(this._analysisPollTimer);
            this._analysisPollTimer = setInterval(async () => {
                try {
                    const res = await fetch('/api/db/analyze/status');
                    if (res.ok) {
                        const data = await res.json();
                        this.analysisStatus = data;
                        if (data.state === 'completed' || data.state === 'error') {
                            clearInterval(this._analysisPollTimer);
                            this._analysisPollTimer = null;
                            if (data.state === 'completed') {
                                await this.loadSchemaMemory();
                                await this.loadSuggestedPrompts(true);
                            }
                        }
                    }
                } catch (e) {}
            }, 2000);
        },

        // Scheduled Tasks methods
        async loadTasks() {
            try {
                const res = await fetch('/api/scheduler/tasks');
                if (res.ok) {
                    this.tasks = await res.json() || [];
                }
            } catch (e) {
                console.error(e);
            }
        },

        // Debt Collection & Follow-Up Campaign methods
        async loadDebtCampaigns() {
            this.debtLoading = true;
            try {
                const res = await fetch('/api/debt/campaigns');
                if (res.ok) {
                    this.debtCampaigns = await res.json() || [];
                }
            } catch (e) {
                console.error(e);
            } finally {
                this.debtLoading = false;
            }
        },

        async openDebtCampaign(id) {
            this.debtLoading = true;
            try {
                const res = await fetch('/api/debt/campaign?id=' + encodeURIComponent(id));
                if (res.ok) {
                    const data = await res.json();
                    this.selectedDebtCampaign = data.campaign;
                    this.selectedDebtTargets = data.targets || [];
                    this.debtFilter = 'all';
                }
            } catch (e) {
                console.error(e);
            } finally {
                this.debtLoading = false;
            }
        },

        getFilteredDebtTargets() {
            const list = this.selectedDebtTargets || [];
            if (this.debtFilter === 'all') return list;
            if (this.debtFilter === 'statement_requested') {
                return list.filter(t => t.statement_requested || t.status === 'statement_requested');
            }
            return list.filter(t => t.status === this.debtFilter);
        },

        formatDebtStatus(t) {
            if (t.statement_requested && t.status !== 'promised_to_pay' && t.status !== 'paid') {
                return 'Statement Request';
            }
            const map = {
                pending: 'Pending',
                no_phone: 'No phone number',
                sent: 'Reminded',
                replied: 'Customer Replied',
                promised_to_pay: 'Promised to Pay (Stopped)',
                statement_requested: 'Statement Request',
                disputed: 'Disputed',
                paid: 'Paid',
                stopped: 'Manually Stopped'
            };
            return map[t.status] || t.status;
        },

        async approveDebtCampaign(id) {
            if (!await this.uiConfirm('Approve this campaign and schedule daily WhatsApp follow-up reminders?')) return;
            try {
                const res = await fetch('/api/debt/campaign/approve', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ id })
                });
                const data = await res.json().catch(() => ({}));
                if (res.ok) {
                    await this.uiAlert(data.message || 'Campaign approved and daily follow-up started successfully');
                    await this.loadDebtCampaigns();
                    if (this.selectedDebtCampaign && this.selectedDebtCampaign.id === id) {
                        await this.openDebtCampaign(id);
                    }
                } else {
                    await this.uiAlert(data.error || 'Could not approve campaign');
                }
            } catch (e) {
                await this.uiAlert('Server connection error');
            }
        },

        async debtCampaignAction(id, action) {
            if (action === 'delete' || action === 'cancel') {
                const msg = action === 'delete' ? 'Are you sure you want to permanently delete this campaign?' : 'Cancel this campaign and permanently stop scheduling?';
                if (!await this.uiConfirm(msg)) return;
            }
            try {
                const res = await fetch('/api/debt/campaign/action', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ id, action })
                });
                const data = await res.json().catch(() => ({}));
                if (res.ok) {
                    await this.uiAlert(data.message || 'Action completed successfully');
                    if (action === 'delete') this.selectedDebtCampaign = null;
                    await this.loadDebtCampaigns();
                    if (this.selectedDebtCampaign && this.selectedDebtCampaign.id === id) {
                        await this.openDebtCampaign(id);
                    }
                } else {
                    await this.uiAlert(data.error || 'Action failed');
                }
            } catch (e) {
                await this.uiAlert('Server connection error');
            }
        },

        async updateDebtTargetStatus(targetId, status) {
            try {
                const res = await fetch('/api/debt/target/status', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ target_id: targetId, status })
                });
                if (res.ok && this.selectedDebtCampaign) {
                    await this.openDebtCampaign(this.selectedDebtCampaign.id);
                    await this.loadDebtCampaigns();
                }
            } catch (e) {
                await this.uiAlert('Could not update customer status');
            }
        },

        async openDebtTargetChat(targetId, targetObj = null, campaignObj = null) {
            if (!targetId) return;
            this.debtChatModalOpen = true;
            this.debtChatLoading = true;
            this.debtChatTarget = targetObj || this.debtChatTarget || null;
            this.debtChatCampaign = campaignObj || this.selectedDebtCampaign || this.debtChatCampaign || null;
            this.debtChatMessages = [];
            try {
                const res = await fetch('/api/debt/target/history?target_id=' + encodeURIComponent(targetId));
                const data = await res.json().catch(() => ({}));
                if (!res.ok) {
                    await this.uiAlert(data.error || 'Could not load customer conversation log');
                    this.debtChatModalOpen = false;
                    return;
                }
                this.debtChatCampaign = data.campaign || this.debtChatCampaign;
                this.debtChatTarget = data.target || this.debtChatTarget;
                this.debtChatMessages = Array.isArray(data.messages) ? data.messages : [];
                this.$nextTick(() => {
                    const el = this.$refs.debtChatScroll;
                    if (el) el.scrollTop = el.scrollHeight;
                });
            } catch (e) {
                await this.uiAlert('Server connection error while loading conversation log');
                this.debtChatModalOpen = false;
            } finally {
                this.debtChatLoading = false;
            }
        },

        async openDebtCampaignChat(campaignId) {
            await this.openDebtCampaign(campaignId);
            if ((this.selectedDebtTargets || []).length === 1) {
                const first = this.selectedDebtTargets[0];
                await this.openDebtTargetChat(first.id, first, this.selectedDebtCampaign);
            }
        },

        formatDebtChatTime(ts) {
            if (!ts) return '';
            const d = new Date(ts);
            if (isNaN(d.getTime())) return String(ts);
            try {
                return d.toLocaleString((this.lang === 'ar' ? 'ar-EG' : 'en-US'), { dateStyle: 'short', timeStyle: 'short' });
            } catch (e) {
                return d.toLocaleString();
            }
        },

        async addTask() {
            if (!this.newTask.name || !this.newTask.cron_expr || !this.newTask.prompt || !this.newTask.target_recipient) {
                this.uiAlert('Please fill in all required fields');
                return;
            }
            try {
                const res = await fetch('/api/scheduler/tasks/add', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(this.newTask)
                });
                if (res.ok) {
                    this.newTask = { name: '', cron_expr: '@daily', prompt: '', channel: 'whatsapp', target_recipient: '' };
                    this.showAddTask = false;
                    await this.loadTasks();
                } else {
                    const d = await res.json();
                    this.uiAlert(d.error);
                }
            } catch (e) {
                this.uiAlert('Failed to add task');
            }
        },

        async toggleTask(task) {
            try {
                await fetch('/api/scheduler/tasks/toggle', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ id: task.id, enabled: !task.enabled })
                });
                await this.loadTasks();
            } catch (e) {
                this.uiAlert('Failed to toggle task status');
            }
        },

        async deleteTask(id) {
            if (!await this.uiConfirm('Delete this scheduled task?')) return;
            try {
                await fetch('/api/scheduler/tasks/delete', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ id })
                });
                await this.loadTasks();
            } catch (e) {
                this.uiAlert('Delete failed');
            }
        },

        async runTaskNow(id) {
            try {
                const res = await fetch('/api/scheduler/tasks/run', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ id })
                });
                const data = await res.json();
                this.uiAlert(data.message || 'Task started');
            } catch (e) {
                this.uiAlert('Failed to start task');
            }
        },

        // ================= AUTH & USER MANAGEMENT =================
        isAdmin() {
            return Boolean(this.currentUser && (this.currentUser.id === 1 || this.currentUser.role === 'admin'));
        },

        async checkAuth() {
            try {
                const res = await fetch('/api/auth/me');
                if (res.ok) {
                    const data = await res.json();
                    if (data.authenticated && data.user) {
                        this.currentUser = data.user;
                        this.syncProfileForm();
                        await this.loadUsers();
                    } else {
                        this.currentUser = null;
                    }
                } else {
                    this.currentUser = null;
                }
            } catch (e) {
                console.error('Check auth error:', e);
                this.currentUser = null;
            } finally {
                this.authChecked = true;
            }
        },

        async login() {
            this.loginForm.error = '';
            if (!this.loginForm.identifier.trim() || !this.loginForm.password) {
                this.loginForm.error = 'Please enter your username, email, or phone and password';
                return;
            }
            this.loginForm.loading = true;
            try {
                const res = await fetch('/api/auth/login', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        identifier: this.loginForm.identifier.trim(),
                        password: this.loginForm.password
                    })
                });
                const data = await res.json();
                if (res.ok && data.status === 'ok') {
                    this.currentUser = data.user;
                    this.loginForm.password = '';
                    this.loginForm.error = '';
                    try {
                        if (this.loginForm.remember) {
                            localStorage.setItem('hermes_saved_identifier', this.loginForm.identifier.trim());
                            localStorage.setItem('hermes_remember_login', 'true');
                        } else {
                            localStorage.removeItem('hermes_saved_identifier');
                            localStorage.removeItem('hermes_remember_login');
                        }
                    } catch(_) {}
                    this.syncProfileForm();
                    await this.loadUsers();
                    await this.loadAppServices();
                } else {
                    this.loginForm.error = data.error || 'Sign-in failed';
                }
            } catch (e) {
                this.loginForm.error = 'Server unreachable: ' + e.message;
            } finally {
                this.loginForm.loading = false;
            }
        },

        async logout() {
            try {
                await fetch('/api/auth/logout', { method: 'POST' });
            } catch (_) {}
            this.currentUser = null;
            this.sessions = [];
            this.messages = [];
            this.profileMenuOpen = false;
            this.settingsOpen = false;
        },

        async loadUsers() {
            if (!this.currentUser) return;
            try {
                const res = await fetch('/api/users');
                if (res.ok) {
                    this.usersList = await res.json() || [];
                }
            } catch (e) {
                console.error('Failed to load users:', e);
            }
        },

        openAddUserModal() {
            if (!this.isAdmin()) {
                this.uiAlert('Adding users is restricted to administrators.');
                return;
            }
            this.editingUser = null;
            this.userForm = {
                id: 0,
                username: '',
                name: '',
                email: '',
                phone: '',
                password: '',
                role: 'user'
            };
            this.userFormError = '';
            this.userModalOpen = true;
        },

        openEditUserModal(user) {
            if (!this.isAdmin()) {
                this.uiAlert('Editing users is restricted to administrators.');
                return;
            }
            this.editingUser = user;
            this.userForm = {
                id: user.id,
                username: user.username,
                name: user.name,
                email: user.email || '',
                phone: user.phone || '',
                password: '',
                role: user.role || 'user'
            };
            this.userFormError = '';
            this.userModalOpen = true;
        },

        async saveUser() {
            if (!this.isAdmin()) {
                this.userFormError = 'You are not authorized to make changes.';
                return;
            }
            this.userFormError = '';
            if (!this.userForm.name.trim() || !this.userForm.username.trim()) {
                this.userFormError = 'Full name and username are required';
                return;
            }

            const isEdit = !!this.editingUser;
            if (!isEdit && (!this.userForm.password || this.userForm.password.length < 4)) {
                this.userFormError = 'Password must be at least 4 characters';
                return;
            }

            try {
                const endpoint = isEdit ? '/api/users/update' : '/api/users/add';
                const res = await fetch(endpoint, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(this.userForm)
                });
                const data = await res.json();
                if (res.ok && data.status === 'ok') {
                    this.userModalOpen = false;
                    await this.loadUsers();
                } else {
                    this.userFormError = data.error || 'Error saving user';
                }
            } catch (e) {
                this.userFormError = 'Server unreachable: ' + e.message;
            }
        },

        async deleteUser(id) {
            if (!this.isAdmin()) {
                this.uiAlert('User management and deletion are restricted to administrators.');
                return;
            }
            if (!await this.uiConfirm('Are you sure you want to delete this user?')) return;
            try {
                const res = await fetch('/api/users/delete', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ id: id })
                });
                if (!res.ok) {
                    if (res.status === 401 || res.status === 403) {
                        this.uiAlert('Not authorized. User management is restricted to administrators.');
                        return;
                    }
                    const errData = await res.json().catch(() => ({}));
                    this.uiAlert('Error: ' + (errData.error || 'Failed to delete user'));
                    return;
                }
                const data = await res.json().catch(() => ({}));
                if (data.status === 'ok') {
                    await this.loadUsers();
                } else {
                    this.uiAlert('Error: ' + (data.error || 'Failed to delete user'));
                }
            } catch (e) {
                this.uiAlert('Server unreachable: ' + e.message);
            }
        },

        syncProfileForm() {
            if (!this.currentUser) return;
            this.profileForm.username = this.currentUser.username || '';
            this.profileForm.name = this.currentUser.name || '';
            this.profileForm.email = this.currentUser.email || '';
            this.profileForm.phone = this.currentUser.phone || '';
            this.profileForm.current_password = '';
            this.profileForm.new_password = '';
            this.profileForm.success = '';
            this.profileForm.error = '';
        },

        async updateProfile() {
            if (!this.isAdmin()) {
                this.profileForm.error = 'Profile editing is disabled in Demo Mode. Only administrators can edit.';
                return;
            }
            this.profileForm.success = '';
            this.profileForm.error = '';
            this.profileForm.loading = true;

            try {
                const res = await fetch('/api/profile/update', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                        username: this.profileForm.username.trim(),
                        name: this.profileForm.name.trim(),
                        email: this.profileForm.email.trim(),
                        phone: this.profileForm.phone.trim(),
                        current_password: this.profileForm.current_password,
                        new_password: this.profileForm.new_password
                    })
                });
                const data = await res.json();
                if (res.ok && data.status === 'ok') {
                    this.currentUser = data.user;
                    this.profileForm.success = 'Profile updated successfully';
                    this.profileForm.current_password = '';
                    this.profileForm.new_password = '';
                } else {
                    this.profileForm.error = data.error || 'Failed to update profile';
                }
            } catch (e) {
                this.profileForm.error = 'Connection failed: ' + e.message;
            } finally {
                this.profileForm.loading = false;
            }
        }
    };
}

// ================= CODE COPY & MARKED RENDERER CONFIG =================
window.copyCodeSnippet = function(btn, blockId) {
    const el = document.getElementById(blockId);
    if (!el) return;
    const text = el.innerText || el.textContent;
    navigator.clipboard.writeText(text).then(() => {
        const lbl = btn.querySelector('.copy-lbl');
        const icon = btn.querySelector('i');
        const prevText = lbl ? lbl.textContent : '';
        if (lbl) lbl.textContent = 'Copied ✓';
        if (icon) icon.className = 'fa-solid fa-check text-emerald-400 text-xs';
        btn.classList.add('bg-emerald-950', 'text-emerald-300');
        setTimeout(() => {
            if (lbl) lbl.textContent = prevText;
            if (icon) icon.className = 'fa-regular fa-copy text-xs';
            btn.classList.remove('bg-emerald-950', 'text-emerald-300');
        }, 2200);
    });
};

// Setup Marked custom renderer once loaded
(function setupMarkedRenderer() {
    function initRenderer() {
        if (typeof marked === 'undefined') {
            setTimeout(initRenderer, 50);
            return;
        }

        const customRenderer = new marked.Renderer();

        // Code block formatting with adaptive light & dark themes + RTL support for Arabic text
        customRenderer.code = function(code, language) {
            let text = '';
            let lang = '';
            if (typeof code === 'object' && code !== null) {
                text = code.text || code.raw || '';
                lang = code.lang || '';
            } else {
                text = String(code || '');
                lang = language || '';
            }
            lang = (lang || '').trim().toLowerCase();
            const displayLang = lang ? lang.toUpperCase() : 'TEXT';
            const blockId = 'code_' + Math.random().toString(36).substring(2, 9);
            const escaped = text
                .replace(/&/g, '&amp;')
                .replace(/</g, '&lt;')
                .replace(/>/g, '&gt;');

            // Detect if content is primarily Arabic text
            const isArabic = /[\u0600-\u06FF]/.test(text);
            const dir = isArabic ? 'rtl' : 'ltr';
            const align = isArabic ? 'text-start' : 'text-left';

            return `<div class="my-4 rounded-2xl overflow-hidden border border-slate-300/80 dark:border-[#30363d] bg-[#f8fafc] dark:bg-[#0d1117] text-slate-900 dark:text-[#e6edf3] shadow-xs dark:shadow-lg ${align}" dir="${dir}">
                <div class="flex items-center justify-between px-4 py-2.5 bg-slate-200/80 dark:bg-[#161b22] border-b border-slate-300/80 dark:border-[#30363d] select-none text-xs" dir="ltr">
                    <span class="font-mono font-bold text-slate-700 dark:text-slate-300 tracking-wider flex items-center gap-2">
                        <i class="fa-solid fa-code text-blue-600 dark:text-blue-400 text-xs"></i>
                        <span>${displayLang}</span>
                    </span>
                    <button type="button" onclick="window.copyCodeSnippet(this, '${blockId}')" class="flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-white dark:bg-[#21262d] hover:bg-slate-100 dark:hover:bg-[#30363d] text-slate-700 dark:text-slate-300 hover:text-black dark:hover:text-white border border-slate-300/80 dark:border-transparent transition cursor-pointer text-xs font-mono font-medium shadow-2xs">
                        <i class="fa-regular fa-copy text-xs"></i>
                        <span class="copy-lbl">Copy Code</span>
                    </button>
                </div>
                <pre class="p-4 overflow-x-auto text-sm leading-relaxed font-mono m-0 bg-[#f8fafc] dark:bg-[#0d1117] text-slate-900 dark:text-[#e6edf3] whitespace-pre-wrap break-words" id="${blockId}"><code class="text-slate-900 dark:text-[#e6edf3] font-mono">${escaped}</code></pre>
            </div>`;
        };

// Native marked table renderer is preserved so enhanceTables can wrap it cleanly

        // Inline codespan formatting (handle token object)
        customRenderer.codespan = function(token) {
            const text = (typeof token === 'object' && token !== null) ? (token.text || token.raw || '') : String(token || '');
            return `<code class="px-1.5 py-0.5 mx-0.5 rounded-md bg-slate-100 dark:bg-[#1c2333] text-blue-600 dark:text-blue-400 font-mono text-[0.88em] border border-slate-200 dark:border-[#2d3748]">${text}</code>`;
        };

        marked.setOptions({
            renderer: customRenderer,
            breaks: true,
            gfm: true
        });
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', initRenderer);
    } else {
        initRenderer();
    }
})();

// ================= DECLARATIVE GENERATIVE UI HELPERS (A2UI / AG-UI) =================
window.orvioTriggerUIAction = function(btn) {
    if (!btn) return;
    const raw = btn.getAttribute('data-action');
    if (!raw) return;
    try {
        const detail = JSON.parse(decodeURIComponent(raw));
        if (detail.type === 'copy') {
            const labelSpan = btn.querySelector('span');
            const prev = labelSpan ? labelSpan.textContent : '';
            if (labelSpan) labelSpan.textContent = 'Copied ✓';
            setTimeout(() => { if (labelSpan) labelSpan.textContent = prev; }, 1800);
        }
        window.dispatchEvent(new CustomEvent('orvio-ui-action', { detail }));
    } catch (e) {
        console.error('Generative UI action parse error:', e);
    }
};

window.orvioSubmitCustomUIAction = function(el) {
    if (!el) return;
    const row = el.closest('.orvio-genui-custom-row');
    if (!row) return;
    const input = row.querySelector('input');
    if (!input) return;
    const val = (input.value || '').trim();
    if (!val) {
        input.focus();
        return;
    }
    input.value = '';
    window.dispatchEvent(new CustomEvent('orvio-ui-action', {
        detail: { type: 'prompt', prompt: val }
    }));
};

window.orvioSwitchUITab = function(cardId, activeIdx) {
    const card = document.getElementById(cardId);
    if (!card) return;
    const btns = card.querySelectorAll('[data-tab-btn]');
    const panels = card.querySelectorAll('[data-tab-panel]');
    btns.forEach(b => {
        const idx = parseInt(b.getAttribute('data-tab-btn'), 10);
        if (idx === activeIdx) {
            b.className = 'px-3 py-1.5 rounded-lg text-xs transition cursor-pointer bg-white dark:bg-[#212633] text-blue-600 dark:text-blue-400 shadow-xs font-bold';
        } else {
            b.className = 'px-3 py-1.5 rounded-lg text-xs transition cursor-pointer text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-white';
        }
    });
    panels.forEach(p => {
        const idx = parseInt(p.getAttribute('data-tab-panel'), 10);
        if (idx === activeIdx) {
            p.classList.remove('hidden');
            p.classList.add('block');
        } else {
            p.classList.remove('block');
            p.classList.add('hidden');
        }
    });
};