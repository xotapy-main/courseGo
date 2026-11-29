package finish

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel/metric"

	api "github.com/xotapy-main/courseGo/internal/generated"
	"github.com/xotapy-main/courseGo/internal/http/domainerror"
)

// Handler is an exported symbol.
type Handler struct {
	uc             usecase
	logger         *slog.Logger
	tripsCompleted metric.Int64Counter
}

// New creates a new trip finish handler.
func New(uc usecase, logger *slog.Logger, tripsCompleted metric.Int64Counter) *Handler {
	return &Handler{
		uc:             uc,
		logger:         logger,
		tripsCompleted: tripsCompleted,
	}
}

// Handle is an exported symbol.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	res, err := h.uc.Execute(r.Context(), tripID)
	if err != nil {
		domainerror.Write(w, r, err)
		return
	}

	if h.tripsCompleted != nil {
		h.tripsCompleted.Add(r.Context(), 1)
	}
	h.logger.InfoContext(r.Context(), "trip completed", slog.String("trip_id", res.ID.String()))

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(toAPITrip(res))
}
