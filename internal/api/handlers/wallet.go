package handlers

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/likhitha-m/wallet/internal/api/services"
	"github.com/likhitha-m/wallet/internal/api/types"
)

type Wallet struct {
	service *services.Wallet
}

func NewWallet(service *services.Wallet) *Wallet {
	return &Wallet{service: service}
}

func (h *Wallet) Create(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil || len(bytes.TrimSpace(body)) != 0 {
		writeError(w, http.StatusBadRequest, "account creation expects an empty body")
		return
	}
	a, err := h.service.Create(r.Context(), key)
	respond(w, http.StatusCreated, a, err)
}

func (h *Wallet) Balance(w http.ResponseWriter, r *http.Request) {
	id, ok := accountID(w, r)
	if !ok {
		return
	}
	a, err := h.service.Balance(r.Context(), id)
	respond(w, http.StatusOK, a, err)
}

func (h *Wallet) Deposit(w http.ResponseWriter, r *http.Request) {
	id, ok := accountID(w, r)
	if !ok {
		return
	}
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	var req types.DepositRequest
	if !decode(w, r, &req) {
		return
	}
	a, err := h.service.Deposit(r.Context(), key, id, req)
	respond(w, http.StatusOK, a, err)
}

func (h *Wallet) Transfer(w http.ResponseWriter, r *http.Request) {
	key, ok := idempotencyKey(w, r)
	if !ok {
		return
	}
	var req types.TransferRequest
	if !decode(w, r, &req) {
		return
	}
	result, err := h.service.Transfer(r.Context(), key, req)
	respond(w, http.StatusOK, result, err)
}

func accountID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "account ID must be a positive integer")
		return 0, false
	}
	return id, true
}

func idempotencyKey(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.Header.Values("Idempotency-Key")
	key := r.Header.Get("Idempotency-Key")
	if len(values) > 1 || (len(values) == 1 && strings.TrimSpace(key) == "") || len(key) > 128 {
		writeError(w, http.StatusBadRequest, "provide one nonempty Idempotency-Key of at most 128 bytes")
		return "", false
	}
	return key, true
}

func decode(w http.ResponseWriter, r *http.Request, dest any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "expected a single JSON object with integer fields")
		return false
	}
	return true
}

func respond(w http.ResponseWriter, status int, value any, err error) {
	switch err {
	case nil:
		writeJSON(w, status, value)
	case services.ErrInvalidAmount, services.ErrInvalidTransfer:
		writeError(w, http.StatusBadRequest, err.Error())
	case services.ErrAccountNotFound, services.ErrSourceNotFound, services.ErrDestinationNotFound:
		writeError(w, http.StatusNotFound, err.Error())
	case services.ErrInsufficientFunds, services.ErrBalanceLimit, services.ErrKeyReused:
		writeError(w, http.StatusConflict, err.Error())
	default:
		log.Printf("wallet: %v", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
