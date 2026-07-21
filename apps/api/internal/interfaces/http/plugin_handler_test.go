package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"company-brain/api/internal/plugin/manager"
)

// Route-level middleware (system:manage) is what actually gates these
// endpoints (see bootstrap.go's /plugins route group) — the handler itself
// deliberately has no inline auth check, so these tests cover its own logic:
// registry state transitions and input validation.

func TestPluginHandler_ListPlugins_EmptyRegistry(t *testing.T) {
	h := NewPluginHandler(manager.NewPluginManager(nil))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/plugins", nil)
	rec := httptest.NewRecorder()

	h.ListPlugins(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var body struct {
		Data []interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if len(body.Data) != 0 {
		t.Errorf("expected an empty plugin list, got %d entries", len(body.Data))
	}
}

func TestPluginHandler_InstallPlugin_InvalidJSONBody(t *testing.T) {
	h := NewPluginHandler(manager.NewPluginManager(nil))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/plugins/install", bytes.NewBufferString("{not json"))
	rec := httptest.NewRecorder()

	h.InstallPlugin(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for malformed JSON, got %d", rec.Code)
	}
}

func TestPluginHandler_InstallPlugin_NonexistentSourceFails(t *testing.T) {
	h := NewPluginHandler(manager.NewPluginManager(nil))
	body, _ := json.Marshal(map[string]string{"path": "/definitely/not/a/real/path/plugin.bin"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/plugins/install", bytes.NewBuffer(body))
	rec := httptest.NewRecorder()

	h.InstallPlugin(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected 500 for a source path that doesn't exist, got %d", rec.Code)
	}
}

func TestPluginHandler_EnableDisablePlugin_UnknownNameFails(t *testing.T) {
	h := NewPluginHandler(manager.NewPluginManager(nil))

	req := withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/plugins/ghost/enable", nil), "name", "ghost")
	rec := httptest.NewRecorder()
	h.EnablePlugin(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 enabling an unregistered plugin, got %d", rec.Code)
	}

	req2 := withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/plugins/ghost/disable", nil), "name", "ghost")
	rec2 := httptest.NewRecorder()
	h.DisablePlugin(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Errorf("expected 400 disabling an unregistered plugin, got %d", rec2.Code)
	}
}

func TestPluginHandler_EnableDisablePlugin_RegisteredPluginRoundTrips(t *testing.T) {
	mgr := manager.NewPluginManager(nil)
	mgr.GetRegistry().Register(testManifest("demo"))
	h := NewPluginHandler(mgr)

	disableReq := withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/plugins/demo/disable", nil), "name", "demo")
	disableRec := httptest.NewRecorder()
	h.DisablePlugin(disableRec, disableReq)
	if disableRec.Code != http.StatusOK {
		t.Fatalf("expected 200 disabling a registered plugin, got %d", disableRec.Code)
	}
	if p, _ := mgr.GetRegistry().Get("demo"); p.State != manager.StateDisabled {
		t.Errorf("expected state Disabled after disable, got %s", p.State)
	}

	enableReq := withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/plugins/demo/enable", nil), "name", "demo")
	enableRec := httptest.NewRecorder()
	h.EnablePlugin(enableRec, enableReq)
	if enableRec.Code != http.StatusOK {
		t.Fatalf("expected 200 enabling a registered plugin, got %d", enableRec.Code)
	}
	if p, _ := mgr.GetRegistry().Get("demo"); p.State != manager.StateHealthy {
		t.Errorf("expected state Healthy after enable, got %s", p.State)
	}
}

func TestPluginHandler_UninstallPlugin_RemovesFromRegistry(t *testing.T) {
	mgr := manager.NewPluginManager(nil)
	mgr.GetRegistry().Register(testManifest("demo"))
	h := NewPluginHandler(mgr)

	req := withURLParam(httptest.NewRequest(http.MethodPost, "/api/v1/plugins/demo/uninstall", nil), "name", "demo")
	rec := httptest.NewRecorder()
	h.UninstallPlugin(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if _, exists := mgr.GetRegistry().Get("demo"); exists {
		t.Error("expected plugin to be removed from the registry")
	}
}
