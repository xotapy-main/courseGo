package create

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	domaintrip "github.com/xotapy-main/courseGo/internal/domain/trip"
	api "github.com/xotapy-main/courseGo/internal/generated"
	"github.com/xotapy-main/courseGo/internal/http/domainerror"
)

// Handler is an exported symbol.
type Handler struct {
	uc           usecase
	logger       *slog.Logger
	tripsCreated metric.Int64Counter
}

// New creates a new trip creation handler.
func New(uc usecase, logger *slog.Logger, tripsCreated metric.Int64Counter) *Handler {
	return &Handler{
		uc:           uc,
		logger:       logger,
		tripsCreated: tripsCreated,
	}
}

type rawPoint struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type rawCreateTripRequest struct {
	UserID     *uuid.UUID `json:"user_id"`
	DriverID   *uuid.UUID `json:"driver_id"`
	StartPoint *rawPoint  `json:"start_point"`
	EndPoint   *rawPoint  `json:"end_point"`
	Price      *int64     `json:"price"`
}

// Handle is an exported symbol.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request, _ api.CreateTripParams) {
	var raw rawCreateTripRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		domainerror.Write(w, r, domaintrip.NewValidationError("body", err.Error()))
		return
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		domainerror.Write(w, r, domaintrip.NewValidationError("body", "unexpected trailing data"))
		return
	}
	if raw.UserID == nil || raw.DriverID == nil || raw.Price == nil ||
		raw.StartPoint == nil || raw.StartPoint.Latitude == nil || raw.StartPoint.Longitude == nil ||
		raw.EndPoint == nil || raw.EndPoint.Latitude == nil || raw.EndPoint.Longitude == nil {
		domainerror.Write(w, r, domaintrip.NewValidationError("body", "missing required fields"))
		return
	}

	req := api.CreateTripJSONRequestBody{
		UserId:   *raw.UserID,
		DriverId: *raw.DriverID,
		StartPoint: api.Coordinates{
			Latitude:  *raw.StartPoint.Latitude,
			Longitude: *raw.StartPoint.Longitude,
		},
		EndPoint: api.Coordinates{
			Latitude:  *raw.EndPoint.Latitude,
			Longitude: *raw.EndPoint.Longitude,
		},
		Price: *raw.Price,
	}
	res, err := h.uc.Execute(r.Context(), toUsecaseRequest(req))
	if err != nil {
		domainerror.Write(w, r, err)
		return
	}

	if h.tripsCreated != nil {
		h.tripsCreated.Add(r.Context(), 1)
	}
	h.logger.InfoContext(r.Context(), "trip created", slog.String("trip_id", res.ID.String()))

	w.Header().Set("Location", fmt.Sprintf("/api/v1/trips/%s", res.ID))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(ToAPITrip(res))
}
