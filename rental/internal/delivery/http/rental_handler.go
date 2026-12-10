package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"lab5/auth"

	"rental-service/internal/domain"
	"rental-service/internal/usecase"
)

type RentalHandler struct {
	usecase *usecase.RentalUsecase
}

func NewRentalHandler(usecase *usecase.RentalUsecase) *RentalHandler {
	return &RentalHandler{usecase: usecase}
}

func (h *RentalHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateRentalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	dateFrom, err := time.Parse(domain.DateLayout, req.DateFrom)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid dateFrom")
		return
	}
	dateTo, err := time.Parse(domain.DateLayout, req.DateTo)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid dateTo")
		return
	}

	rental, err := h.usecase.Create(r.Context(), domain.Rental{
		RentalUID:  req.RentalUID,
		Username:   auth.Subject(r.Context()),
		PaymentUID: req.PaymentUID,
		CarUID:     req.CarUID,
		DateFrom:   dateFrom,
		DateTo:     dateTo,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, toRentalResponse(rental))
}

func (h *RentalHandler) ListByUsername(w http.ResponseWriter, r *http.Request) {
	username := auth.Subject(r.Context())
	if username == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	rentals, err := h.usecase.ListByUsername(r.Context(), username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, toRentalResponses(rentals))
}

func (h *RentalHandler) GetByUID(w http.ResponseWriter, r *http.Request) {
	rentalUID := r.PathValue("rentalUid")
	rental, err := h.usecase.GetByUID(r.Context(), rentalUID)
	if errors.Is(err, domain.ErrRentalNotFound) {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if rental.Username != auth.Subject(r.Context()) {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}

	writeJSON(w, http.StatusOK, toRentalResponse(rental))
}

func (h *RentalHandler) Finish(w http.ResponseWriter, r *http.Request) {
	rentalUID := r.PathValue("rentalUid")
	owned, ownershipErr := h.usecase.GetByUID(r.Context(), rentalUID)
	if errors.Is(ownershipErr, domain.ErrRentalNotFound) || (ownershipErr == nil && owned.Username != auth.Subject(r.Context())) {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if ownershipErr != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	rental, err := h.usecase.Finish(r.Context(), rentalUID)
	if errors.Is(err, domain.ErrRentalNotFound) {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, toRentalResponse(rental))
}

func (h *RentalHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	rentalUID := r.PathValue("rentalUid")
	owned, ownershipErr := h.usecase.GetByUID(r.Context(), rentalUID)
	if errors.Is(ownershipErr, domain.ErrRentalNotFound) || (ownershipErr == nil && owned.Username != auth.Subject(r.Context())) {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if ownershipErr != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	rental, err := h.usecase.Cancel(r.Context(), rentalUID)
	if errors.Is(err, domain.ErrRentalNotFound) {
		writeError(w, http.StatusNotFound, "rental not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, toRentalResponse(rental))
}
