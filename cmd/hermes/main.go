package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"hermes-agent/internal/agent"
	"hermes-agent/internal/channels"
	"hermes-agent/internal/database"
	"hermes-agent/internal/debt"
	"hermes-agent/internal/memory"
	"hermes-agent/internal/scheduler"
	"hermes-agent/internal/server"
	"hermes-agent/web"
)

func main() {
	port := flag.Int("port", 3040, "Port for Orvio AI local web dashboard")
	noBrowser := flag.Bool("no-browser", false, "Do not open browser automatically")
	dataDir := flag.String("data-dir", ".", "Directory for SQLite storage files")
	flag.Parse()

	// 0. Quick check: Is Orvio AI already running?
	checkURL := fmt.Sprintf("http://localhost:%d/api/status", *port)
	checkClient := &http.Client{Timeout: 600 * time.Millisecond}
	if resp, checkErr := checkClient.Get(checkURL); checkErr == nil && resp.StatusCode == http.StatusOK {
		_ = resp.Body.Close()
		log.Printf("[Server] Orvio AI is already running on port %d!", *port)
		log.Printf("[Server] Opening dashboard in your browser...")
		openBrowser(fmt.Sprintf("http://localhost:%d", *port))
		fmt.Printf("\n==================================================\n")
		fmt.Printf("  ✅ Orvio AI is already running on port %d!\n", *port)
		fmt.Printf("  🌐 Dashboard opened in browser: http://localhost:%d\n", *port)
		fmt.Printf("==================================================\n\n")
		time.Sleep(3 * time.Second)
		return
	}

	log.Println("==================================================")
	log.Println("        🚀 Starting Orvio AI System               ")
	log.Println("  Autonomous AI Enterprise Database Agent         ")
	log.Println("==================================================")

	// Determine permanent data directory
	// If default "." is provided, resolve to the executable's real directory so rebooting/launching from any path (Desktop, Windows Startup, Service) never resets data!
	resolvedDataDir := *dataDir
	if resolvedDataDir == "." || resolvedDataDir == "" {
		if exePath, err := os.Executable(); err == nil {
			resolvedDataDir = filepath.Dir(exePath)
		}
	}
	// Lock working directory to binary home so exports, sqlite, and assets always resolve to the correct permanent location
	_ = os.Chdir(resolvedDataDir)

	if err := os.MkdirAll(resolvedDataDir, 0755); err != nil {
		log.Fatalf("Failed to create data directory: %v", err)
	}

	mainDBPath := filepath.Join(resolvedDataDir, "hermes_data.db")
	waDBPath := filepath.Join(resolvedDataDir, "hermes_whatsapp.db")

	// 1. Initialize local SQLite store
	log.Printf("[Init] Opening local SQLite memory store at: %s", mainDBPath)
	store, err := memory.NewLocalStore(mainDBPath)
	if err != nil {
		log.Fatalf("Failed to init local store: %v", err)
	}
	defer store.Close()

	// 2. Initialize Database Manager & Introspector
	dbMgr := database.NewManager()
	defer dbMgr.Disconnect()
	intro := database.NewIntrospector(dbMgr)

	// Restore DB config if saved
	if savedDBCfg, err := store.GetSetting("db_config"); err == nil && savedDBCfg != "" {
		var cfg database.DBConfig
		if err := json.Unmarshal([]byte(savedDBCfg), &cfg); err == nil {
			log.Printf("[Init] Reconnecting saved database: %s (%s)", cfg.Database, cfg.Type)
			if err := dbMgr.Connect(cfg); err != nil {
				log.Printf("[Init] Warning: could not connect to saved database: %v", err)
			}
		}
	}

	// 3. Initialize WebSocket Hub
	hub := server.NewHub()
	go hub.Run()

	// 4. Initialize WhatsApp Manager
	waMgr, err := channels.NewWhatsAppManager(waDBPath)
	if err != nil {
		log.Printf("[Init] Warning: failed to create whatsapp manager: %v", err)
	} else {
		waMgr.SetOnStatusChange(func(status channels.WhatsAppStatus, qrURL string) {
			phoneFull, phoneLocal := waMgr.GetConnectedPhone()
			hub.Broadcast("whatsapp_status", map[string]interface{}{
				"status":      status,
				"qr":          qrURL,
				"phone":       phoneFull,
				"phone_local": phoneLocal,
			})
		})
		// Start WhatsApp client in background
		go func() {
			if err := waMgr.Start(); err != nil {
				log.Printf("[WhatsApp] Start notification: %v", err)
			}
		}()
	}

	// 5. Initialize Telegram Manager
	tgMgr := channels.NewTelegramManager()
	if savedTGToken, err := store.GetSetting("telegram_token"); err == nil && savedTGToken != "" {
		log.Println("[Init] Starting saved Telegram Bot...")
		if err := tgMgr.Start(savedTGToken); err != nil {
			log.Printf("[Init] Warning: could not start telegram bot: %v", err)
		}
	}

	// 6. Cross-wire ToolContext and AI Agent
	toolCtx := &agent.ToolContext{
		MemoryStore: store,
		DBManager:   dbMgr,
		Intro:       intro,
	}

	aiAgent := agent.NewAgent(toolCtx)

	// Restore AI config if saved
	if savedAICfg, err := store.GetSetting("ai_config"); err == nil && savedAICfg != "" {
		var cfg agent.AIConfig
		if err := json.Unmarshal([]byte(savedAICfg), &cfg); err == nil {
			aiAgent.SetConfig(cfg)
			log.Printf("[Init] Loaded AI Config: Provider=%s, Model=%s", cfg.Provider, cfg.Model)
		}
	}

	// 7. Channel Router
	log.Println("[Init] Initializing Channel Router...")
	router := channels.NewRouter(store, waMgr, tgMgr, aiAgent)
	toolCtx.Sender = router

	// 8. Scheduler & Debt Follow-Up Manager
	log.Println("[Init] Initializing Scheduler...")
	cronManager := scheduler.NewCronManager(store, aiAgent, router)
	toolCtx.Scheduler = cronManager
	if err := cronManager.Start(); err != nil {
		log.Printf("[Init] Warning: scheduler start error: %v", err)
	}
	defer cronManager.Stop()

	log.Println("[Init] Initializing Debt Follow-Up Manager...")
	debtManager := debt.NewManager(store, dbMgr, aiAgent, router)
	toolCtx.DebtManager = debtManager
	router.SetDebtHandler(debtManager)
	if err := debtManager.Start(); err != nil {
		log.Printf("[Init] Warning: debt manager start error: %v", err)
	}
	defer debtManager.Stop()

	// 9. HTTP Server with embedded UI & Resilient Port Binding
	log.Println("[Init] Initializing HTTP Server...")
	webFS := web.GetFS()
	srv := server.NewServer(store, dbMgr, aiAgent, waMgr, tgMgr, cronManager, hub, webFS)
	srv.SetDebtManager(debtManager)

	currentPort := *port
	var listener net.Listener
	var listenErr error

	// Try binding to port, if occupied try next ports (e.g. 3040, 3041, 3042...)
	for tries := 0; tries < 5; tries++ {
		listener, listenErr = net.Listen("tcp", fmt.Sprintf(":%d", currentPort))
		if listenErr == nil {
			break
		}
		currentPort++
	}

	if listenErr != nil {
		log.Printf("[Server] Failed to bind to any port: %v", listenErr)
		fmt.Printf("\n[ERROR] Could not start server because ports starting from %d are already in use by another application.\n", *port)
		fmt.Println("Press Enter to exit...")
		var dummy string
		_, _ = fmt.Scanln(&dummy)
		os.Exit(1)
	}

	httpServer := &http.Server{
		Handler: srv.Handler(),
	}

	// Launch HTTP Server in goroutine
	go func() {
		log.Printf("[Server] Dashboard running at: http://localhost:%d", currentPort)
		if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server serve failed: %v", err)
		}
	}()

	// 10. Automatically open browser
	dashboardURL := fmt.Sprintf("http://localhost:%d", currentPort)
	if !*noBrowser {
		go func() {
			time.Sleep(600 * time.Millisecond)
			openBrowser(dashboardURL)
		}()
	}

	// Graceful shutdown on Interrupt / SIGTERM
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	log.Println("\n[Shutdown] Shutting down Orvio AI gracefully...")
	if waMgr != nil {
		waMgr.Disconnect()
	}
	if tgMgr != nil {
		tgMgr.Stop()
	}
	cronManager.Stop()
	_ = httpServer.Close()
	log.Println("[Shutdown] Orvio AI stopped. Goodbye!")
}

// openBrowser opens the specified URL in the user's default browser
func openBrowser(url string) {
	var err error
	switch runtime.GOOS {
	case "windows":
		err = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		err = exec.Command("open", url).Start()
	default:
		err = exec.Command("xdg-open", url).Start()
	}
	if err != nil {
		log.Printf("[Browser] Could not open browser automatically: %v", err)
	} else {
		log.Printf("[Browser] Opened dashboard in browser: %s", url)
	}
}
