package handlers

import (
	"log/slog"
	"net/http"

	"github.com/eklavyakiit/go-boilerplate/internal/middleware"
	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/eklavyakiit/go-boilerplate/internal/services"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
)

type Auth struct {
	Service *services.Auth
	Log     *slog.Logger
}

func (h Auth) Register(w http.ResponseWriter, r *http.Request) {
	var input models.Credentials
	if err := utils.DecodeJSON(r, &input); err != nil {
		utils.WriteError(w, r, h.Log, err)
		return
	}
	user, err := h.Service.Register(r.Context(), input)
	if err != nil {
		utils.WriteError(w, r, h.Log, err)
		return
	}
	_ = utils.WriteJSON(w, 201, user)
}
func (h Auth) Login(w http.ResponseWriter, r *http.Request) {
	var input models.Credentials
	if err := utils.DecodeJSON(r, &input); err != nil {
		utils.WriteError(w, r, h.Log, err)
		return
	}
	session, err := h.Service.Login(r.Context(), input)
	if err != nil {
		utils.WriteError(w, r, h.Log, err)
		return
	}
	_ = utils.WriteJSON(w, 200, session)
}
func (h Auth) Refresh(w http.ResponseWriter, r *http.Request) {
	var input models.RefreshRequest
	if err := utils.DecodeJSON(r, &input); err != nil {
		utils.WriteError(w, r, h.Log, err)
		return
	}
	session, err := h.Service.Refresh(r.Context(), input.RefreshToken)
	if err != nil {
		utils.WriteError(w, r, h.Log, err)
		return
	}
	_ = utils.WriteJSON(w, 200, session)
}
func (h Auth) Logout(w http.ResponseWriter, r *http.Request) {
	var input models.RefreshRequest
	if err := utils.DecodeJSON(r, &input); err != nil {
		utils.WriteError(w, r, h.Log, err)
		return
	}
	if err := h.Service.Logout(r.Context(), input.RefreshToken); err != nil {
		utils.WriteError(w, r, h.Log, err)
		return
	}
	w.WriteHeader(204)
}
func (h Auth) Me(w http.ResponseWriter, r *http.Request) {
	user, err := h.Service.Profile(r.Context(), middleware.UserID(r.Context()))
	if err != nil {
		utils.WriteError(w, r, h.Log, err)
		return
	}
	_ = utils.WriteJSON(w, 200, user)
}
