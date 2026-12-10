package core

import (
	"net/http"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func (h handlers) aiSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := h.app.User(w, r)
	if !ok {
		return
	}
	keys := h.app.DeepSeekKeys
	var configured bool
	if keys != nil {
		var err error
		configured, err = keys.Configured(r.Context(), userID)
		if err != nil {
			platform.InternalError(w, err)
			return
		}
	}
	platform.JSON(w, http.StatusOK, map[string]bool{
		"requiresKey": keys != nil, "configured": configured, "vectorEnabled": h.app.VectorEnabled,
	})
}

func (h handlers) saveDeepSeekKey(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := h.app.User(w, r)
	if !ok {
		return
	}
	keys := h.app.DeepSeekKeys
	if keys == nil {
		platform.Error(w, http.StatusForbidden, "当前实例未启用用户自带 Key")
		return
	}
	var input struct {
		Key string `json:"key"`
	}
	if !platform.Decode(w, r, &input) {
		return
	}
	if err := keys.Save(r.Context(), userID, input.Key); err != nil {
		if status, message, ok := platform.ModelAccessError(err); ok {
			platform.Error(w, status, message)
		} else {
			platform.InternalError(w, err)
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlers) removeDeepSeekKey(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := h.app.User(w, r)
	if !ok {
		return
	}
	if h.app.DeepSeekKeys != nil {
		if err := h.app.DeepSeekKeys.Remove(r.Context(), userID); err != nil {
			platform.InternalError(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
