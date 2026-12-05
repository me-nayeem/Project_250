package admin

import (
	"net/http"
	"strings"

	"study-tracker/internal/apperr"
	"study-tracker/internal/audit"
	"study-tracker/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /admin/users/role", h.changeRole)
	mux.HandleFunc("POST /admin/users/active", h.setActive)
	mux.HandleFunc("GET /admin/users", h.searchStaffUsers)
	mux.HandleFunc("GET /admin/audit-log", h.auditLog)
	mux.HandleFunc("GET /manager/students", h.searchStudents)
}

type okResponse struct {
	Success bool `json:"success"`
}

type changeRoleInput struct {
	ActorID string `json:"actorId"`
	UserID  string `json:"userId"`
	NewRole string `json:"newRole"`
}

type setActiveInput struct {
	ActorID  string `json:"actorId"`
	UserID   string `json:"userId"`
	IsActive *bool  `json:"isActive"`
}

func (h *Handler) changeRole(w http.ResponseWriter, r *http.Request) {
	var in changeRoleInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.ChangeUserRole(r.Context(), in.ActorID, in.UserID, in.NewRole); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, okResponse{Success: true})
}

func (h *Handler) setActive(w http.ResponseWriter, r *http.Request) {
	var in setActiveInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if in.IsActive == nil {
		httpx.WriteError(w, apperr.BadRequest("isActive is required."))
		return
	}
	if err := h.svc.SetUserActive(r.Context(), in.ActorID, in.UserID, *in.IsActive); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, okResponse{Success: true})
}

type staffUsersResponse struct {
	Success bool `json:"success"`
	StaffUsersPage
}

func (h *Handler) searchStaffUsers(w http.ResponseWriter, r *http.Request) {
	page, err := h.svc.SearchStaffUsers(r.Context(), strings.TrimSpace(r.URL.Query().Get("q")), httpx.QueryPage(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, staffUsersResponse{Success: true, StaffUsersPage: page})
}

type studentsResponse struct {
	Success bool `json:"success"`
	StudentsPage
}

func (h *Handler) searchStudents(w http.ResponseWriter, r *http.Request) {
	page, err := h.svc.SearchStudentsForManagement(r.Context(), strings.TrimSpace(r.URL.Query().Get("q")), httpx.QueryPage(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, studentsResponse{Success: true, StudentsPage: page})
}

type auditLogResponse struct {
	Success bool `json:"success"`
	audit.Page
}

func (h *Handler) auditLog(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := audit.List(r.Context(), h.svc.pool, audit.Filter{
		EntityType: q.Get("entityType"),
		Action:     q.Get("action"),
		Page:       httpx.QueryPage(r),
	})
	if err != nil {
		httpx.WriteError(w, apperr.FromDB(err, "audit log"))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, auditLogResponse{Success: true, Page: page})
}
