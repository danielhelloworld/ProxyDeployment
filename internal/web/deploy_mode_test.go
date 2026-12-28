package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/deploy"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service/panel"
)

func TestAgentModeHidesWebUIAndKeepsAPIAlive(t *testing.T) {
	t.Setenv("XUI_DEPLOY_MODE", "agent")
	engine := newTestEngine(t)

	for _, path := range []string{"/", "/panel/", "/panel/deploy"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept", "text/html")
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("agent mode GET %s returned %d, want 404", path, rec.Code)
		}
	}

	// Login endpoint must also be hidden in headless remote agent mode.
	loginRec := httptest.NewRecorder()
	loginReq := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"username":"a","password":"b"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusNotFound {
		t.Fatalf("agent mode POST /login returned %d, want 404", loginRec.Code)
	}

	// Authenticated admin API calls continue to work for remote unified control.
	tokSvc := &panel.ApiTokenService{}
	tokView, err := tokSvc.Create("agent-test", model.ApiScopeAdmin, 0)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	apiRec := httptest.NewRecorder()
	apiReq := httptest.NewRequest(http.MethodGet, "/panel/api/deploy/guides", nil)
	apiReq.Header.Set("Authorization", "Bearer "+tokView.Token)
	engine.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusOK || !strings.Contains(apiRec.Body.String(), "vless-reality") {
		t.Fatalf("agent mode API failed: status=%d body=%s", apiRec.Code, apiRec.Body.String())
	}
}

func TestPublicDeployEnrollAndSubscriptionRoutes(t *testing.T) {
	engine := newTestEngine(t)
	certDir := t.TempDir()

	minted, err := deploy.CreateBootstrapToken(deploy.BootstrapTokenCreateRequest{
		Name: "http-enroll", RegionCode: "SG", MaxUses: 1, TTLMinutes: 30,
	}, "https://master.example.com:2053")
	if err != nil {
		t.Fatalf("CreateBootstrapToken: %v", err)
	}

	enrollBody, _ := json.Marshal(deploy.AgentEnrollRequest{
		Token: minted.PlaintextToken, Name: "sg-01", Address: "198.51.100.31", Port: 2053, Scheme: "https", RegionCode: "SG",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/deploy/enroll", bytes.NewReader(enrollBody))
	req.Header.Set("Content-Type", "application/json")
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "BEGIN CERTIFICATE") {
		t.Fatalf("POST /deploy/enroll failed: status=%d body=%s", rec.Code, rec.Body.String())
	}

	// Seed one inbound + public sub profile and verify UA auto-detection for sing-box.
	ib, _, _, _, err := deploy.BuildWizardInbound(1, deploy.WizardDeployRequest{
		ProtocolSlug: "vless-reality", RegionCode: "SG", Port: 23443,
		ClientEmail: "subuser", ShareAddress: "198.51.100.31", CertDir: filepath.Join(certDir, "certs"),
	})
	if err != nil {
		t.Fatalf("BuildWizardInbound: %v", err)
	}
	if err := database.GetDB().Create(ib).Error; err != nil {
		t.Fatalf("save inbound: %v", err)
	}
	sp, err := deploy.SaveSubProfile(model.DeploySubProfile{
		Name: "Public Pack", Enabled: true, DefaultTarget: "mihomo", GroupByRegion: true,
	})
	if err != nil {
		t.Fatalf("SaveSubProfile: %v", err)
	}

	subRec := httptest.NewRecorder()
	subReq := httptest.NewRequest(http.MethodGet, "/deploy/sub/"+sp.ShareToken, nil)
	subReq.Header.Set("User-Agent", "sing-box 1.11.0")
	engine.ServeHTTP(subRec, subReq)
	if subRec.Code != http.StatusOK {
		t.Fatalf("GET /deploy/sub failed: status=%d body=%s", subRec.Code, subRec.Body.String())
	}
	if !strings.Contains(subRec.Header().Get("Content-Type"), "application/json") || !strings.Contains(subRec.Body.String(), `"outbounds"`) {
		t.Fatalf("expected sing-box JSON from UA auto-detect, got content-type=%q body=%s", subRec.Header().Get("Content-Type"), subRec.Body.String())
	}
}
