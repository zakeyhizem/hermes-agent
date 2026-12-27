package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/jchv/go-webview2"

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
	port := flag.Int("port", 3040, "Port for Hermes local web dashboard")
	dataDir := flag.String("data-dir", ".", "Directory for SQLite storage files")
	flag.Parse()

	// 1. Determine permanent working directory
	resolvedDataDir := *dataDir
	if resolvedDataDir == "." || resolvedDataDir == "" {
		if exePath, err := os.Executable(); err == nil {
			resolvedDataDir = filepath.Dir(exePath)
		}
	}
	_ = os.Chdir(resolvedDataDir)
	_ = os.MkdirAll(resolvedDataDir, 0755)

	targetPort := *port

	// 2. Check if a Hermes instance is already running on port 3040
	checkURL := fmt.Sprintf("http://localhost:%d/api/status", targetPort)
	client := &http.Client{Timeout: 500 * time.Millisecond}
	resp, checkErr := client.Get(checkURL)
	isAlreadyRunning := (checkErr == nil && resp.StatusCode == http.StatusOK)
	if resp != nil {
		_ = resp.Body.Close()
	}

	var httpServer *http.Server
	var waMgr *channels.WhatsAppManager
	var tgMgr *channels.TelegramManager
	var cronManager *scheduler.CronManager
	var debtManager *debt.Manager
	var store *memory.LocalStore
	var dbMgr *database.Manager

	if !isAlreadyRunning {
		// Find available port starting from targetPort
		var listener net.Listener
		var listenErr error
		for tries := 0; tries < 10; tries++ {
			listener, listenErr = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", targetPort))
			if listenErr == nil {
				break
			}
			targetPort++
		}

		if listenErr != nil {
			log.Fatalf("Failed to bind port: %v", listenErr)
		}

		mainDBPath := filepath.Join(resolvedDataDir, "hermes_data.db")
		waDBPath := filepath.Join(resolvedDataDir, "hermes_whatsapp.db")

		// 1. Local SQLite Store
		var err error
		store, err = memory.NewLocalStore(mainDBPath)
		if err != nil {
			log.Fatalf("Failed to init store: %v", err)
		}

		// 2. Database Manager
		dbMgr = database.NewManager()
		intro := database.NewIntrospector(dbMgr)

		if savedDBCfg, err := store.GetSetting("db_config"); err == nil && savedDBCfg != "" {
			var cfg database.DBConfig
			if err := json.Unmarshal([]byte(savedDBCfg), &cfg); err == nil {
				_ = dbMgr.Connect(cfg)
			}
		}

		// 3. WebSocket Hub
		hub := server.NewHub()
		go hub.Run()

		// 4. WhatsApp Manager
		waMgr, err = channels.NewWhatsAppManager(waDBPath)
		if err == nil {
			waMgr.SetOnStatusChange(func(status channels.WhatsAppStatus, qrURL string) {
				phoneFull, phoneLocal := waMgr.GetConnectedPhone()
				hub.Broadcast("whatsapp_status", map[string]interface{}{
					"status":      status,
					"qr":          qrURL,
					"phone":       phoneFull,
					"phone_local": phoneLocal,
				})
			})
			go func() {
				_ = waMgr.Start()
			}()
		}

		// 5. Telegram Manager
		tgMgr = channels.NewTelegramManager()
		if savedTGToken, err := store.GetSetting("telegram_token"); err == nil && savedTGToken != "" {
			_ = tgMgr.Start(savedTGToken)
		}

		// 6. AI Agent
		toolCtx := &agent.ToolContext{
			MemoryStore: store,
			DBManager:   dbMgr,
			Intro:       intro,
		}
		aiAgent := agent.NewAgent(toolCtx)

		if savedAICfg, err := store.GetSetting("ai_config"); err == nil && savedAICfg != "" {
			var cfg agent.AIConfig
			if err := json.Unmarshal([]byte(savedAICfg), &cfg); err == nil {
				aiAgent.SetConfig(cfg)
			}
		}

		// 7. Channel Router
		router := channels.NewRouter(store, waMgr, tgMgr, aiAgent)
		toolCtx.Sender = router

		// 8. Scheduler & Debt Follow-Up Manager
		cronManager = scheduler.NewCronManager(store, aiAgent, router)
		toolCtx.Scheduler = cronManager
		_ = cronManager.Start()

		debtManager = debt.NewManager(store, dbMgr, aiAgent, router)
		toolCtx.DebtManager = debtManager
		router.SetDebtHandler(debtManager)
		_ = debtManager.Start()

		// 9. HTTP Server with embedded UI
		webFS := web.GetFS()
		srv := server.NewServer(store, dbMgr, aiAgent, waMgr, tgMgr, cronManager, hub, webFS)
		srv.SetDebtManager(debtManager)

		httpServer = &http.Server{
			Handler: srv.Handler(),
		}

		go func() {
			if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
				log.Printf("Server exited: %v", err)
			}
		}()
	}

	// 3. Launch Native Windows Desktop Window (WebView2 Engine)
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title:  "Orvio AI | Enterprise Database AI Agent",
			Width:  1360,
			Height: 860,
			IconId: 1, // Uses icon from embedded rsrc_windows.syso
			Center: true,
		},
	})
	if w == nil {
		log.Fatalf("Failed to initialize WebView2 window.")
	}
	defer w.Destroy()

	w.SetSize(1360, 860, webview2.HintNone)
	w.Navigate(fmt.Sprintf("http://127.0.0.1:%d", targetPort))

	// Run native message loop (blocks until user closes the desktop window)
	w.Run()

	// 4. Graceful Cleanup when window is closed
	if httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(ctx)
	}
	if waMgr != nil {
		waMgr.Disconnect()
	}
	if tgMgr != nil {
		tgMgr.Stop()
	}
	if debtManager != nil {
		debtManager.Stop()
	}
	if cronManager != nil {
		cronManager.Stop()
	}
	if dbMgr != nil {
		dbMgr.Disconnect()
	}
	if store != nil {
		_ = store.Close()
	}
}
