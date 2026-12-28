package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type handlerTransport struct {
	handler http.Handler
}

func (h handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func TestDeployCTL_CommandsAndManifestApply(t *testing.T) {
	var seenPaths []string
	var lastAuth string

	tr := handlerTransport{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPaths = append(seenPaths, r.Method+" "+r.URL.Path)
		lastAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/panel/api/deploy/guides":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "obj": []map[string]any{{"slug": "vless-reality"}}})
		case "/panel/api/deploy/sub/render":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"obj":     map[string]any{"filename": "pack-mihomo.yaml", "nodeCount": 2, "content": "proxies: []\n"},
			})
		case "/panel/api/deploy/bundle/export":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "obj": map[string]any{"version": "1"}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "obj": map[string]any{"ok": true}})
		}
	})}
	baseURL := "https://master.local:2053"

	t.Run("guides and bearer auth", func(t *testing.T) {
		var out bytes.Buffer
		if err := runCLIWithTransport([]string{"--url", baseURL, "--token", "secret-tok", "guides"}, &out, tr); err != nil {
			t.Fatalf("guides failed: %v", err)
		}
		if lastAuth != "Bearer secret-tok" {
			t.Fatalf("Authorization = %q, want Bearer secret-tok", lastAuth)
		}
		if !strings.Contains(out.String(), "vless-reality") {
			t.Fatalf("unexpected guides output: %s", out.String())
		}
	})

	t.Run("build-sub writes output file", func(t *testing.T) {
		outPath := filepath.Join(t.TempDir(), "clash.yaml")
		var out bytes.Buffer
		if err := runCLIWithTransport([]string{"--url", baseURL, "--token", "t", "build-sub", "--target", "mihomo", "-o", outPath}, &out, tr); err != nil {
			t.Fatalf("build-sub failed: %v", err)
		}
		raw, err := os.ReadFile(outPath)
		if err != nil || string(raw) != "proxies: []\n" {
			t.Fatalf("unexpected written sub file: %q, err=%v", string(raw), err)
		}
	})

	t.Run("apply declarative manifest", func(t *testing.T) {
		seenPaths = nil
		manifestPath := filepath.Join(t.TempDir(), "fleet.yaml")
		manifest := `nodeMetas:
  - nodeId: 0
    regionCode: JP
exportProfiles:
  - name: Direct
    remarkTemplate: "{{flag}} {{region}}"
blueprints:
  - name: JP-REALITY
    protocol: vless-reality
    config:
      protocolSlug: vless-reality
dispatches:
  - blueprintId: 1
    regionCodes: ["JP"]
`
		if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		var out bytes.Buffer
		if err := runCLIWithTransport([]string{"--url", baseURL, "--token", "t", "apply", "-f", manifestPath, "--dry-run"}, &out, tr); err != nil {
			t.Fatalf("apply failed: %v", err)
		}
		joined := strings.Join(seenPaths, ",")
		for _, want := range []string{
			"POST /panel/api/deploy/nodeMeta",
			"POST /panel/api/deploy/exportProfiles",
			"POST /panel/api/deploy/blueprints",
			"POST /panel/api/deploy/fleet/dispatch",
		} {
			if !strings.Contains(joined, want) {
				t.Fatalf("apply missed %q; calls=%v", want, seenPaths)
			}
		}
	})
}
