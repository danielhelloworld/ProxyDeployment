package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mhsanaei/3x-ui/v3/internal/amneziawg"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/sub"
	"github.com/mhsanaei/3x-ui/v3/internal/util/random"
	wgutil "github.com/mhsanaei/3x-ui/v3/internal/util/wireguard"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// WizardProtocolGuide describes one guided deployment workflow for the UI and CLI.
type WizardProtocolGuide struct {
	Slug           string   `json:"slug" example:"vless-reality"`
	Name           string   `json:"name" example:"VLESS + REALITY"`
	Protocol       string   `json:"protocol" example:"vless"`
	Badge          string   `json:"badge" example:"Zero Domain"`
	RequiresDomain bool     `json:"requiresDomain" example:"false"`
	TLSModes       []string `json:"tlsModes"`
	Summary        string   `json:"summary" example:"Modern anti-DPI protocol without needing a domain or TLS cert"`
	BestFor        string   `json:"bestFor" example:"Direct low-latency VPS (HK / JP / SG / US)"`
	DefaultPort    int      `json:"defaultPort" example:"443"`
	DefaultNetwork string   `json:"defaultNetwork" example:"tcp"`
	Steps          []string `json:"steps"`
}

// WizardDeployRequest defines inputs collected by the guided protocol deployment wizard.
type WizardDeployRequest struct {
	ProtocolSlug         string   `json:"protocolSlug" validate:"required" example:"vless-reality"`
	NodeId               *int     `json:"nodeId,omitempty" example:"0"`
	RegionCode           string   `json:"regionCode" example:"JP"`
	Remark               string   `json:"remark" example:"🇯🇵 JP-VLESS-REALITY"`
	Listen               string   `json:"listen" example:""`
	Port                 int      `json:"port" example:"443"`
	ClientEmail          string   `json:"clientEmail" example:"jp-user-01"`
	ClientTotalGB        int64    `json:"clientTotalGB" example:"0"`
	ClientExpiryDays     int      `json:"clientExpiryDays" example:"0"`
	ClientLimitIP        int      `json:"clientLimitIp" example:"0"`
	Network              string   `json:"network" example:"tcp"`
	Domain               string   `json:"domain" example:""`
	TLSMode              string   `json:"tlsMode" example:"reality"`
	CertFile             string   `json:"certFile" example:""`
	KeyFile              string   `json:"keyFile" example:""`
	RealityDest          string   `json:"realityDest" example:"www.microsoft.com:443"`
	RealityServerNames   []string `json:"realityServerNames"`
	RealityFingerprint   string   `json:"realityFingerprint" example:"chrome"`
	WSPath               string   `json:"wsPath" example:"/ws"`
	XHTTPPath            string   `json:"xhttpPath" example:"/xhttp"`
	GRPCServiceName      string   `json:"grpcServiceName" example:"grpc"`
	HysteriaObfsPassword string   `json:"hysteriaObfsPassword" example:""`
	HysteriaUpMbps       int      `json:"hysteriaUpMbps" example:"100"`
	HysteriaDownMbps     int      `json:"hysteriaDownMbps" example:"200"`
	SSMethod             string   `json:"ssMethod" example:"2022-blake3-aes-128-gcm"`
	ShareAddress         string   `json:"shareAddress" example:""`
	ExportProfileId      int      `json:"exportProfileId" example:"0"`
	SaveBlueprintName    string   `json:"saveBlueprintName" example:""`
	CertDir              string   `json:"-"`
}

// WizardDeployResult returns the created inbound, generated credentials, links, and guidance.
type WizardDeployResult struct {
	Inbound          *model.Inbound    `json:"inbound"`
	ClientEmail      string            `json:"clientEmail" example:"jp-user-01"`
	GeneratedSecrets map[string]string `json:"generatedSecrets"`
	RawLinks         []string          `json:"rawLinks"`
	CustomLinks      []string          `json:"customLinks"`
	Warnings         []string          `json:"warnings"`
	NextSteps        []string          `json:"nextSteps"`
	BlueprintId      int               `json:"blueprintId" example:"0"`
}

func ProtocolGuides() []WizardProtocolGuide {
	return []WizardProtocolGuide{
		{
			Slug:           "vless-reality",
			Name:           "VLESS + REALITY",
			Protocol:       string(model.VLESS),
			Badge:          "Zero Domain",
			RequiresDomain: false,
			TLSModes:       []string{"reality"},
			Summary:        "Steals a real TLS 1.3 handshake with zero domain or certificate maintenance.",
			BestFor:        "Fresh VPS anywhere (HK / JP / SG / US / EU) for instant anti-DPI direct access.",
			DefaultPort:    443,
			DefaultNetwork: "tcp",
			Steps:          []string{"Select target node & region", "Verify free port & REALITY target SNI", "Review auto-generated UUID/x25519 keys", "Deploy & export custom links"},
		},
		{
			Slug:           "vless-tls",
			Name:           "VLESS + TLS (WS / XHTTP / gRPC)",
			Protocol:       string(model.VLESS),
			Badge:          "CDN & Domain Ready",
			RequiresDomain: true,
			TLSModes:       []string{"panel_cert", "existing_cert", "self_signed"},
			Summary:        "Standard TLS over WebSocket, XHTTP, or gRPC; works with any A-record domain or Cloudflare CDN.",
			BestFor:        "Domain-backed VPS, Cloudflare CDN proxy/preferred IP setups, and enterprise networks.",
			DefaultPort:    443,
			DefaultNetwork: "xhttp",
			Steps:          []string{"Select target node & transport (XHTTP/WS/gRPC)", "Enter any pointed domain & verify DNS/certificate", "Configure path & first client quota", "Deploy & customize CDN/direct links"},
		},
		{
			Slug:           "hysteria2",
			Name:           "Hysteria2 (QUIC)",
			Protocol:       string(model.Hysteria),
			Badge:          "High-Loss Accelerator",
			RequiresDomain: false,
			TLSModes:       []string{"self_signed", "panel_cert", "existing_cert"},
			Summary:        "UDP QUIC protocol built for congested long-haul links with optional Salamander obfuscation.",
			BestFor:        "US / Europe / high-packet-loss routes; works zero-domain with auto self-signed TLS or with a domain.",
			DefaultPort:    8443,
			DefaultNetwork: "udp",
			Steps:          []string{"Select node & bandwidth targets", "Pick self-signed (zero-domain) or domain cert", "Optional Salamander obfuscation password", "Deploy UDP inbound & verify firewall"},
		},
		{
			Slug:           "tuic",
			Name:           "TUIC v5 (QUIC)",
			Protocol:       string(model.TUIC),
			Badge:          "0-RTT Native UDP",
			RequiresDomain: false,
			TLSModes:       []string{"self_signed", "panel_cert", "existing_cert"},
			Summary:        "In-process native Go TUIC v5 server with BBR congestion control and 0-RTT handshake.",
			BestFor:        "Low-overhead QUIC tunneling and full-cone UDP relay on modern clients.",
			DefaultPort:    8444,
			DefaultNetwork: "udp",
			Steps:          []string{"Select node & UDP port", "Pick self-signed (zero-domain) or domain cert", "Auto-generate UUID + password", "Deploy & export TUIC links"},
		},
		{
			Slug:           "trojan-tls",
			Name:           "Trojan + TLS",
			Protocol:       string(model.Trojan),
			Badge:          "Universal Compat",
			RequiresDomain: true,
			TLSModes:       []string{"panel_cert", "existing_cert", "self_signed"},
			Summary:        "Classic HTTPS-mimicking TLS proxy supported by virtually every proxy client.",
			BestFor:        "Maximum client compatibility across Clash, Shadowrocket, Surge, sing-box, and v2rayN.",
			DefaultPort:    443,
			DefaultNetwork: "tcp",
			Steps:          []string{"Select node & transport (TCP/WS/gRPC)", "Bind domain & TLS certificate", "Auto-generate strong password", "Deploy & export links"},
		},
		{
			Slug:           "shadowsocks-2022",
			Name:           "Shadowsocks 2022",
			Protocol:       string(model.Shadowsocks),
			Badge:          "Zero Domain / Fast",
			RequiresDomain: false,
			TLSModes:       []string{"none"},
			Summary:        "Modern AEAD-2022 BLAKE3 cipher with ultra-low CPU overhead and zero domain requirement.",
			BestFor:        "Relay landing nodes, low-CPU VPS, and lightweight multi-device access.",
			DefaultPort:    20880,
			DefaultNetwork: "tcp,udp",
			Steps:          []string{"Select node & cipher (AES-128/256-GCM)", "Auto-pick free TCP+UDP port", "Auto-generate 2022 PSK keys", "Deploy & export SIP022 links"},
		},
		{
			Slug:           "amneziawg",
			Name:           "AmneziaWG 3.1",
			Protocol:       string(model.AmneziaWG),
			Badge:          "Anti-DPI VPN",
			RequiresDomain: false,
			TLSModes:       []string{"none"},
			Summary:        "Embedded userspace WireGuard with DPI obfuscation — no kernel module or domain needed.",
			BestFor:        "Full-tunnel gaming, VoIP, and strict DPI environments.",
			DefaultPort:    51820,
			DefaultNetwork: "udp",
			Steps:          []string{"Select node & UDP port", "Auto-generate Curve25519 keys & 3.1 junk params", "Assign tunnel subnet & peer", "Deploy & download .conf / subscription"},
		},
	}
}

// BuildWizardInbound constructs a validated 3x-ui model.Inbound from guided wizard inputs.
func BuildWizardInbound(userId int, req WizardDeployRequest) (inbound *model.Inbound, clientEmail string, secrets map[string]string, warnings []string, err error) {
	slug := strings.ToLower(strings.TrimSpace(req.ProtocolSlug))
	region := LookupRegion(req.RegionCode)

	var targetNodeID *int
	if req.NodeId != nil && *req.NodeId > 0 {
		id := *req.NodeId
		targetNodeID = &id
	}

	port := req.Port
	if port <= 0 {
		used := collectUsedInboundPorts(targetNodeID)
		port = pickFreePort(defaultPortForSlug(slug), used)
	}

	email := strings.TrimSpace(req.ClientEmail)
	if email == "" {
		suffix := strings.ToLower(random.Seq(6))
		prefix := strings.ToLower(region.Code)
		if prefix == "" || prefix == "other" {
			prefix = "vps"
		}
		email = fmt.Sprintf("%s-%s-%s", prefix, shortSlug(slug), suffix)
	}

	remark := strings.TrimSpace(req.Remark)
	if remark == "" {
		remark = fmt.Sprintf("%s-%s", region.DefaultRemarkPrefix, strings.ToUpper(slug))
	}

	var expiryTime int64
	if req.ClientExpiryDays > 0 {
		expiryTime = time.Now().Add(time.Duration(req.ClientExpiryDays) * 24 * time.Hour).UnixMilli()
	}
	totalBytes := req.ClientTotalGB * 1024 * 1024 * 1024
	subID := random.Seq(16)

	secrets = make(map[string]string)
	inbound = &model.Inbound{
		UserId:   userId,
		Remark:   remark,
		Enable:   true,
		Listen:   strings.TrimSpace(req.Listen),
		Port:     port,
		NodeID:   targetNodeID,
		Sniffing: `{"enabled":true,"destOverride":["http","tls","quic","fakedns"],"metadataOnly":false,"routeOnly":false}`,
	}
	if addr := strings.TrimSpace(req.ShareAddress); addr != "" {
		inbound.ShareAddrStrategy = "custom"
		inbound.ShareAddr = addr
	}

	switch slug {
	case "vless-reality":
		err = buildVlessReality(inbound, req, region, email, subID, totalBytes, expiryTime, secrets)
	case "vless-tls":
		warnings, err = buildVlessTLS(inbound, req, email, subID, totalBytes, expiryTime, secrets)
	case "hysteria2":
		warnings, err = buildHysteria2(inbound, req, email, subID, totalBytes, expiryTime, secrets)
	case "tuic":
		warnings, err = buildTUIC(inbound, req, email, subID, totalBytes, expiryTime, secrets)
	case "trojan-tls":
		warnings, err = buildTrojanTLS(inbound, req, email, subID, totalBytes, expiryTime, secrets)
	case "shadowsocks-2022":
		err = buildShadowsocks2022(inbound, req, email, subID, totalBytes, expiryTime, secrets)
	case "amneziawg":
		err = buildAmneziaWG(inbound, req, email, subID, totalBytes, expiryTime, secrets)
	default:
		return nil, "", nil, nil, fmt.Errorf("unsupported wizard protocol: %q", req.ProtocolSlug)
	}
	if err != nil {
		return nil, "", nil, nil, err
	}

	inbound.Tag = fmt.Sprintf("inbound-%s-%d-%s", shortSlug(slug), inbound.Port, strings.ToLower(random.Seq(4)))
	return inbound, email, secrets, warnings, nil
}

// ExecuteWizardDeploy creates the guided inbound via InboundService (respecting runtime.Runtime) and builds links.
func ExecuteWizardDeploy(userId int, requestHost string, req WizardDeployRequest) (*WizardDeployResult, error) {
	inbound, email, secrets, warnings, err := BuildWizardInbound(userId, req)
	if err != nil {
		return nil, err
	}

	inboundSvc := &service.InboundService{}
	created, _, err := inboundSvc.AddInbound(inbound)
	if err != nil {
		return nil, err
	}

	host := resolveWizardLinkHost(requestHost, req)
	rawLinks := sub.NewLinkProvider().LinksForClient(host, created, email)
	customLinks := rawLinks

	var profile *model.DeployExportProfile
	if req.ExportProfileId > 0 {
		profile, _ = GetExportProfileByID(req.ExportProfileId)
	}
	meta := resolveNodeMetaForInbound(created)
	if profile != nil || meta != nil {
		customLinks = ApplyExportProfileToLinks(rawLinks, profile, meta, created, email)
	}

	blueprintID := 0
	if bpName := strings.TrimSpace(req.SaveBlueprintName); bpName != "" {
		bp, bpErr := SaveBlueprintFromWizard(bpName, req)
		if bpErr == nil && bp != nil {
			blueprintID = bp.Id
		} else if bpErr != nil {
			warnings = append(warnings, fmt.Sprintf("blueprint not saved: %v", bpErr))
		}
	}

	nextSteps := buildNextSteps(created, req)
	return &WizardDeployResult{
		Inbound:          created,
		ClientEmail:      email,
		GeneratedSecrets: secrets,
		RawLinks:         rawLinks,
		CustomLinks:      customLinks,
		Warnings:         warnings,
		NextSteps:        nextSteps,
		BlueprintId:      blueprintID,
	}, nil
}

func buildVlessReality(inbound *model.Inbound, req WizardDeployRequest, region RegionPreset, email, subID string, totalBytes, expiryTime int64, secrets map[string]string) error {
	inbound.Protocol = model.VLESS
	clientUUID := uuid.NewString()
	privKey, pubKey, err := GenerateX25519Keypair()
	if err != nil {
		return err
	}
	shortIDs := GenerateShortIDs(2)

	dest := strings.TrimSpace(req.RealityDest)
	if dest == "" {
		if len(region.RealityTargets) > 0 {
			dest = region.RealityTargets[0]
		} else {
			dest = "www.microsoft.com:443"
		}
	}
	serverNames := req.RealityServerNames
	if len(serverNames) == 0 {
		hostOnly := strings.Split(dest, ":")[0]
		serverNames = []string{hostOnly}
	}
	fp := strings.TrimSpace(req.RealityFingerprint)
	if fp == "" {
		fp = "chrome"
	}

	network := strings.ToLower(strings.TrimSpace(req.Network))
	if network == "" {
		network = "tcp"
	}
	flow := ""
	if network == "tcp" || network == "raw" {
		network = "tcp"
		flow = "xtls-rprx-vision"
	}

	settingsMap := map[string]any{
		"clients": []map[string]any{{
			"id":         clientUUID,
			"flow":       flow,
			"email":      email,
			"limitIp":    req.ClientLimitIP,
			"totalGB":    totalBytes,
			"expiryTime": expiryTime,
			"enable":     true,
			"subId":      subID,
		}},
		"decryption": "none",
		"fallbacks":  []any{},
	}
	streamMap := map[string]any{
		"network":  network,
		"security": "reality",
		"realitySettings": map[string]any{
			"show":        false,
			"xver":        0,
			"dest":        dest,
			"serverNames": serverNames,
			"privateKey":  privKey,
			"minClient":   "",
			"maxClient":   "",
			"maxTimediff": 0,
			"shortIds":    shortIDs,
			"settings": map[string]any{
				"publicKey":   pubKey,
				"fingerprint": fp,
				"serverName":  "",
				"spiderX":     "/",
			},
		},
	}
	if network == "xhttp" {
		path := strings.TrimSpace(req.XHTTPPath)
		if path == "" {
			path = "/" + strings.ToLower(random.Seq(8))
		}
		streamMap["xhttpSettings"] = map[string]any{"path": path, "mode": "auto"}
	} else if network == "grpc" {
		svcName := strings.TrimSpace(req.GRPCServiceName)
		if svcName == "" {
			svcName = strings.ToLower(random.Seq(8))
		}
		streamMap["grpcSettings"] = map[string]any{"serviceName": svcName}
	} else {
		streamMap["tcpSettings"] = map[string]any{"acceptProxyProtocol": false, "header": map[string]any{"type": "none"}}
	}

	secrets["uuid"] = clientUUID
	secrets["publicKey"] = pubKey
	secrets["shortId"] = shortIDs[0]
	secrets["dest"] = dest
	return marshalInboundJSON(inbound, settingsMap, streamMap)
}

func buildVlessTLS(inbound *model.Inbound, req WizardDeployRequest, email, subID string, totalBytes, expiryTime int64, secrets map[string]string) ([]string, error) {
	inbound.Protocol = model.VLESS
	clientUUID := uuid.NewString()
	certFile, keyFile, pin, warnings, err := resolveTLSCertPair(req, "vless-tls")
	if err != nil {
		return nil, err
	}

	network := strings.ToLower(strings.TrimSpace(req.Network))
	if network == "" {
		network = "xhttp"
	}
	domain := strings.TrimSpace(req.Domain)

	settingsMap := map[string]any{
		"clients": []map[string]any{{
			"id":         clientUUID,
			"flow":       "",
			"email":      email,
			"limitIp":    req.ClientLimitIP,
			"totalGB":    totalBytes,
			"expiryTime": expiryTime,
			"enable":     true,
			"subId":      subID,
		}},
		"decryption": "none",
		"fallbacks":  []any{},
	}

	tlsSettings := buildStandardTLSSettings(domain, certFile, keyFile, network)
	streamMap := map[string]any{
		"network":     network,
		"security":    "tls",
		"tlsSettings": tlsSettings,
	}
	switch network {
	case "ws":
		path := strings.TrimSpace(req.WSPath)
		if path == "" {
			path = "/" + strings.ToLower(random.Seq(8))
		}
		streamMap["wsSettings"] = map[string]any{"path": path, "host": domain}
		secrets["path"] = path
	case "grpc":
		svcName := strings.TrimSpace(req.GRPCServiceName)
		if svcName == "" {
			svcName = strings.ToLower(random.Seq(8))
		}
		streamMap["grpcSettings"] = map[string]any{"serviceName": svcName, "authority": domain}
		secrets["serviceName"] = svcName
	default:
		streamMap["network"] = "xhttp"
		path := strings.TrimSpace(req.XHTTPPath)
		if path == "" {
			path = "/" + strings.ToLower(random.Seq(8))
		}
		streamMap["xhttpSettings"] = map[string]any{"path": path, "host": domain, "mode": "auto"}
		secrets["path"] = path
	}

	if domain != "" && inbound.ShareAddr == "" {
		inbound.ShareAddrStrategy = "custom"
		inbound.ShareAddr = domain
	}
	secrets["uuid"] = clientUUID
	if pin != "" {
		secrets["certSha256"] = pin
	}
	return warnings, marshalInboundJSON(inbound, settingsMap, streamMap)
}

func buildHysteria2(inbound *model.Inbound, req WizardDeployRequest, email, subID string, totalBytes, expiryTime int64, secrets map[string]string) ([]string, error) {
	inbound.Protocol = model.Hysteria
	authToken := random.Seq(24)
	certFile, keyFile, pin, warnings, err := resolveTLSCertPair(req, "hysteria2")
	if err != nil {
		return nil, err
	}

	upMbps := req.HysteriaUpMbps
	if upMbps <= 0 {
		upMbps = 100
	}
	downMbps := req.HysteriaDownMbps
	if downMbps <= 0 {
		downMbps = 200
	}

	settingsMap := map[string]any{
		"version": 2,
		"clients": []map[string]any{{
			"auth":       authToken,
			"email":      email,
			"limitIp":    req.ClientLimitIP,
			"totalGB":    totalBytes,
			"expiryTime": expiryTime,
			"enable":     true,
			"subId":      subID,
		}},
	}
	domain := strings.TrimSpace(req.Domain)
	if domain == "" {
		domain = "bing.com"
	}
	tlsSettings := buildStandardTLSSettings(domain, certFile, keyFile, "hysteria")
	streamMap := map[string]any{
		"network":     "hysteria",
		"security":    "tls",
		"tlsSettings": tlsSettings,
		"hysteriaSettings": map[string]any{
			"version": 2,
			"up":      fmt.Sprintf("%d mbps", upMbps),
			"down":    fmt.Sprintf("%d mbps", downMbps),
		},
	}
	if obfs := strings.TrimSpace(req.HysteriaObfsPassword); obfs != "" {
		streamMap["finalmask"] = map[string]any{
			"udp": []map[string]any{{
				"type":     "salamander",
				"settings": map[string]any{"password": obfs},
			}},
		}
		secrets["obfsPassword"] = obfs
	}

	secrets["auth"] = authToken
	if pin != "" {
		secrets["certSha256"] = pin
	}
	return warnings, marshalInboundJSON(inbound, settingsMap, streamMap)
}

func buildTUIC(inbound *model.Inbound, req WizardDeployRequest, email, subID string, totalBytes, expiryTime int64, secrets map[string]string) ([]string, error) {
	inbound.Protocol = model.TUIC
	clientUUID := uuid.NewString()
	password := random.Seq(20)
	certFile, keyFile, pin, warnings, err := resolveTLSCertPair(req, "tuic")
	if err != nil {
		return nil, err
	}
	sni := strings.TrimSpace(req.Domain)
	if sni == "" {
		sni = "bing.com"
	}

	settingsMap := map[string]any{
		"certificate":               certFile,
		"private_key":               keyFile,
		"congestion_control":        "bbr",
		"alpn":                      []string{"h3"},
		"udp_relay_mode":            "native",
		"zero_rtt_handshake":        true,
		"log_level":                 "warn",
		"max_idle_time":             15,
		"authentication_timeout":    1000,
		"max_udp_relay_packet_size": 1500,
		"sni":                       sni,
		"clients": []map[string]any{{
			"id":         clientUUID,
			"uuid":       clientUUID,
			"password":   password,
			"email":      email,
			"limitIp":    req.ClientLimitIP,
			"totalGB":    totalBytes,
			"expiryTime": expiryTime,
			"enable":     true,
			"subId":      subID,
		}},
	}
	secrets["uuid"] = clientUUID
	secrets["password"] = password
	if pin != "" {
		secrets["certSha256"] = pin
	}
	return warnings, marshalInboundJSON(inbound, settingsMap, map[string]any{})
}

func buildTrojanTLS(inbound *model.Inbound, req WizardDeployRequest, email, subID string, totalBytes, expiryTime int64, secrets map[string]string) ([]string, error) {
	inbound.Protocol = model.Trojan
	password := random.Seq(20)
	certFile, keyFile, pin, warnings, err := resolveTLSCertPair(req, "trojan-tls")
	if err != nil {
		return nil, err
	}
	network := strings.ToLower(strings.TrimSpace(req.Network))
	if network == "" {
		network = "tcp"
	}
	domain := strings.TrimSpace(req.Domain)

	settingsMap := map[string]any{
		"clients": []map[string]any{{
			"password":   password,
			"email":      email,
			"limitIp":    req.ClientLimitIP,
			"totalGB":    totalBytes,
			"expiryTime": expiryTime,
			"enable":     true,
			"subId":      subID,
		}},
		"fallbacks": []any{},
	}
	streamMap := map[string]any{
		"network":     network,
		"security":    "tls",
		"tlsSettings": buildStandardTLSSettings(domain, certFile, keyFile, network),
	}
	if network == "ws" {
		path := strings.TrimSpace(req.WSPath)
		if path == "" {
			path = "/" + strings.ToLower(random.Seq(8))
		}
		streamMap["wsSettings"] = map[string]any{"path": path, "host": domain}
		secrets["path"] = path
	} else if network == "grpc" {
		svcName := strings.TrimSpace(req.GRPCServiceName)
		if svcName == "" {
			svcName = strings.ToLower(random.Seq(8))
		}
		streamMap["grpcSettings"] = map[string]any{"serviceName": svcName, "authority": domain}
		secrets["serviceName"] = svcName
	} else {
		streamMap["tcpSettings"] = map[string]any{"acceptProxyProtocol": false, "header": map[string]any{"type": "none"}}
	}
	if domain != "" && inbound.ShareAddr == "" {
		inbound.ShareAddrStrategy = "custom"
		inbound.ShareAddr = domain
	}
	secrets["password"] = password
	if pin != "" {
		secrets["certSha256"] = pin
	}
	return warnings, marshalInboundJSON(inbound, settingsMap, streamMap)
}

func buildShadowsocks2022(inbound *model.Inbound, req WizardDeployRequest, email, subID string, totalBytes, expiryTime int64, secrets map[string]string) error {
	inbound.Protocol = model.Shadowsocks
	method := strings.TrimSpace(req.SSMethod)
	if method == "" {
		method = "2022-blake3-aes-128-gcm"
	}
	serverKey, err := GenerateSS2022Key(method)
	if err != nil {
		return err
	}
	clientKey, err := GenerateSS2022Key(method)
	if err != nil {
		return err
	}

	settingsMap := map[string]any{
		"method":   method,
		"password": serverKey,
		"network":  "tcp,udp",
		"clients": []map[string]any{{
			"password":   clientKey,
			"email":      email,
			"limitIp":    req.ClientLimitIP,
			"totalGB":    totalBytes,
			"expiryTime": expiryTime,
			"enable":     true,
			"subId":      subID,
		}},
	}
	secrets["method"] = method
	secrets["serverKey"] = serverKey
	secrets["clientKey"] = clientKey
	return marshalInboundJSON(inbound, settingsMap, map[string]any{})
}

func buildAmneziaWG(inbound *model.Inbound, req WizardDeployRequest, email, subID string, totalBytes, expiryTime int64, secrets map[string]string) error {
	inbound.Protocol = model.AmneziaWG
	srvPriv, srvPub, err := wgutil.GenerateWireguardKeypair()
	if err != nil {
		return err
	}
	cliPriv, cliPub, err := wgutil.GenerateWireguardKeypair()
	if err != nil {
		return err
	}
	psk, err := wgutil.GenerateWireguardPSK()
	if err != nil {
		return err
	}
	obfs := amneziawg.GenerateObfuscation31()

	server := &amneziawg.ServerSettings{
		PrivateKey:             srvPriv,
		PublicKey:              srvPub,
		SubnetIP:               "10.8.8.1",
		SubnetCIDR:             24,
		MTU:                    amneziawg.DefaultMTU,
		PrimaryDNS:             "1.1.1.1",
		SecondaryDNS:           "8.8.8.8",
		ClientAllowedIPs:       "0.0.0.0/0, ::/0",
		Jc:                     obfs.Jc,
		Jmin:                   obfs.Jmin,
		Jmax:                   obfs.Jmax,
		S1:                     obfs.S1,
		S2:                     obfs.S2,
		S3:                     obfs.S3,
		S4:                     obfs.S4,
		H1:                     obfs.H1,
		H2:                     obfs.H2,
		H3:                     obfs.H3,
		H4:                     obfs.H4,
		I1:                     obfs.I1,
		HeaderProtectionKey:    obfs.HeaderProtectionKey,
		ContentPaddingAddition: obfs.ContentPaddingAddition,
		RekeyAfterTime:         obfs.RekeyAfterTime,
		RekeyTimeout:           obfs.RekeyTimeout,
		RejectAfterTime:        obfs.RejectAfterTime,
		KeepaliveTimeout:       obfs.KeepaliveTimeout,
		MaxHandshakeAttempts:   obfs.MaxHandshakeAttempts,
		RandomTrailers:         obfs.RandomTrailers,
		DisableCookies:         obfs.DisableCookies,
	}
	settings := amneziawg.InboundSettings{
		Server: server,
		Clients: []model.Client{{
			Email:        email,
			Enable:       true,
			SubID:        subID,
			TotalGB:      totalBytes,
			ExpiryTime:   expiryTime,
			PrivateKey:   cliPriv,
			PublicKey:    cliPub,
			PreSharedKey: psk,
			AllowedIPs:   []string{"10.8.8.2/32"},
		}},
	}
	secrets["serverPublicKey"] = srvPub
	secrets["clientPublicKey"] = cliPub
	return marshalInboundJSON(inbound, settings, map[string]any{})
}

func resolveTLSCertPair(req WizardDeployRequest, slug string) (certFile, keyFile, pin string, warnings []string, err error) {
	mode := strings.ToLower(strings.TrimSpace(req.TLSMode))
	if mode == "" {
		if strings.TrimSpace(req.CertFile) != "" && strings.TrimSpace(req.KeyFile) != "" {
			mode = "existing_cert"
		} else if slug == "hysteria2" || slug == "tuic" {
			mode = "self_signed"
		} else {
			mode = "panel_cert"
		}
	}

	switch mode {
	case "existing_cert":
		certFile = strings.TrimSpace(req.CertFile)
		keyFile = strings.TrimSpace(req.KeyFile)
		if certFile == "" || keyFile == "" {
			return "", "", "", nil, errors.New("certFile and keyFile are required when tlsMode=existing_cert")
		}
		return certFile, keyFile, "", nil, nil
	case "panel_cert":
		settingSvc := &service.SettingService{}
		cf, _ := settingSvc.GetCertFile()
		kf, _ := settingSvc.GetKeyFile()
		if strings.TrimSpace(cf) != "" && strings.TrimSpace(kf) != "" {
			return strings.TrimSpace(cf), strings.TrimSpace(kf), "", nil, nil
		}
		// Fall back cleanly to an auto-generated self-signed cert so deployment is never blocked.
		warnings = append(warnings, "Panel TLS certificate is not configured; generated a self-signed certificate. Point your domain A record and run HTTP-01 ACME later for trusted TLS.")
		certFile, keyFile, pin, err = GenerateSelfSignedCert(req.Domain, req.CertDir)
		return certFile, keyFile, pin, warnings, err
	case "self_signed":
		certFile, keyFile, pin, err = GenerateSelfSignedCert(req.Domain, req.CertDir)
		if err != nil {
			return "", "", "", nil, err
		}
		warnings = append(warnings, "Using auto-generated self-signed certificate; enable insecure/allowInsecure or cert pinning on clients.")
		return certFile, keyFile, pin, warnings, nil
	default:
		return "", "", "", nil, fmt.Errorf("unsupported tlsMode: %q", mode)
	}
}

func buildStandardTLSSettings(domain, certFile, keyFile, network string) map[string]any {
	alpn := []string{"h2", "http/1.1"}
	switch network {
	case "ws":
		alpn = []string{"http/1.1"}
	case "grpc":
		alpn = []string{"h2"}
	case "hysteria":
		alpn = []string{"h3"}
	}
	return map[string]any{
		"serverName": domain,
		"minVersion": "1.2",
		"maxVersion": "1.3",
		"alpn":       alpn,
		"certificates": []map[string]any{{
			"certificateFile": certFile,
			"keyFile":         keyFile,
		}},
		"settings": map[string]any{
			"allowInsecure": false,
			"fingerprint":   "chrome",
		},
	}
}

func marshalInboundJSON(inbound *model.Inbound, settings any, stream any) error {
	sBytes, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	stBytes, err := json.MarshalIndent(stream, "", "  ")
	if err != nil {
		return err
	}
	inbound.Settings = string(sBytes)
	inbound.StreamSettings = string(stBytes)
	return nil
}

func defaultPortForSlug(slug string) int {
	switch slug {
	case "vless-reality", "vless-tls", "trojan-tls":
		return 443
	case "hysteria2":
		return 8443
	case "tuic":
		return 8444
	case "shadowsocks-2022":
		return 20880
	case "amneziawg":
		return 51820
	default:
		return 24443
	}
}

func shortSlug(slug string) string {
	switch slug {
	case "vless-reality":
		return "vless-r"
	case "vless-tls":
		return "vless-tls"
	case "hysteria2":
		return "hy2"
	case "tuic":
		return "tuic"
	case "trojan-tls":
		return "trojan"
	case "shadowsocks-2022":
		return "ss2022"
	case "amneziawg":
		return "awg"
	default:
		return "proxy"
	}
}

func resolveWizardLinkHost(requestHost string, req WizardDeployRequest) string {
	if addr := strings.TrimSpace(req.ShareAddress); addr != "" {
		return addr
	}
	if d := strings.TrimSpace(req.Domain); d != "" {
		return d
	}
	if req.NodeId != nil && *req.NodeId > 0 {
		var node model.Node
		if err := database.GetDB().First(&node, *req.NodeId).Error; err == nil && node.Address != "" {
			return node.Address
		}
	}
	if meta, _ := GetOrInitLocalNodeMeta(); meta != nil && meta.PublicIPv4 != "" {
		return meta.PublicIPv4
	}
	return requestHost
}

func buildNextSteps(inbound *model.Inbound, req WizardDeployRequest) []string {
	proto := "tcp"
	if inbound.Protocol == model.Hysteria || inbound.Protocol == model.TUIC || inbound.Protocol == model.AmneziaWG || inbound.Protocol == model.WireGuard {
		proto = "udp"
	} else if inbound.Protocol == model.Shadowsocks {
		proto = "tcp/udp"
	}
	steps := []string{
		fmt.Sprintf("Ensure VPS firewall allows %s port %d.", strings.ToUpper(proto), inbound.Port),
		"Test the exported link or subscribe via Multi-Client Subscription Studio.",
	}
	if strings.TrimSpace(req.Domain) != "" && strings.EqualFold(req.TLSMode, "self_signed") {
		steps = append(steps, fmt.Sprintf("Optional trusted TLS: point %s A record to this VPS and run `x-ui` ACME HTTP-01 cert issuance.", req.Domain))
	}
	return steps
}
