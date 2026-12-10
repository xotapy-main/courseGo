package list

import (
	"encoding/json"
	"net/http"

	api "github.com/xotapy-main/courseGo/internal/generated"
	"github.com/xotapy-main/courseGo/internal/http/domainerror"
)

// Handler is an exported symbol.
type Handler struct {
	uc usecase
}

// New creates a new position list handler.
func New(uc usecase) *Handler {
	return &Handler{uc: uc}
}

// Handle is an exported symbol.
func (h *Handler) Handle(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	positions, err := h.uc.Execute(r.Context(), tripID)
	if err != nil {
		domainerror.Write(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(toAPIPositionList(positions))
}
