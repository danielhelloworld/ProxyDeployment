package deploy

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	yaml "github.com/goccy/go-yaml"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestBuildWizardInbound_AllProtocols(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
	certDir := t.TempDir()

	cases := []struct {
		slug          string
		wantProtocol  model.Protocol
		wantSecretKey string
		tlsMode       string
		domain        string
	}{
		{slug: "vless-reality", wantProtocol: model.VLESS, wantSecretKey: "publicKey"},
		{slug: "vless-tls", wantProtocol: model.VLESS, wantSecretKey: "uuid", tlsMode: "self_signed", domain: "jp.example.com"},
		{slug: "hysteria2", wantProtocol: model.Hysteria, wantSecretKey: "auth", tlsMode: "self_signed"},
		{slug: "tuic", wantProtocol: model.TUIC, wantSecretKey: "uuid", tlsMode: "self_signed"},
		{slug: "trojan-tls", wantProtocol: model.Trojan, wantSecretKey: "password", tlsMode: "self_signed", domain: "tr.example.com"},
		{slug: "shadowsocks-2022", wantProtocol: model.Shadowsocks, wantSecretKey: "serverKey"},
		{slug: "amneziawg", wantProtocol: model.AmneziaWG, wantSecretKey: "serverPublicKey"},
	}

	for _, tc := range cases {
		t.Run(tc.slug, func(t *testing.T) {
			ib, email, secrets, _, err := BuildWizardInbound(1, WizardDeployRequest{
				ProtocolSlug: tc.slug,
				RegionCode:   "JP",
				Port:         24443,
				TLSMode:      tc.tlsMode,
				Domain:       tc.domain,
				CertDir:      certDir,
			})
			if err != nil {
				t.Fatalf("BuildWizardInbound(%s) failed: %v", tc.slug, err)
			}
			if ib.Protocol != tc.wantProtocol {
				t.Fatalf("protocol = %q, want %q", ib.Protocol, tc.wantProtocol)
			}
			if email == "" || !strings.HasPrefix(email, "jp-") {
				t.Fatalf("unexpected generated client email: %q", email)
			}
			if secrets[tc.wantSecretKey] == "" {
				t.Fatalf("expected secret %q to be generated; got %v", tc.wantSecretKey, secrets)
			}
			var settings map[string]any
			if err := json.Unmarshal([]byte(ib.Settings), &settings); err != nil {
				t.Fatalf("invalid Settings JSON: %v", err)
			}
		})
	}

	t.Run("rejects unknown protocol", func(t *testing.T) {
		if _, _, _, _, err := BuildWizardInbound(1, WizardDeployRequest{ProtocolSlug: "unknown-proto"}); err == nil {
			t.Fatal("expected error for unknown protocol")
		}
	})
}

func TestRewriteProtocolURI_AllSchemes(t *testing.T) {
	allowTrue := true
	profile := &model.DeployExportProfile{
		Name:                "CF Preferred",
		OverrideAddress:     "104.16.132.229",
		OverridePort:        2053,
		OverrideSNI:         "edge.example.com",
		OverrideHost:        "edge.example.com",
		OverridePath:        "/custom",
		OverrideFingerprint: "firefox",
		OverrideALPN:        "h2,http/1.1",
		OverrideFlow:        "xtls-rprx-vision",
		AllowInsecure:       &allowTrue,
		ExtraParams:         map[string]string{"spx": "/probe"},
		RemarkTemplate:      "{{flag}} {{region}} | {{protocol}} | {{email}}",
	}
	meta := &model.DeployNodeMeta{RegionCode: "JP", RegionName: "Japan", CountryFlag: "🇯🇵"}
	ib := &model.Inbound{Remark: "raw-remark", Port: 443, Tag: "in-443"}

	t.Run("vless", func(t *testing.T) {
		raw := "vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?type=ws&security=tls&sni=old.com&path=/old#old"
		got := RewriteProtocolURI(raw, profile, meta, ib, "alice")
		u, err := url.Parse(got)
		if err != nil {
			t.Fatalf("parse rewritten vless: %v", err)
		}
		if u.Host != "104.16.132.229:2053" {
			t.Fatalf("host = %q, want 104.16.132.229:2053", u.Host)
		}
		q := u.Query()
		if q.Get("sni") != "edge.example.com" || q.Get("fp") != "firefox" || q.Get("path") != "/custom" || q.Get("allowInsecure") != "1" || q.Get("spx") != "/probe" {
			t.Fatalf("unexpected vless query: %s", u.RawQuery)
		}
		if u.Fragment != "🇯🇵 JP | VLESS | alice" {
			t.Fatalf("fragment = %q", u.Fragment)
		}
	})

	t.Run("vmess", func(t *testing.T) {
		payload := `{"v":"2","ps":"old","add":"1.2.3.4","port":"443","id":"1111","net":"ws","tls":"tls","sni":"old.com","host":"old.com","path":"/old"}`
		raw := "vmess://" + base64.StdEncoding.EncodeToString([]byte(payload))
		got := RewriteProtocolURI(raw, profile, meta, ib, "bob")
		dec, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(got, "vmess://"))
		if err != nil {
			t.Fatalf("decode vmess: %v", err)
		}
		var out map[string]any
		if err := json.Unmarshal(dec, &out); err != nil {
			t.Fatalf("unmarshal vmess: %v", err)
		}
		if out["add"] != "104.16.132.229" || out["port"] != "2053" || out["sni"] != "edge.example.com" || out["ps"] != "🇯🇵 JP | VMESS | bob" {
			t.Fatalf("unexpected rewritten vmess payload: %v", out)
		}
	})

	t.Run("hysteria2 and tuic insecure keys", func(t *testing.T) {
		hy := RewriteProtocolURI("hysteria2://secret@1.2.3.4:8443?sni=old.com#hy", profile, meta, ib, "u1")
		hu, _ := url.Parse(hy)
		if hu.Query().Get("insecure") != "1" || hu.Host != "104.16.132.229:2053" {
			t.Fatalf("unexpected hysteria2 rewrite: %s", hy)
		}

		tu := RewriteProtocolURI("tuic://uuid:pw@1.2.3.4:8444?sni=old.com#tu", profile, meta, ib, "u1")
		tuURL, _ := url.Parse(tu)
		if tuURL.Query().Get("allow_insecure") != "1" || tuURL.Host != "104.16.132.229:2053" {
			t.Fatalf("unexpected tuic rewrite: %s", tu)
		}
	})

	t.Run("wireguard conf endpoint", func(t *testing.T) {
		conf := "[Interface]\nPrivateKey = abc\n\n[Peer]\nEndpoint = 1.2.3.4:51820\n"
		got := RewriteProtocolURI(conf, profile, meta, ib, "wg")
		if !strings.Contains(got, "Endpoint = 104.16.132.229:2053") {
			t.Fatalf("endpoint not rewritten: %s", got)
		}
	})
}

func TestRenderMultiClientSubscription_AllTargets(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))
	certDir := t.TempDir()
	db := database.GetDB()

	// Seed local JP metadata and a remote US node with US metadata.
	if _, err := UpsertNodeMeta(model.DeployNodeMeta{NodeId: 0, RegionCode: "JP", PublicIPv4: "203.0.113.10"}); err != nil {
		t.Fatalf("upsert local meta: %v", err)
	}
	usNode := model.Node{
		Name: "us-west-1", Scheme: "https", Address: "198.51.100.20", Port: 2053,
		BasePath: "/", ApiToken: "tok", Enable: true, TlsVerifyMode: "verify",
	}
	if err := db.Create(&usNode).Error; err != nil {
		t.Fatalf("create us node: %v", err)
	}
	if _, err := UpsertNodeMeta(model.DeployNodeMeta{NodeId: usNode.Id, RegionCode: "US", PublicIPv4: "198.51.100.20"}); err != nil {
		t.Fatalf("upsert us meta: %v", err)
	}

	jpInbound, _, _, _, err := BuildWizardInbound(1, WizardDeployRequest{
		ProtocolSlug: "vless-reality", RegionCode: "JP", Port: 14443, Remark: "JP-REALITY",
		ClientEmail: "alice@example.com", ShareAddress: "203.0.113.10", CertDir: certDir,
	})
	if err != nil {
		t.Fatalf("build jp inbound: %v", err)
	}
	usInbound, _, _, _, err := BuildWizardInbound(1, WizardDeployRequest{
		ProtocolSlug: "hysteria2", NodeId: &usNode.Id, RegionCode: "US", Port: 18443, Remark: "US-HY2",
		ClientEmail: "alice@example.com", TLSMode: "self_signed", ShareAddress: "198.51.100.20", CertDir: certDir,
	})
	if err != nil {
		t.Fatalf("build us inbound: %v", err)
	}
	if err := db.Create(jpInbound).Error; err != nil {
		t.Fatalf("save jp inbound: %v", err)
	}
	if err := db.Create(usInbound).Error; err != nil {
		t.Fatalf("save us inbound: %v", err)
	}

	subProf, err := SaveSubProfile(model.DeploySubProfile{
		Name:           "Global Multi-Region",
		Enabled:        true,
		DefaultTarget:  "mihomo",
		GroupByRegion:  true,
		EnableAutoTest: true,
		EnableFallback: true,
		RoutingMode:    "bypass_cn",
	})
	if err != nil {
		t.Fatalf("save sub profile: %v", err)
	}

	t.Run("mihomo yaml with dynamic region groups", func(t *testing.T) {
		res, err := RenderMultiClientSubscription("203.0.113.10", SubRenderRequest{ProfileId: subProf.Id, Target: "mihomo"})
		if err != nil {
			t.Fatalf("render mihomo: %v", err)
		}
		if res.NodeCount != 2 {
			t.Fatalf("nodeCount = %d, want 2", res.NodeCount)
		}
		var doc map[string]any
		if err := yaml.Unmarshal([]byte(res.Content), &doc); err != nil {
			t.Fatalf("invalid mihomo YAML: %v\n%s", err, res.Content)
		}
		for _, wantGroup := range []string{"🚀 Proxy Select", "⚡ Auto Select", "🛡️ Fallback", "🇯🇵 JP", "🇺🇸 US"} {
			if !strings.Contains(res.Content, wantGroup) {
				t.Fatalf("missing group %q in mihomo output", wantGroup)
			}
		}
	})

	t.Run("sing-box json", func(t *testing.T) {
		res, err := RenderMultiClientSubscription("203.0.113.10", SubRenderRequest{ProfileId: subProf.Id, Target: "singbox"})
		if err != nil {
			t.Fatalf("render singbox: %v", err)
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(res.Content), &doc); err != nil {
			t.Fatalf("invalid sing-box JSON: %v", err)
		}
		outbounds, _ := doc["outbounds"].([]any)
		if len(outbounds) < 7 {
			t.Fatalf("expected selector+urltest+region groups+proxies+direct, got %d outbounds", len(outbounds))
		}
	})

	t.Run("shadowrocket ini", func(t *testing.T) {
		res, err := RenderMultiClientSubscription("203.0.113.10", SubRenderRequest{ProfileId: subProf.Id, Target: "shadowrocket"})
		if err != nil {
			t.Fatalf("render shadowrocket: %v", err)
		}
		for _, section := range []string{"[Proxy]", "[Proxy Group]", "[Rule]", "FINAL,🚀 Proxy Select"} {
			if !strings.Contains(res.Content, section) {
				t.Fatalf("missing %q in shadowrocket config", section)
			}
		}
	})

	t.Run("v2ray base64 region filter", func(t *testing.T) {
		filtered := *subProf
		filtered.IncludeRegions = []string{"JP"}
		res, err := RenderMultiClientSubscription("203.0.113.10", SubRenderRequest{InlineProfile: &filtered, Target: "v2ray"})
		if err != nil {
			t.Fatalf("render v2ray: %v", err)
		}
		if res.NodeCount != 1 {
			t.Fatalf("filtered nodeCount = %d, want 1", res.NodeCount)
		}
		rawBytes, err := base64.StdEncoding.DecodeString(res.Content)
		if err != nil {
			t.Fatalf("decode base64: %v", err)
		}
		if !strings.HasPrefix(string(rawBytes), "vless://") {
			t.Fatalf("expected JP vless link, got: %s", string(rawBytes))
		}
	})
}

func TestEnrollmentAndFleetDispatch(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))

	minted, err := CreateBootstrapToken(BootstrapTokenCreateRequest{
		Name:       "jp-batch",
		RegionCode: "JP",
		Tags:       []string{"apac"},
		MaxUses:    1,
		TTLMinutes: 30,
		MasterURL:  "https://master.example.com:2053",
	}, "")
	if err != nil {
		t.Fatalf("CreateBootstrapToken: %v", err)
	}
	if !strings.Contains(minted.InstallCommand, minted.PlaintextToken) {
		t.Fatalf("install command missing plaintext token: %s", minted.InstallCommand)
	}

	enrollRes, err := EnrollAgentNode(AgentEnrollRequest{
		Token:      minted.PlaintextToken,
		Name:       "jp-tokyo-01",
		Address:    "203.0.113.55",
		Port:       2053,
		Scheme:     "https",
		RegionCode: "JP",
		ISP:        "IIJ",
	})
	if err != nil {
		t.Fatalf("EnrollAgentNode: %v", err)
	}
	if enrollRes.NodeId <= 0 || !strings.Contains(enrollRes.MasterMtlsCACert, "BEGIN CERTIFICATE") {
		t.Fatalf("unexpected enroll response: %+v", enrollRes)
	}

	// One-time token must reject a second enrollment attempt.
	if _, err := EnrollAgentNode(AgentEnrollRequest{
		Token:   minted.PlaintextToken,
		Name:    "jp-tokyo-02",
		Address: "203.0.113.56",
		Port:    2053,
	}); err == nil {
		t.Fatal("expected exhausted 1-use token to fail")
	}

	bp, err := SaveBlueprint(model.DeployBlueprint{
		Name:        "JP REALITY Blueprint",
		Protocol:    "vless-reality",
		RegionCodes: []string{"JP"},
		ConfigJSON:  `{"protocolSlug":"vless-reality","network":"tcp","port":19443}`,
	})
	if err != nil {
		t.Fatalf("SaveBlueprint: %v", err)
	}

	dispatchRes, err := DispatchBlueprintToFleet(1, "master.example.com", FleetDispatchRequest{
		BlueprintId: bp.Id,
		RegionCodes: []string{"JP"},
		DryRun:      true,
	})
	if err != nil {
		t.Fatalf("DispatchBlueprintToFleet dry-run: %v", err)
	}
	if dispatchRes.Total != 1 || dispatchRes.Succeeded != 1 || dispatchRes.Results[0].Status != "planned" {
		t.Fatalf("unexpected dry-run dispatch result: %+v", dispatchRes)
	}
}

func TestPortableBundle_RoundTrip(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))

	_, _ = UpsertNodeMeta(model.DeployNodeMeta{NodeId: 0, RegionCode: "SG", ISP: "DO", PublicIPv4: "198.51.100.7"})
	_, _ = SaveExportProfile(model.DeployExportProfile{Name: "Relay Preset", OverrideAddress: "relay.example.com", OverridePort: 443})
	_, _ = SaveBlueprint(model.DeployBlueprint{Name: "SG HY2", Protocol: "hysteria2", ConfigJSON: `{"protocolSlug":"hysteria2"}`})
	origSub, err := SaveSubProfile(model.DeploySubProfile{Name: "Main Pack", DefaultTarget: "singbox", Enabled: true})
	if err != nil {
		t.Fatalf("SaveSubProfile: %v", err)
	}

	bundle, err := ExportPortableBundle()
	if err != nil {
		t.Fatalf("ExportPortableBundle: %v", err)
	}
	if len(bundle.ExportProfiles) != 1 || len(bundle.Blueprints) != 1 || len(bundle.SubProfiles) != 1 {
		t.Fatalf("unexpected exported counts: %+v", bundle)
	}

	// Wipe tables and re-import on a fresh state.
	db := database.GetDB()
	db.Exec("DELETE FROM deploy_export_profiles")
	db.Exec("DELETE FROM deploy_blueprints")
	db.Exec("DELETE FROM deploy_sub_profiles")

	report, err := ImportPortableBundle(BundleImportRequest{Bundle: *bundle, Overwrite: true})
	if err != nil {
		t.Fatalf("ImportPortableBundle: %v", err)
	}
	if report.ExportProfiles != 1 || report.Blueprints != 1 || report.SubProfiles != 1 {
		t.Fatalf("unexpected import report: %+v", report)
	}
	restored, err := GetSubProfileByToken(origSub.ShareToken)
	if err != nil || restored.Name != "Main Pack" {
		t.Fatalf("restored sub profile mismatch: %+v, err=%v", restored, err)
	}
	_ = os.RemoveAll(filepath.Join(t.TempDir(), "unused"))
}
