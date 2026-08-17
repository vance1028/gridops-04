package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"ejina-gridops/internal/domain"
	"ejina-gridops/internal/service"
)

// Handler holds all HTTP handler methods.
type Handler struct {
	svc *service.Service
}

// NewHandler creates a Handler bound to the given service.
func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

// apiResponse is the standard JSON envelope.
type apiResponse struct {
	OK    bool        `json:"ok"`
	Data  interface{} `json:"data,omitempty"`
	Error *apiError   `json:"error,omitempty"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeOK(w http.ResponseWriter, v interface{}) {
	writeJSON(w, http.StatusOK, apiResponse{OK: true, Data: v})
}

func writeCreated(w http.ResponseWriter, v interface{}) {
	writeJSON(w, http.StatusCreated, apiResponse{OK: true, Data: v})
}

func writeErr(w http.ResponseWriter, err error) {
	status, code := errorStatus(err)
	log.Printf("request error: %v", err)
	writeJSON(w, status, apiResponse{
		OK:    false,
		Error: &apiError{Code: code, Message: err.Error()},
	})
}

func errorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "NOT_FOUND"
	case errors.Is(err, domain.ErrInvalidTransition):
		return http.StatusConflict, "INVALID_STATE"
	case errors.Is(err, domain.ErrAlreadyExists):
		return http.StatusConflict, "ALREADY_EXISTS"
	case errors.Is(err, domain.ErrInvalidArgument):
		return http.StatusBadRequest, "INVALID_ARGUMENT"
	case errors.Is(err, service.ErrInsufficientParts):
		return http.StatusBadRequest, "INSUFFICIENT_PARTS"
	case errors.Is(err, service.ErrCabinLocked):
		return http.StatusConflict, "CABIN_LOCKED"
	case errors.Is(err, service.ErrReviewFailed):
		return http.StatusBadRequest, "REVIEW_FAILED"
	case errors.Is(err, service.ErrTeamNotAssigned):
		return http.StatusForbidden, "TEAM_NOT_ASSIGNED"
	case errors.Is(err, service.ErrNoIdleTeam):
		return http.StatusServiceUnavailable, "NO_IDLE_TEAM"
	case errors.Is(err, service.ErrLoadSwitchTimeout):
		return http.StatusConflict, "LOAD_SWITCH_TIMEOUT"
	default:
		return http.StatusInternalServerError, "INTERNAL_ERROR"
	}
}

func parseJSON(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	return nil
}

func pathID(r *http.Request) string {
	return r.PathValue("id")
}

// --- Equipment ---

type createEquipmentReq struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Type             string     `json:"type"`
	Lat              float64    `json:"lat"`
	Lng              float64    `json:"lng"`
	CabinNumber      string     `json:"cabin_number"`
	LastCalibratedAt *time.Time `json:"last_calibrated_at"`
}

func (h *Handler) RegisterEquipment(w http.ResponseWriter, r *http.Request) {
	var req createEquipmentReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	eq, err := h.svc.RegisterEquipment(service.RegisterEquipmentInput{
		ID: req.ID, Name: req.Name, Type: domain.EquipmentType(req.Type),
		Lat: req.Lat, Lng: req.Lng, CabinNumber: req.CabinNumber,
		LastCalibratedAt: req.LastCalibratedAt,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeCreated(w, eq)
}

func (h *Handler) ListEquipment(w http.ResponseWriter, r *http.Request) {
	writeOK(w, h.svc.ListEquipment())
}

// --- Teams ---

type createTeamReq struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Type string  `json:"type"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
}

func (h *Handler) RegisterTeam(w http.ResponseWriter, r *http.Request) {
	var req createTeamReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	t, err := h.svc.RegisterTeam(service.RegisterTeamInput{
		ID: req.ID, Name: req.Name, Type: domain.TeamType(req.Type),
		Lat: req.Lat, Lng: req.Lng,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeCreated(w, t)
}

func (h *Handler) ListTeams(w http.ResponseWriter, r *http.Request) {
	writeOK(w, h.svc.ListTeams())
}

// --- Parts ---

type registerPartsReq struct {
	Cabin string `json:"cabin"`
	Part  string `json:"part"`
	Count int    `json:"count"`
}

func (h *Handler) RegisterParts(w http.ResponseWriter, r *http.Request) {
	var req registerPartsReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := h.svc.RegisterParts(req.Cabin, req.Part, req.Count); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]interface{}{"cabin": req.Cabin, "part": req.Part, "count": req.Count})
}

func (h *Handler) PartsSnapshot(w http.ResponseWriter, r *http.Request) {
	writeOK(w, h.svc.PartsSnapshot())
}

// --- Work Orders ---

type createWorkOrderReq struct {
	EquipmentID          string  `json:"equipment_id"`
	FaultType            string  `json:"fault_type"`
	VoltageDeviationPct  float64 `json:"voltage_deviation_pct"`
	TemperatureExcess    float64 `json:"temperature_excess"`
	CommInterruptMinutes int     `json:"comm_interrupt_minutes"`
	Description          string  `json:"description"`
	RequestID            string  `json:"request_id"`
}

func (h *Handler) CreateWorkOrder(w http.ResponseWriter, r *http.Request) {
	var req createWorkOrderReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	wo, err := h.svc.CreateWorkOrder(service.CreateWorkOrderInput{
		EquipmentID:          req.EquipmentID,
		FaultType:            domain.FaultType(req.FaultType),
		VoltageDeviationPct:  req.VoltageDeviationPct,
		TemperatureExcess:    req.TemperatureExcess,
		CommInterruptMinutes: req.CommInterruptMinutes,
		Description:          req.Description,
		RequestID:            req.RequestID,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeCreated(w, wo)
}

func (h *Handler) ListWorkOrders(w http.ResponseWriter, r *http.Request) {
	writeOK(w, h.svc.ListWorkOrders())
}

func (h *Handler) GetWorkOrder(w http.ResponseWriter, r *http.Request) {
	wo, err := h.svc.GetWorkOrder(pathID(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, wo)
}

type acceptReq struct {
	TeamID string `json:"team_id"`
}

func (h *Handler) AcceptWorkOrder(w http.ResponseWriter, r *http.Request) {
	var req acceptReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := h.svc.AcceptWorkOrder(pathID(r), req.TeamID); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]string{"status": "accepted"})
}

type collectPartsReq struct {
	TeamID string         `json:"team_id"`
	Parts  map[string]int `json:"parts"`
}

func (h *Handler) CollectParts(w http.ResponseWriter, r *http.Request) {
	var req collectPartsReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := h.svc.CollectParts(pathID(r), req.TeamID, req.Parts); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]string{"status": "parts_collected"})
}

type startDisposalReq struct {
	TeamID string `json:"team_id"`
}

func (h *Handler) StartDisposal(w http.ResponseWriter, r *http.Request) {
	var req startDisposalReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := h.svc.StartDisposal(pathID(r), req.TeamID); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]string{"status": "disposing"})
}

type submitDataReq struct {
	TeamID             string `json:"team_id"`
	DetectionData      string `json:"detection_data"`
	DisposalConclusion string `json:"disposal_conclusion"`
}

func (h *Handler) SubmitData(w http.ResponseWriter, r *http.Request) {
	var req submitDataReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := h.svc.SubmitData(pathID(r), req.TeamID, req.DetectionData, req.DisposalConclusion); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]string{"status": "data_submitted"})
}

type reviewReq struct {
	Approved bool   `json:"approved"`
	Notes    string `json:"notes"`
}

func (h *Handler) ReviewWorkOrder(w http.ResponseWriter, r *http.Request) {
	var req reviewReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := h.svc.ReviewWorkOrder(pathID(r), req.Approved, req.Notes); err != nil {
		writeErr(w, err)
		return
	}
	status := "reviewed"
	if !req.Approved {
		status = "rejected_for_rework"
	}
	writeOK(w, map[string]string{"status": status})
}

func (h *Handler) CloseWorkOrder(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.CloseWorkOrder(pathID(r)); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]string{"status": "closed"})
}

type failRepairReq struct {
	Reason string `json:"reason"`
}

func (h *Handler) FailRepair(w http.ResponseWriter, r *http.Request) {
	var req failRepairReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	review, err := h.svc.FailRepair(pathID(r), req.Reason)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeCreated(w, review)
}

type switchLoadReq struct {
	BackupUnitID string `json:"backup_unit_id"`
}

func (h *Handler) SwitchLoad(w http.ResponseWriter, r *http.Request) {
	var req switchLoadReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if err := h.svc.SwitchLoad(pathID(r), req.BackupUnitID); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]string{"status": "load_switched"})
}

// --- Black Start ---

type startDrillReq struct {
	CabinNumber string `json:"cabin_number"`
}

func (h *Handler) StartDrill(w http.ResponseWriter, r *http.Request) {
	var req startDrillReq
	if err := parseJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	drill, err := h.svc.StartDrill(req.CabinNumber)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeCreated(w, drill)
}

func (h *Handler) StopDrill(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("drill_id")
	if id == "" {
		id = pathID(r)
	}
	if err := h.svc.StopDrill(id); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]string{"status": "drill_stopped"})
}

// --- Misc ---

func (h *Handler) ListDrills(w http.ResponseWriter, r *http.Request) {
	writeOK(w, h.svc.ListDrills())
}

func (h *Handler) ListNotifications(w http.ResponseWriter, r *http.Request) {
	writeOK(w, h.svc.ListNotifications())
}

func (h *Handler) CalibrationPlan(w http.ResponseWriter, r *http.Request) {
	writeOK(w, h.svc.CalibrationPlan(time.Now()))
}

func (h *Handler) DailyReport(w http.ResponseWriter, r *http.Request) {
	writeOK(w, h.svc.DailyReport(time.Now()))
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]string{"status": "ok"})
}

// MethodOverride is middleware that allows clients to send POST with a
// _method=DELETE query parameter for environments that don't support all
// HTTP verbs.
func MethodOverride(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if m := r.URL.Query().Get("_method"); m != "" {
				r.Method = strings.ToUpper(m)
			}
		}
		next.ServeHTTP(w, r)
	})
}
