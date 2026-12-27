package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"hermes-agent/internal/debt"
	"hermes-agent/internal/memory"
)

func (s *Server) SetDebtManager(dm *debt.Manager) {
	s.debtMgr = dm
}

func (s *Server) registerDebtRoutes() {
	s.mux.HandleFunc("/api/debt/campaigns", s.handleDebtCampaigns)
	s.mux.HandleFunc("/api/debt/campaign", s.handleDebtCampaignDetail)
	s.mux.HandleFunc("/api/debt/campaign/approve", s.handleDebtCampaignApprove)
	s.mux.HandleFunc("/api/debt/campaign/action", s.handleDebtCampaignAction)
	s.mux.HandleFunc("/api/debt/target/status", s.handleDebtTargetStatus)
	s.mux.HandleFunc("/api/debt/target/history", s.handleDebtTargetHistory)
}

func (s *Server) handleDebtCampaigns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireUser(w, r); u == nil {
		return
	}
	campaigns, err := s.store.ListDebtCampaigns()
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, campaigns)
}

func (s *Server) handleDebtCampaignDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireUser(w, r); u == nil {
		return
	}
	idStr := r.URL.Query().Get("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id <= 0 {
		jsonError(w, http.StatusBadRequest, "معرف الحملة غير صالح")
		return
	}
	c, targets, err := s.store.GetDebtCampaign(id)
	if err != nil {
		jsonError(w, http.StatusNotFound, "الحملة غير موجودة")
		return
	}
	report := ""
	if s.debtMgr != nil {
		report, _ = s.debtMgr.BuildManagerReport(id)
	}
	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"campaign": c,
		"targets":  targets,
		"report":   report,
	})
}

func (s *Server) handleDebtCampaignApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}
	if s.debtMgr == nil {
		jsonError(w, http.StatusServiceUnavailable, "محرك متابعة المديونيات غير مهيأ")
		return
	}
	var req struct {
		ID              int64  `json:"id"`
		CronExpr        string `json:"cron_expr"`
		MessageTemplate string `json:"message_template"`
		AdminPhone      string `json:"admin_phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID <= 0 {
		jsonError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	if err := s.debtMgr.ApproveAndStart(req.ID, req.CronExpr, req.MessageTemplate, req.AdminPhone); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم اعتماد الحملة وبدء المراسلة والجدولة اليومية بنجاح"})
}

func (s *Server) handleDebtCampaignAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}
	if s.debtMgr == nil {
		jsonError(w, http.StatusServiceUnavailable, "محرك متابعة المديونيات غير مهيأ")
		return
	}
	var req struct {
		ID     int64  `json:"id"`
		Action string `json:"action"` // pause, resume, cancel, run_now, send_report, delete
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID <= 0 {
		jsonError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}

	switch req.Action {
	case "pause":
		if err := s.debtMgr.PauseCampaign(req.ID); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonResponse(w, http.StatusOK, map[string]string{"message": "تم إيقاف الحملة مؤقتاً"})
	case "resume":
		if err := s.debtMgr.ResumeCampaign(req.ID); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonResponse(w, http.StatusOK, map[string]string{"message": "تم استئناف الحملة اليومية"})
	case "cancel":
		if err := s.debtMgr.CancelCampaign(req.ID); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonResponse(w, http.StatusOK, map[string]string{"message": "تم إلغاء الحملة"})
	case "run_now":
		s.debtMgr.RunNow(req.ID)
		jsonResponse(w, http.StatusOK, map[string]string{"message": "بدأت دورة المراسلة والمتابعة الآن"})
	case "send_report":
		if err := s.debtMgr.SendManagerReport(req.ID); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonResponse(w, http.StatusOK, map[string]string{"message": "تم إرسال تقرير الوعود بالسداد إلى واتساب المدير"})
	case "delete":
		if err := s.debtMgr.DeleteCampaign(req.ID); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		jsonResponse(w, http.StatusOK, map[string]string{"message": "تم حذف الحملة"})
	default:
		jsonError(w, http.StatusBadRequest, "إجراء غير معروف")
	}
}

func (s *Server) handleDebtTargetStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireAdmin(w, r); u == nil {
		return
	}
	if s.debtMgr == nil {
		jsonError(w, http.StatusServiceUnavailable, "محرك متابعة المديونيات غير مهيأ")
		return
	}
	var req struct {
		TargetID int64  `json:"target_id"`
		Status   string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TargetID <= 0 || req.Status == "" {
		jsonError(w, http.StatusBadRequest, "بيانات غير صالحة")
		return
	}
	if err := s.debtMgr.UpdateTargetStatus(req.TargetID, req.Status); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	jsonResponse(w, http.StatusOK, map[string]string{"message": "تم تحديث حالة العميل بنجاح"})
}

func (s *Server) handleDebtTargetHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	if u := s.requireUser(w, r); u == nil {
		return
	}

	targetIDStr := r.URL.Query().Get("target_id")
	targetID, err := strconv.ParseInt(targetIDStr, 10, 64)
	if err != nil || targetID <= 0 {
		jsonError(w, http.StatusBadRequest, "معرف العميل غير صالح")
		return
	}

	c, t, err := s.store.GetDebtTargetByID(targetID)
	if err != nil {
		jsonError(w, http.StatusNotFound, "بيانات العميل غير موجودة")
		return
	}

	msgs, err := s.store.GetChatHistory(memory.DebtCustomerSessionID(c.ID, t.ID), 500)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if msgs == nil {
		msgs = []memory.ChatMessage{}
	}

	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"campaign": c,
		"target":   t,
		"messages": msgs,
	})
}
