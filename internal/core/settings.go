package core

import (
	"net/http"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func (h handlers) aiSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := h.settingsUser(w, r)
	if !ok {
		return
	}
	requiresKey := h.app.DeepSeekKeys != nil
	var status platform.DeepSeekKeyStatus
	if requiresKey {
		var err error
		status, err = h.app.DeepSeekKeyStatus(r.Context(), userID)
		if err != nil {
			writeKeyError(w, err)
			return
		}
	}
	platform.JSON(w, http.StatusOK, struct {
		platform.DeepSeekKeyStatus
		RequiresKey   bool `json:"requiresKey"`
		Configured    bool `json:"configured"`
		VectorEnabled bool `json:"vectorEnabled"`
	}{
		DeepSeekKeyStatus: status, RequiresKey: requiresKey,
		Configured: status.StorageMode != "", VectorEnabled: h.app.VectorEnabled,
	})
}

func (h handlers) saveDeepSeekKey(w http.ResponseWriter, r *http.Request) {
	h.handleDeepSeekKey(w, r, false)
}

func (h handlers) testDeepSeekKey(w http.ResponseWriter, r *http.Request) {
	h.handleDeepSeekKey(w, r, true)
}

func (h handlers) handleDeepSeekKey(w http.ResponseWriter, r *http.Request, testOnly bool) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := h.settingsUser(w, r)
	if !ok {
		return
	}
	if h.app.DeepSeekKeys == nil {
		platform.Error(w, http.StatusForbidden, "当前实例未启用用户自带 Key")
		return
	}
	if !h.app.IsHTTPS(r) {
		platform.Error(w, http.StatusForbidden, "请通过 HTTPS 提交 DeepSeek API Key")
		return
	}
	var input struct {
		Target      string                  `json:"target"`
		Key         string                  `json:"key"`
		StorageMode platform.KeyStorageMode `json:"storageMode"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if !platform.Decode(w, r, &input) {
		return
	}
	var err error
	if testOnly {
		if input.StorageMode != "" || (input.Target != "draft" && input.Target != "session") || (input.Target == "session" && input.Key != "") {
			platform.Error(w, http.StatusBadRequest, "请指定要测试的新 Key 或当前会话 Key")
			return
		}
		err = h.app.TestDeepSeekKey(r.Context(), userID, input.Key, input.Target == "session")
	} else {
		err = h.app.SaveDeepSeekKey(r.Context(), userID, input.Key, input.StorageMode)
	}
	if err != nil {
		writeKeyError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlers) removeDeepSeekKey(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := h.settingsUser(w, r)
	if !ok {
		return
	}
	if h.app.DeepSeekKeys != nil {
		if err := h.app.RemoveDeepSeekKey(r.Context(), userID); err != nil {
			writeKeyError(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// 同一浏览器的标签页共享 Cookie。账号变化后，旧标签页必须重新读取实际登录状态。
func (h handlers) settingsUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, ok := h.app.User(w, r)
	if !ok {
		return "", false
	}
	if expected := r.Header.Get("X-Study-Settings-Account"); expected != "" && expected != userID {
		platform.Error(w, http.StatusConflict, "登录账号已变化，请刷新页面后再操作")
		return "", false
	}
	return userID, true
}

func writeKeyError(w http.ResponseWriter, err error) {
	if status, message, ok := platform.ModelAccessError(err); ok {
		platform.Error(w, status, message)
		return
	}
	platform.InternalError(w, err)
}
