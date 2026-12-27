package scheduler

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"hermes-agent/internal/agent"
	"hermes-agent/internal/channels"
	"hermes-agent/internal/memory"
)

type CronManager struct {
	mu       sync.Mutex
	cron     *cron.Cron
	entries  map[int64]cron.EntryID
	store    *memory.LocalStore
	agent    *agent.Agent
	router   *channels.Router
	running  bool
}

func NewCronManager(store *memory.LocalStore, ag *agent.Agent, router *channels.Router) *CronManager {
	return &CronManager{
		cron:    cron.New(cron.WithSeconds()), // supports standard 5-part or 6-part cron
		entries: make(map[int64]cron.EntryID),
		store:   store,
		agent:   ag,
		router:  router,
	}
}

func (cm *CronManager) Start() error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if cm.running {
		return nil
	}

	// Load existing enabled tasks from SQLite
	tasks, err := cm.store.GetAllScheduledTasks()
	if err != nil {
		return fmt.Errorf("failed to load scheduled tasks: %w", err)
	}

	for _, task := range tasks {
		if task.Enabled {
			cm.scheduleTaskInternal(task)
		}
	}

	cm.cron.Start()
	cm.running = true
	log.Printf("[Scheduler] Started with %d active jobs", len(cm.entries))
	return nil
}

func (cm *CronManager) Stop() {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if !cm.running {
		return
	}
	ctx := cm.cron.Stop()
	<-ctx.Done()
	cm.running = false
	log.Println("[Scheduler] Stopped")
}

// ScheduleTask implements agent.TaskScheduler
func (cm *CronManager) ScheduleTask(task memory.ScheduledTask) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	return cm.scheduleTaskInternal(task)
}

func (cm *CronManager) scheduleTaskInternal(task memory.ScheduledTask) error {
	// Remove existing entry if present
	if entryID, exists := cm.entries[task.ID]; exists {
		cm.cron.Remove(entryID)
		delete(cm.entries, task.ID)
	}

	// Handle standard cron or aliases like @hourly, @daily
	scheduleSpec := task.CronExpr
	// If 5 parts (standard UNIX cron e.g. "0 9 * * *"), prepend "0 " for robfig 6-part cron with seconds
	fields := len(splitWhitespace(scheduleSpec))
	if fields == 5 {
		scheduleSpec = "0 " + scheduleSpec
	}

	entryID, err := cm.cron.AddFunc(scheduleSpec, func() {
		cm.ExecuteTask(task)
	})
	if err != nil {
		log.Printf("[Scheduler] Failed to add cron '%s' for task %d: %v", scheduleSpec, task.ID, err)
		return err
	}

	cm.entries[task.ID] = entryID
	log.Printf("[Scheduler] Task '%s' (ID %d) scheduled with cron '%s'", task.Name, task.ID, scheduleSpec)
	return nil
}

func (cm *CronManager) RemoveTask(taskID int64) {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	if entryID, exists := cm.entries[taskID]; exists {
		cm.cron.Remove(entryID)
		delete(cm.entries, taskID)
	}
}

// ExecuteTask executes a single scheduled task immediately
func (cm *CronManager) ExecuteTask(task memory.ScheduledTask) {
	log.Printf("[Scheduler] Executing task: %s (ID: %d)", task.Name, task.ID)

	sessionID := fmt.Sprintf("scheduler:task_%d", task.ID)
	prompt := fmt.Sprintf("تقرير دوري مجدول بعنوان: %s.\nالمهمة المطلوبة:\n%s", task.Name, task.Prompt)

	reply, _, err := cm.agent.ProcessMessage(sessionID, prompt, nil)
	if err != nil {
		log.Printf("[Scheduler] Error executing task %d: %v", task.ID, err)
		reply = fmt.Sprintf("⚠️ فشل تنفيذ المهمة المجدولة '%s': %v", task.Name, err)
	}

	// Update last run
	_ = cm.store.UpdateTaskLastRun(task.ID, time.Now())

	// Dispatch result to recipient
	notification := fmt.Sprintf("🔔 *تنبيه تقرير دوري - Orvio AI*\n📋 المهمة: %s\n⏰ التوقيت: %s\n\n%s",
		task.Name, time.Now().Format("2006-01-02 15:04"), reply)

	switch task.Channel {
	case "whatsapp":
		if err := cm.router.SendWhatsApp(task.TargetRecipient, notification); err != nil {
			log.Printf("[Scheduler] Failed to send WhatsApp alert for task %d: %v", task.ID, err)
		}
	case "telegram":
		if err := cm.router.SendTelegram(task.TargetRecipient, notification); err != nil {
			log.Printf("[Scheduler] Failed to send Telegram alert for task %d: %v", task.ID, err)
		}
	default:
		log.Printf("[Scheduler] Unknown channel '%s' for task %d", task.Channel, task.ID)
	}
}

func splitWhitespace(s string) []string {
	var res []string
	var cur []rune
	for _, r := range s {
		if r == ' ' || r == '\t' {
			if len(cur) > 0 {
				res = append(res, string(cur))
				cur = nil
			}
		} else {
			cur = append(cur, r)
		}
	}
	if len(cur) > 0 {
		res = append(res, string(cur))
	}
	return res
}
