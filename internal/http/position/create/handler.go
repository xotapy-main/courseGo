package create

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/metric"

	domaintrip "github.com/xotapy-main/courseGo/internal/domain/trip"
	api "github.com/xotapy-main/courseGo/internal/generated"
	"github.com/xotapy-main/courseGo/internal/http/domainerror"
	"github.com/xotapy-main/courseGo/internal/model"
	ucposcreate "github.com/xotapy-main/courseGo/internal/usecase/position/create"
)

// Handler is an exported symbol.
type Handler struct {
	uc             usecase
	logger         *slog.Logger
	positionsSaved metric.Int64Counter
}

// New creates a new position creation handler.
func New(uc usecase, logger *slog.Logger, positionsSaved metric.Int64Counter) *Handler {
	return &Handler{
		uc:             uc,
		logger:         logger,
		positionsSaved: positionsSaved,
	}
}

type rawCoordinates struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type rawCreatePositionRequest struct {
	Coordinates *rawCoordinates `json:"coordinates"`
	RecordedAt  *time.Time      `json:"recorded_at"`
}

// Handle is an exported symbol.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	var raw rawCreatePositionRequest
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

	if raw.Coordinates == nil {
		domainerror.Write(w, r, domaintrip.NewValidationError("coordinates", "is required"))
		return
	}
	if raw.Coordinates.Latitude == nil {
		domainerror.Write(w, r, domaintrip.NewValidationError("coordinates.latitude", "is required"))
		return
	}
	if raw.Coordinates.Longitude == nil {
		domainerror.Write(w, r, domaintrip.NewValidationError("coordinates.longitude", "is required"))
		return
	}
	if raw.RecordedAt == nil {
		domainerror.Write(w, r, domaintrip.NewValidationError("recorded_at", "is required"))
		return
	}

	req := ucposcreate.Request{
		TripID: tripID,
		Coordinates: model.Point{
			Latitude:  *raw.Coordinates.Latitude,
			Longitude: *raw.Coordinates.Longitude,
		},
		RecordedAt: *raw.RecordedAt,
	}

	res, err := h.uc.Execute(r.Context(), req)
	if err != nil {
		domainerror.Write(w, r, err)
		return
	}

	if h.positionsSaved != nil {
		h.positionsSaved.Add(r.Context(), 1)
	}
	h.logger.InfoContext(r.Context(), "trip position saved",
		slog.String("trip_id", res.TripID.String()),
		slog.Int64("position_id", res.ID),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(toAPIPosition(res))
}
