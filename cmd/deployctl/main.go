// Package main provides deployctl, a cross-platform terminal CLI for unified remote
// configuration push, protocol wizard deployment, custom link export, and subscription builds.
package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	yaml "github.com/goccy/go-yaml"
)

type apiEnvelope struct {
	Success bool            `json:"success"`
	Msg     string          `json:"msg"`
	Obj     json.RawMessage `json:"obj"`
}

type clientConfig struct {
	URL      string
	Token    string
	Insecure bool
}

type apiClient struct {
	cfg  clientConfig
	http *http.Client
}

func newAPIClient(cfg clientConfig, transport http.RoundTripper) *apiClient {
	if transport == nil {
		transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.Insecure}, //nolint:gosec // explicit operator --insecure flag
		}
	}
	return &apiClient{
		cfg:  cfg,
		http: &http.Client{Transport: transport, Timeout: 30 * time.Second},
	}
}

func (c *apiClient) do(method, path string, body any) (json.RawMessage, error) {
	if strings.TrimSpace(c.cfg.URL) == "" {
		return nil, errors.New("missing panel URL (use --url or XUI_CTL_URL)")
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	reqURL := strings.TrimRight(c.cfg.URL, "/") + path
	req, err := http.NewRequest(method, reqURL, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.TrimSpace(c.cfg.Token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(c.cfg.Token))
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rawResp)))
	}
	var env apiEnvelope
	if err := json.Unmarshal(rawResp, &env); err != nil {
		return rawResp, nil
	}
	if !env.Success {
		return nil, fmt.Errorf("panel error: %s", env.Msg)
	}
	return env.Obj, nil
}

// FleetManifest declares multi-region node metadata, presets, blueprints, and dispatches in YAML/JSON.
type FleetManifest struct {
	NodeMetas      []map[string]any `yaml:"nodeMetas" json:"nodeMetas"`
	ExportProfiles []map[string]any `yaml:"exportProfiles" json:"exportProfiles"`
	SubProfiles    []map[string]any `yaml:"subProfiles" json:"subProfiles"`
	Blueprints     []map[string]any `yaml:"blueprints" json:"blueprints"`
	Dispatches     []map[string]any `yaml:"dispatches" json:"dispatches"`
}

func main() {
	if err := runCLI(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "deployctl:", err)
		os.Exit(1)
	}
}

func runCLI(args []string, out io.Writer) error {
	return runCLIWithTransport(args, out, nil)
}

func runCLIWithTransport(args []string, out io.Writer, transport http.RoundTripper) error {
	global := flag.NewFlagSet("deployctl", flag.ContinueOnError)
	cfg := clientConfig{}
	global.StringVar(&cfg.URL, "url", os.Getenv("XUI_CTL_URL"), "Target 3x-ui panel URL (env: XUI_CTL_URL)")
	global.StringVar(&cfg.Token, "token", os.Getenv("XUI_CTL_TOKEN"), "Scoped API Bearer token (env: XUI_CTL_TOKEN)")
	global.BoolVar(&cfg.Insecure, "insecure", os.Getenv("XUI_CTL_INSECURE") == "true", "Skip TLS verification")
	global.SetOutput(out)

	if err := global.Parse(args); err != nil {
		return err
	}
	rest := global.Args()
	if len(rest) == 0 {
		printUsage(out)
		return nil
	}

	client := newAPIClient(cfg, transport)
	subcmd := rest[0]
	subargs := rest[1:]

	switch subcmd {
	case "guides":
		return cmdJSONGet(client, "/panel/api/deploy/guides", out)
	case "regions":
		return cmdJSONGet(client, "/panel/api/deploy/regions", out)
	case "nodes":
		return cmdNodes(client, out)
	case "probe":
		return cmdProbe(client, subargs, out)
	case "deploy":
		return cmdDeploy(client, subargs, out)
	case "dispatch":
		return cmdDispatch(client, subargs, out)
	case "apply":
		return cmdApply(client, subargs, out)
	case "export-links":
		return cmdExportLinks(client, subargs, out)
	case "build-sub":
		return cmdBuildSub(client, subargs, out)
	case "enroll-token":
		return cmdEnrollToken(client, subargs, out)
	case "bundle":
		return cmdBundle(client, subargs, out)
	default:
		printUsage(out)
		return fmt.Errorf("unknown subcommand %q", subcmd)
	}
}

func printUsage(out io.Writer) {
	fmt.Fprintln(out, `deployctl — Unified Remote Control CLI for 3x-ui Deploy Studio

Global Flags:
  --url <url>        Panel base URL (or XUI_CTL_URL)
  --token <token>    Admin API Bearer token (or XUI_CTL_TOKEN)
  --insecure         Skip TLS cert verification for self-signed panels

Commands:
  guides             List guided deployment protocols
  regions            List VPS region presets
  nodes              List local & remote region metadata
  probe              Run remote host/port/DNS/REALITY preflight probe
  deploy             Deploy one protocol via the guided wizard
  dispatch           Batch-push a blueprint across selected nodes/regions
  apply -f <file>    Apply a declarative YAML/JSON multi-region fleet manifest
  export-links       Export customized protocol links with parameter overrides
  build-sub          Compile a grouped subscription file (mihomo|singbox|shadowrocket|surge|v2ray|uri)
  enroll-token       Mint a join token and copyable remote agent bootstrap command
  bundle             Export or import a Portable Configuration Bundle`)
}

func cmdJSONGet(client *apiClient, path string, out io.Writer) error {
	raw, err := client.do(http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	return writePrettyJSON(out, raw)
}

func cmdNodes(client *apiClient, out io.Writer) error {
	raw, err := client.do(http.MethodGet, "/panel/api/deploy/nodeMeta", nil)
	if err != nil {
		return err
	}
	var list []struct {
		NodeID     int    `json:"nodeId"`
		RegionCode string `json:"regionCode"`
		RegionName string `json:"regionName"`
		Flag       string `json:"countryFlag"`
		ISP        string `json:"isp"`
		IPv4       string `json:"publicIpv4"`
		Domain     string `json:"defaultDomain"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return writePrettyJSON(out, raw)
	}
	fmt.Fprintf(out, "%-8s %-10s %-14s %-18s %s\n", "NODE_ID", "REGION", "ISP", "IPv4", "DOMAIN")
	for _, n := range list {
		fmt.Fprintf(out, "%-8d %-10s %-14s %-18s %s\n", n.NodeID, n.Flag+" "+n.RegionCode, n.ISP, n.IPv4, n.Domain)
	}
	return nil
}

func cmdProbe(client *apiClient, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	region := fs.String("region", "", "Region code")
	domain := fs.String("domain", "", "Optional domain for DNS A/AAAA check")
	port := fs.Int("port", 0, "Preferred port")
	scan := fs.Bool("scan-reality", false, "Scan REALITY targets")
	if err := fs.Parse(args); err != nil {
		return err
	}
	raw, err := client.do(http.MethodPost, "/panel/api/deploy/probe", map[string]any{
		"regionCode":    *region,
		"domain":        *domain,
		"preferredPort": *port,
		"scanReality":   *scan,
	})
	if err != nil {
		return err
	}
	return writePrettyJSON(out, raw)
}

func cmdDeploy(client *apiClient, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("deploy", flag.ContinueOnError)
	proto := fs.String("protocol", "vless-reality", "Protocol slug")
	nodeID := fs.Int("node", 0, "Target node ID (0 = local)")
	region := fs.String("region", "JP", "Region code")
	port := fs.Int("port", 0, "Listen port (0 = auto)")
	network := fs.String("network", "", "Transport network")
	domain := fs.String("domain", "", "Optional domain")
	tlsMode := fs.String("tls-mode", "", "TLS mode")
	remark := fs.String("remark", "", "Inbound remark")
	email := fs.String("email", "", "Initial client email")
	saveBP := fs.String("save-blueprint", "", "Optional blueprint name to save")
	if err := fs.Parse(args); err != nil {
		return err
	}
	payload := map[string]any{
		"protocolSlug":      *proto,
		"regionCode":        *region,
		"port":              *port,
		"network":           *network,
		"domain":            *domain,
		"tlsMode":           *tlsMode,
		"remark":            *remark,
		"clientEmail":       *email,
		"saveBlueprintName": *saveBP,
	}
	if *nodeID > 0 {
		payload["nodeId"] = *nodeID
	}
	raw, err := client.do(http.MethodPost, "/panel/api/deploy/wizard/deploy", payload)
	if err != nil {
		return err
	}
	return writePrettyJSON(out, raw)
}

func cmdDispatch(client *apiClient, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("dispatch", flag.ContinueOnError)
	blueprintID := fs.Int("blueprint", 0, "Blueprint ID")
	nodesCSV := fs.String("nodes", "", "Comma-separated node IDs")
	regionsCSV := fs.String("regions", "", "Comma-separated region codes")
	includeLocal := fs.Bool("include-local", false, "Include local server")
	dryRun := fs.Bool("dry-run", false, "Validate without creating inbounds")
	if err := fs.Parse(args); err != nil {
		return err
	}
	raw, err := client.do(http.MethodPost, "/panel/api/deploy/fleet/dispatch", map[string]any{
		"blueprintId":  *blueprintID,
		"nodeIds":      parseIntCSV(*nodesCSV),
		"regionCodes":  parseStrCSV(*regionsCSV),
		"includeLocal": *includeLocal,
		"dryRun":       *dryRun,
	})
	if err != nil {
		return err
	}
	return writePrettyJSON(out, raw)
}

func cmdApply(client *apiClient, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	file := fs.String("f", "", "YAML or JSON fleet manifest path")
	dryRun := fs.Bool("dry-run", false, "Dry-run dispatches")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*file) == "" {
		return errors.New("apply requires -f <manifest.yaml>")
	}
	raw, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	var manifest FleetManifest
	if err := yaml.Unmarshal(raw, &manifest); err != nil {
		return fmt.Errorf("parse manifest: %w", err)
	}

	for _, meta := range manifest.NodeMetas {
		if _, err := client.do(http.MethodPost, "/panel/api/deploy/nodeMeta", meta); err != nil {
			return fmt.Errorf("apply nodeMeta: %w", err)
		}
		fmt.Fprintln(out, "✓ synced nodeMeta")
	}
	for _, ep := range manifest.ExportProfiles {
		if _, err := client.do(http.MethodPost, "/panel/api/deploy/exportProfiles", ep); err != nil {
			return fmt.Errorf("apply exportProfile: %w", err)
		}
		fmt.Fprintf(out, "✓ synced exportProfile %v\n", ep["name"])
	}
	for _, sp := range manifest.SubProfiles {
		if _, err := client.do(http.MethodPost, "/panel/api/deploy/subProfiles", sp); err != nil {
			return fmt.Errorf("apply subProfile: %w", err)
		}
		fmt.Fprintf(out, "✓ synced subProfile %v\n", sp["name"])
	}
	for _, bp := range manifest.Blueprints {
		if cfg, ok := bp["config"]; ok && bp["configJson"] == nil {
			if b, err := json.Marshal(cfg); err == nil {
				bp["configJson"] = string(b)
			}
		}
		if _, err := client.do(http.MethodPost, "/panel/api/deploy/blueprints", bp); err != nil {
			return fmt.Errorf("apply blueprint: %w", err)
		}
		fmt.Fprintf(out, "✓ synced blueprint %v\n", bp["name"])
	}
	for _, d := range manifest.Dispatches {
		if *dryRun {
			d["dryRun"] = true
		}
		res, err := client.do(http.MethodPost, "/panel/api/deploy/fleet/dispatch", d)
		if err != nil {
			return fmt.Errorf("dispatch: %w", err)
		}
		fmt.Fprintln(out, "✓ dispatch result:")
		if err := writePrettyJSON(out, res); err != nil {
			return err
		}
	}
	return nil
}

func cmdExportLinks(client *apiClient, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("export-links", flag.ContinueOnError)
	inboundID := fs.Int("inbound", 0, "Inbound ID (0 = all enabled)")
	profileID := fs.Int("profile", 0, "Saved export profile ID")
	addr := fs.String("override-addr", "", "Override address (preferred IP / relay)")
	port := fs.Int("override-port", 0, "Override port")
	sni := fs.String("sni", "", "Override SNI")
	host := fs.String("host", "", "Override Host/Authority")
	remarkTmpl := fs.String("remark-tmpl", "", "Remark template")
	if err := fs.Parse(args); err != nil {
		return err
	}
	payload := map[string]any{
		"inboundId":       *inboundID,
		"exportProfileId": *profileID,
	}
	if *addr != "" || *port > 0 || *sni != "" || *host != "" || *remarkTmpl != "" {
		payload["inlineProfile"] = map[string]any{
			"name":            "cli-inline",
			"overrideAddress": *addr,
			"overridePort":    *port,
			"overrideSni":     *sni,
			"overrideHost":    *host,
			"remarkTemplate":  *remarkTmpl,
		}
	}
	raw, err := client.do(http.MethodPost, "/panel/api/deploy/links/export", payload)
	if err != nil {
		return err
	}
	var res struct {
		CombinedText string `json:"combinedText"`
	}
	if err := json.Unmarshal(raw, &res); err == nil && res.CombinedText != "" {
		fmt.Fprintln(out, res.CombinedText)
		return nil
	}
	return writePrettyJSON(out, raw)
}

func cmdBuildSub(client *apiClient, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("build-sub", flag.ContinueOnError)
	target := fs.String("target", "mihomo", "Client target: mihomo|singbox|shadowrocket|surge|v2ray|uri")
	profileID := fs.Int("profile", 0, "Saved subscription profile ID")
	exportID := fs.Int("export-profile", 0, "Optional export profile ID")
	outFile := fs.String("o", "", "Write output to file path instead of stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	raw, err := client.do(http.MethodPost, "/panel/api/deploy/sub/render", map[string]any{
		"profileId":       *profileID,
		"target":          *target,
		"exportProfileId": *exportID,
	})
	if err != nil {
		return err
	}
	var res struct {
		Filename  string `json:"filename"`
		NodeCount int    `json:"nodeCount"`
		Content   string `json:"content"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return err
	}
	if strings.TrimSpace(*outFile) != "" {
		if err := os.WriteFile(*outFile, []byte(res.Content), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(out, "Wrote %s (%d nodes) to %s\n", res.Filename, res.NodeCount, *outFile)
		return nil
	}
	fmt.Fprintln(out, res.Content)
	return nil
}

func cmdEnrollToken(client *apiClient, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("enroll-token", flag.ContinueOnError)
	name := fs.String("name", "remote-agent", "Token label")
	region := fs.String("region", "JP", "Region code")
	maxUses := fs.Int("max-uses", 1, "Maximum enrollment uses")
	ttl := fs.Int("ttl", 60, "Expiration in minutes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	raw, err := client.do(http.MethodPost, "/panel/api/deploy/bootstrapTokens", map[string]any{
		"name":       *name,
		"regionCode": *region,
		"maxUses":    *maxUses,
		"ttlMinutes": *ttl,
		"masterUrl":  client.cfg.URL,
	})
	if err != nil {
		return err
	}
	return writePrettyJSON(out, raw)
}

func cmdBundle(client *apiClient, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("bundle requires subcommand: export or import")
	}
	switch args[0] {
	case "export":
		fs := flag.NewFlagSet("bundle export", flag.ContinueOnError)
		outFile := fs.String("o", "", "Output JSON path")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		raw, err := client.do(http.MethodGet, "/panel/api/deploy/bundle/export", nil)
		if err != nil {
			return err
		}
		if *outFile != "" {
			var pretty bytes.Buffer
			_ = json.Indent(&pretty, raw, "", "  ")
			if err := os.WriteFile(*outFile, pretty.Bytes(), 0o644); err != nil {
				return err
			}
			fmt.Fprintf(out, "Exported Portable Bundle to %s\n", *outFile)
			return nil
		}
		return writePrettyJSON(out, raw)
	case "import":
		fs := flag.NewFlagSet("bundle import", flag.ContinueOnError)
		inFile := fs.String("f", "", "Input bundle JSON file")
		overwrite := fs.Bool("overwrite", true, "Overwrite existing items by name")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *inFile == "" {
			return errors.New("bundle import requires -f <bundle.json>")
		}
		data, err := os.ReadFile(*inFile)
		if err != nil {
			return err
		}
		var bundle json.RawMessage = data
		raw, err := client.do(http.MethodPost, "/panel/api/deploy/bundle/import", map[string]any{
			"bundle":    bundle,
			"overwrite": *overwrite,
		})
		if err != nil {
			return err
		}
		return writePrettyJSON(out, raw)
	default:
		return fmt.Errorf("unknown bundle subcommand %q", args[0])
	}
}

func writePrettyJSON(out io.Writer, raw json.RawMessage) error {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		_, err = fmt.Fprintln(out, string(raw))
		return err
	}
	_, err := fmt.Fprintln(out, buf.String())
	return err
}

func parseIntCSV(csv string) []int {
	if strings.TrimSpace(csv) == "" {
		return nil
	}
	var out []int
	for part := range strings.SplitSeq(csv, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func parseStrCSV(csv string) []string {
	if strings.TrimSpace(csv) == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(csv, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}
