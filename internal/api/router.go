package api

import (
	"net/http"

	"ejina-gridops/internal/service"
)

// NewRouter builds the HTTP mux with all API routes.
func NewRouter(svc *service.Service) http.Handler {
	h := NewHandler(svc)
	mux := http.NewServeMux()

	// Health.
	mux.HandleFunc("GET /health", h.Health)

	// Equipment.
	mux.HandleFunc("POST /api/v1/equipment", h.RegisterEquipment)
	mux.HandleFunc("GET /api/v1/equipment", h.ListEquipment)

	// Teams.
	mux.HandleFunc("POST /api/v1/teams", h.RegisterTeam)
	mux.HandleFunc("GET /api/v1/teams", h.ListTeams)

	// Parts.
	mux.HandleFunc("POST /api/v1/parts", h.RegisterParts)
	mux.HandleFunc("GET /api/v1/parts", h.PartsSnapshot)

	// Work orders.
	mux.HandleFunc("POST /api/v1/workorders", h.CreateWorkOrder)
	mux.HandleFunc("GET /api/v1/workorders", h.ListWorkOrders)
	mux.HandleFunc("GET /api/v1/workorders/{id}", h.GetWorkOrder)
	mux.HandleFunc("POST /api/v1/workorders/{id}/accept", h.AcceptWorkOrder)
	mux.HandleFunc("POST /api/v1/workorders/{id}/parts", h.CollectParts)
	mux.HandleFunc("POST /api/v1/workorders/{id}/dispose", h.StartDisposal)
	mux.HandleFunc("POST /api/v1/workorders/{id}/submit", h.SubmitData)
	mux.HandleFunc("POST /api/v1/workorders/{id}/review", h.ReviewWorkOrder)
	mux.HandleFunc("POST /api/v1/workorders/{id}/close", h.CloseWorkOrder)
	mux.HandleFunc("POST /api/v1/workorders/{id}/fail", h.FailRepair)
	mux.HandleFunc("POST /api/v1/workorders/{id}/switch-load", h.SwitchLoad)

	// Black start drills.
	mux.HandleFunc("POST /api/v1/drills", h.StartDrill)
	mux.HandleFunc("GET /api/v1/drills", h.ListDrills)
	mux.HandleFunc("POST /api/v1/drills/{drill_id}/stop", h.StopDrill)

	// Notifications.
	mux.HandleFunc("GET /api/v1/notifications", h.ListNotifications)

	// Calibration plan and the dispatch office's daily report.
	mux.HandleFunc("GET /api/v1/calibration", h.CalibrationPlan)
	mux.HandleFunc("GET /api/v1/report", h.DailyReport)

	return MethodOverride(mux)
}
