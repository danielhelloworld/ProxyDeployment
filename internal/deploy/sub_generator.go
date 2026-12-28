package deploy

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	yaml "github.com/goccy/go-yaml"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/sub"
)

// SubRenderRequest renders a multi-client node-group subscription config from a saved or inline profile.
type SubRenderRequest struct {
	ProfileId       int                     `json:"profileId" example:"1"`
	InlineProfile   *model.DeploySubProfile `json:"inlineProfile,omitempty"`
	Target          string                  `json:"target" example:"mihomo"`
	ExportProfileId int                     `json:"exportProfileId" example:"0"`
	Host            string                  `json:"host" example:""`
}

// SubRenderResult holds the compiled client subscription file and group summary.
type SubRenderResult struct {
	Target      string   `json:"target" example:"mihomo"`
	Filename    string   `json:"filename" example:"3x-ui-mihomo.yaml"`
	ContentType string   `json:"contentType" example:"text/yaml; charset=utf-8"`
	NodeCount   int      `json:"nodeCount" example:"4"`
	GroupCount  int      `json:"groupCount" example:"5"`
	Groups      []string `json:"groups"`
	Content     string   `json:"content"`
}

// ProxyNodeIR is the protocol-normalized intermediate representation fed to every client renderer.
type ProxyNodeIR struct {
	Name              string
	Protocol          string
	Server            string
	Port              int
	UUID              string
	Password          string
	Method            string
	Flow              string
	Network           string
	Path              string
	Host              string
	ServiceName       string
	Security          string
	SNI               string
	Fingerprint       string
	PublicKey         string
	ShortID           string
	ALPN              []string
	Insecure          bool
	Obfs              string
	ObfsPassword      string
	CongestionControl string
	UDPRelayMode      string
	ZeroRTT           bool
	RegionCode        string
	RegionName        string
	CountryFlag       string
	NodeId            int
	InboundId         int
	RawURI            string
}

// PortableBundle packages all deploy presets, region metadata, blueprints, and sub templates for migration.
type PortableBundle struct {
	Version        string                      `json:"version" example:"1"`
	ExportedAt     int64                       `json:"exportedAt" example:"1765350000"`
	DeployMode     string                      `json:"deployMode" example:"local"`
	NodeMetas      []model.DeployNodeMeta      `json:"nodeMetas"`
	Blueprints     []model.DeployBlueprint     `json:"blueprints"`
	ExportProfiles []model.DeployExportProfile `json:"exportProfiles"`
	SubProfiles    []model.DeploySubProfile    `json:"subProfiles"`
}

// BundleImportRequest imports a previously exported PortableBundle.
type BundleImportRequest struct {
	Bundle    PortableBundle `json:"bundle"`
	Overwrite bool           `json:"overwrite" example:"true"`
}

// BundleImportReport summarizes imported/updated records from a PortableBundle.
type BundleImportReport struct {
	NodeMetas      int `json:"nodeMetas" example:"2"`
	Blueprints     int `json:"blueprints" example:"3"`
	ExportProfiles int `json:"exportProfiles" example:"2"`
	SubProfiles    int `json:"subProfiles" example:"1"`
}

// RenderMultiClientSubscription compiles local and remote node inbounds into a grouped client config.
func RenderMultiClientSubscription(requestHost string, req SubRenderRequest) (*SubRenderResult, error) {
	profile, err := resolveSubProfile(req)
	if err != nil {
		return nil, err
	}
	target := strings.ToLower(strings.TrimSpace(req.Target))
	if target == "" {
		target = strings.ToLower(strings.TrimSpace(profile.DefaultTarget))
	}
	if target == "" {
		target = "mihomo"
	}

	nodes, err := collectNodesForProfile(requestHost, req.Host, req.ExportProfileId, profile)
	if err != nil {
		return nil, err
	}
	if len(nodes) == 0 {
		return nil, errors.New("no enabled proxy nodes matched this subscription profile")
	}

	deduplicateNodeNames(nodes)
	groups := buildPolicyGroups(nodes, profile)

	switch target {
	case "mihomo", "clash":
		content, err := renderMihomoYAML(nodes, groups, profile)
		if err != nil {
			return nil, err
		}
		return &SubRenderResult{
			Target:      target,
			Filename:    sanitizeFilename(profile.Name, target+".yaml"),
			ContentType: "text/yaml; charset=utf-8",
			NodeCount:   len(nodes),
			GroupCount:  len(groups),
			Groups:      groupNames(groups),
			Content:     content,
		}, nil
	case "singbox", "sing-box":
		content, err := renderSingBoxJSON(nodes, groups, profile)
		if err != nil {
			return nil, err
		}
		return &SubRenderResult{
			Target:      "singbox",
			Filename:    sanitizeFilename(profile.Name, "sing-box.json"),
			ContentType: "application/json; charset=utf-8",
			NodeCount:   len(nodes),
			GroupCount:  len(groups),
			Groups:      groupNames(groups),
			Content:     content,
		}, nil
	case "shadowrocket", "surge":
		content := renderAppleINI(nodes, groups, profile)
		return &SubRenderResult{
			Target:      target,
			Filename:    sanitizeFilename(profile.Name, target+".conf"),
			ContentType: "text/plain; charset=utf-8",
			NodeCount:   len(nodes),
			GroupCount:  len(groups),
			Groups:      groupNames(groups),
			Content:     content,
		}, nil
	case "v2ray", "base64":
		raw := joinNodeURIs(nodes)
		return &SubRenderResult{
			Target:      "v2ray",
			Filename:    sanitizeFilename(profile.Name, "v2ray-base64.txt"),
			ContentType: "text/plain; charset=utf-8",
			NodeCount:   len(nodes),
			GroupCount:  0,
			Groups:      nil,
			Content:     base64.StdEncoding.EncodeToString([]byte(raw)),
		}, nil
	case "uri", "raw":
		return &SubRenderResult{
			Target:      "uri",
			Filename:    sanitizeFilename(profile.Name, "links.txt"),
			ContentType: "text/plain; charset=utf-8",
			NodeCount:   len(nodes),
			GroupCount:  0,
			Groups:      nil,
			Content:     joinNodeURIs(nodes),
		}, nil
	default:
		return nil, fmt.Errorf("unsupported subscription target: %q", target)
	}
}

func resolveSubProfile(req SubRenderRequest) (*model.DeploySubProfile, error) {
	if req.InlineProfile != nil {
		p := *req.InlineProfile
		if p.Name == "" {
			p.Name = "custom-subscription"
		}
		if p.TestURL == "" {
			p.TestURL = "https://www.gstatic.com/generate_204"
		}
		if p.TestInterval <= 0 {
			p.TestInterval = 300
		}
		if p.RoutingMode == "" {
			p.RoutingMode = "bypass_cn"
		}
		return &p, nil
	}
	if req.ProfileId > 0 {
		return GetSubProfileByID(req.ProfileId)
	}
	return &model.DeploySubProfile{
		Name:           "default-subscription",
		DefaultTarget:  "mihomo",
		GroupByRegion:  true,
		EnableAutoTest: true,
		EnableFallback: true,
		RoutingMode:    "bypass_cn",
		TestURL:        "https://www.gstatic.com/generate_204",
		TestInterval:   300,
	}, nil
}

func collectNodesForProfile(requestHost, explicitHost string, exportProfileOverride int, profile *model.DeploySubProfile) ([]ProxyNodeIR, error) {
	inbounds, err := loadAllEnabledInboundsForSub()
	if err != nil {
		return nil, err
	}
	metasByNode := loadNodeMetaMap()

	exportID := profile.ExportProfileId
	if exportProfileOverride > 0 {
		exportID = exportProfileOverride
	}
	var exportProfile *model.DeployExportProfile
	if exportID > 0 {
		exportProfile, _ = GetExportProfileByID(exportID)
	}

	host := strings.TrimSpace(explicitHost)
	if host == "" {
		if m := metasByNode[0]; m != nil && m.PublicIPv4 != "" {
			host = m.PublicIPv4
		} else {
			host = requestHost
		}
	}

	provider := sub.NewLinkProvider()
	out := make([]ProxyNodeIR, 0)

	for _, ib := range inbounds {
		if ib.ExcludeFromSub {
			continue
		}
		nodeID := 0
		if ib.NodeID != nil && *ib.NodeID > 0 {
			nodeID = *ib.NodeID
		}
		if len(profile.IncludeNodeIds) > 0 && !slices.Contains(profile.IncludeNodeIds, nodeID) {
			continue
		}

		meta := metasByNode[nodeID]
		region := LookupRegion("")
		if meta != nil && meta.RegionCode != "" {
			region = LookupRegion(meta.RegionCode)
		}
		if len(profile.IncludeRegions) > 0 && !containsFold(profile.IncludeRegions, region.Code) {
			continue
		}
		if len(profile.IncludeProtocols) > 0 && !containsFold(profile.IncludeProtocols, string(ib.Protocol)) {
			continue
		}

		emails := resolveInboundEmails(ib, profile.ClientEmail)
		if len(emails) > 0 && profile.ClientEmail == "" {
			// Default to first active client per inbound to avoid duplicating identical endpoints in node-group packs.
			emails = emails[:1]
		}
		for _, email := range emails {
			rawLinks := provider.LinksForClient(host, ib, email)
			for _, raw := range rawLinks {
				custom := RewriteProtocolURI(raw, exportProfile, meta, ib, email)
				ir, ok := parseURIToNodeIR(custom, region, nodeID, ib.Id, ib.Remark)
				if ok {
					out = append(out, ir)
				}
			}
		}
	}
	return out, nil
}

func parseURIToNodeIR(uri string, region RegionPreset, nodeID, inboundID int, fallbackName string) (ProxyNodeIR, bool) {
	lower := strings.ToLower(strings.TrimSpace(uri))
	if strings.HasPrefix(lower, "vmess://") {
		return parseVMessIR(uri, region, nodeID, inboundID, fallbackName)
	}
	u, err := url.Parse(uri)
	if err != nil || u.Hostname() == "" {
		return ProxyNodeIR{}, false
	}
	port, _ := strconv.Atoi(u.Port())
	if port <= 0 {
		port = 443
	}
	q := u.Query()
	name := u.Fragment
	if name == "" {
		name = fallbackName
	}
	alpn := splitCSV(q.Get("alpn"))
	ir := ProxyNodeIR{
		Name:        name,
		Server:      u.Hostname(),
		Port:        port,
		Network:     strings.ToLower(q.Get("type")),
		Path:        q.Get("path"),
		Host:        q.Get("host"),
		ServiceName: q.Get("serviceName"),
		Security:    strings.ToLower(q.Get("security")),
		SNI:         q.Get("sni"),
		Fingerprint: q.Get("fp"),
		PublicKey:   q.Get("pbk"),
		ShortID:     q.Get("sid"),
		ALPN:        alpn,
		RegionCode:  region.Code,
		RegionName:  region.Name,
		CountryFlag: region.Flag,
		NodeId:      nodeID,
		InboundId:   inboundID,
		RawURI:      uri,
	}
	if ir.Host == "" {
		ir.Host = q.Get("authority")
	}
	if ir.Network == "" {
		ir.Network = "tcp"
	}

	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "vless":
		ir.Protocol = "vless"
		ir.UUID = u.User.Username()
		ir.Flow = q.Get("flow")
		ir.Insecure = q.Get("allowInsecure") == "1" || q.Get("allowInsecure") == "true"
	case "trojan":
		ir.Protocol = "trojan"
		ir.Password = u.User.Username()
		if ir.Security == "" {
			ir.Security = "tls"
		}
		ir.Insecure = q.Get("allowInsecure") == "1" || q.Get("allowInsecure") == "true"
	case "hysteria2", "hy2":
		ir.Protocol = "hysteria2"
		ir.Password = u.User.Username()
		ir.Security = "tls"
		ir.Obfs = q.Get("obfs")
		ir.ObfsPassword = q.Get("obfs-password")
		ir.Insecure = q.Get("insecure") == "1" || q.Get("insecure") == "true"
	case "tuic":
		ir.Protocol = "tuic"
		ir.UUID = u.User.Username()
		ir.Password, _ = u.User.Password()
		ir.Security = "tls"
		ir.CongestionControl = q.Get("congestion_control")
		if ir.CongestionControl == "" {
			ir.CongestionControl = "bbr"
		}
		ir.UDPRelayMode = q.Get("udp_relay_mode")
		if ir.UDPRelayMode == "" {
			ir.UDPRelayMode = "native"
		}
		ir.ZeroRTT = q.Get("reduce_rtt") == "1" || q.Get("zero_rtt_handshake") == "true"
		ir.Insecure = q.Get("allow_insecure") == "1" || q.Get("allow_insecure") == "true"
	case "ss":
		ir.Protocol = "ss"
		method, pwd := parseSSUserInfo(u.User)
		ir.Method = method
		ir.Password = pwd
	default:
		return ProxyNodeIR{}, false
	}
	return ir, true
}

func parseVMessIR(uri string, region RegionPreset, nodeID, inboundID int, fallbackName string) (ProxyNodeIR, bool) {
	encoded := strings.TrimPrefix(strings.TrimSpace(uri), "vmess://")
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(encoded)
		if err != nil {
			return ProxyNodeIR{}, false
		}
	}
	var p map[string]any
	if err := json.Unmarshal(raw, &p); err != nil {
		return ProxyNodeIR{}, false
	}
	str := func(k string) string {
		if v, ok := p[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	port, _ := strconv.Atoi(str("port"))
	if port <= 0 {
		port = 443
	}
	name := str("ps")
	if name == "" {
		name = fallbackName
	}
	netType := strings.ToLower(str("net"))
	if netType == "" {
		netType = "tcp"
	}
	return ProxyNodeIR{
		Name:        name,
		Protocol:    "vmess",
		Server:      str("add"),
		Port:        port,
		UUID:        str("id"),
		Method:      "auto",
		Network:     netType,
		Path:        str("path"),
		Host:        str("host"),
		Security:    strings.ToLower(str("tls")),
		SNI:         str("sni"),
		Fingerprint: str("fp"),
		ALPN:        splitCSV(str("alpn")),
		RegionCode:  region.Code,
		RegionName:  region.Name,
		CountryFlag: region.Flag,
		NodeId:      nodeID,
		InboundId:   inboundID,
		RawURI:      uri,
	}, str("add") != ""
}

func parseSSUserInfo(u *url.Userinfo) (method, password string) {
	if u == nil {
		return "", ""
	}
	if pwd, hasPwd := u.Password(); hasPwd {
		return u.Username(), pwd
	}
	raw := u.Username()
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding} {
		if dec, err := enc.DecodeString(raw); err == nil && strings.Contains(string(dec), ":") {
			parts := strings.SplitN(string(dec), ":", 2)
			return parts[0], parts[1]
		}
	}
	return raw, ""
}

type policyGroupSpec struct {
	Name     string
	Type     string // select | url-test | fallback
	Members  []string
	URL      string
	Interval int
}

func buildPolicyGroups(nodes []ProxyNodeIR, profile *model.DeploySubProfile) []policyGroupSpec {
	allNames := make([]string, 0, len(nodes))
	regionBuckets := make(map[string][]string)
	regionLabels := make(map[string]string)
	protoBuckets := make(map[string][]string)

	for _, n := range nodes {
		allNames = append(allNames, n.Name)
		rc := n.RegionCode
		if rc == "" {
			rc = "OTHER"
		}
		regionBuckets[rc] = append(regionBuckets[rc], n.Name)
		regionLabels[rc] = fmt.Sprintf("%s %s", n.CountryFlag, rc)

		protoKey := strings.ToUpper(n.Protocol)
		protoBuckets[protoKey] = append(protoBuckets[protoKey], n.Name)
	}

	regionCodes := make([]string, 0, len(regionBuckets))
	for rc := range regionBuckets {
		regionCodes = append(regionCodes, rc)
	}
	sort.Strings(regionCodes)

	var regionGroupNames []string
	var regionGroups []policyGroupSpec
	if profile.GroupByRegion {
		for _, rc := range regionCodes {
			gName := regionLabels[rc]
			regionGroupNames = append(regionGroupNames, gName)
			regionGroups = append(regionGroups, policyGroupSpec{
				Name:     gName,
				Type:     "url-test",
				Members:  regionBuckets[rc],
				URL:      profile.TestURL,
				Interval: profile.TestInterval,
			})
		}
	}

	var protoGroupNames []string
	var protoGroups []policyGroupSpec
	if profile.GroupByProtocol {
		protoKeys := make([]string, 0, len(protoBuckets))
		for k := range protoBuckets {
			protoKeys = append(protoKeys, k)
		}
		sort.Strings(protoKeys)
		for _, k := range protoKeys {
			gName := "⚡ " + k
			protoGroupNames = append(protoGroupNames, gName)
			protoGroups = append(protoGroups, policyGroupSpec{
				Name:     gName,
				Type:     "url-test",
				Members:  protoBuckets[k],
				URL:      profile.TestURL,
				Interval: profile.TestInterval,
			})
		}
	}

	mainMembers := make([]string, 0, len(allNames)+len(regionGroupNames)+4)
	if profile.EnableAutoTest {
		mainMembers = append(mainMembers, "⚡ Auto Select")
	}
	if profile.EnableFallback {
		mainMembers = append(mainMembers, "🛡️ Fallback")
	}
	mainMembers = append(mainMembers, regionGroupNames...)
	mainMembers = append(mainMembers, protoGroupNames...)
	mainMembers = append(mainMembers, allNames...)
	mainMembers = append(mainMembers, "DIRECT")

	groups := []policyGroupSpec{{
		Name:    "🚀 Proxy Select",
		Type:    "select",
		Members: mainMembers,
	}}
	if profile.EnableAutoTest {
		groups = append(groups, policyGroupSpec{
			Name:     "⚡ Auto Select",
			Type:     "url-test",
			Members:  allNames,
			URL:      profile.TestURL,
			Interval: profile.TestInterval,
		})
	}
	if profile.EnableFallback {
		groups = append(groups, policyGroupSpec{
			Name:     "🛡️ Fallback",
			Type:     "fallback",
			Members:  allNames,
			URL:      profile.TestURL,
			Interval: profile.TestInterval,
		})
	}

	aiMembers := append([]string{"🚀 Proxy Select"}, regionGroupNames...)
	aiMembers = append(aiMembers, allNames...)
	groups = append(groups,
		policyGroupSpec{Name: "🤖 AI Services", Type: "select", Members: aiMembers},
		policyGroupSpec{Name: "🎬 Streaming", Type: "select", Members: aiMembers},
	)
	groups = append(groups, regionGroups...)
	groups = append(groups, protoGroups...)
	return groups
}

func renderMihomoYAML(nodes []ProxyNodeIR, groups []policyGroupSpec, profile *model.DeploySubProfile) (string, error) {
	proxies := make([]map[string]any, 0, len(nodes))
	for _, n := range nodes {
		proxies = append(proxies, nodeToMihomoProxy(n))
	}

	pgs := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		entry := map[string]any{
			"name":    g.Name,
			"type":    g.Type,
			"proxies": g.Members,
		}
		if g.Type == "url-test" || g.Type == "fallback" {
			entry["url"] = g.URL
			entry["interval"] = g.Interval
			if g.Type == "url-test" {
				entry["tolerance"] = 50
			}
		}
		pgs = append(pgs, entry)
	}

	doc := map[string]any{
		"mixed-port":                7890,
		"allow-lan":                 false,
		"mode":                      "rule",
		"log-level":                 "info",
		"unified-delay":             true,
		"tcp-concurrent":            true,
		"find-process-mode":         "strict",
		"global-client-fingerprint": "chrome",
		"dns": map[string]any{
			"enable":        true,
			"enhanced-mode": "fake-ip",
			"nameserver":    []string{"223.5.5.5", "119.29.29.29"},
			"fallback":      []string{"https://1.1.1.1/dns-query", "https://dns.google/dns-query"},
		},
		"proxies":      proxies,
		"proxy-groups": pgs,
		"rules":        buildMihomoRules(profile),
	}

	raw, err := yaml.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func nodeToMihomoProxy(n ProxyNodeIR) map[string]any {
	m := map[string]any{
		"name":   n.Name,
		"type":   n.Protocol,
		"server": n.Server,
		"port":   n.Port,
		"udp":    true,
	}
	switch n.Protocol {
	case "vless":
		m["uuid"] = n.UUID
		if n.Flow != "" {
			m["flow"] = n.Flow
		}
		m["network"] = n.Network
		if n.Security == "tls" || n.Security == "reality" {
			m["tls"] = true
			if n.SNI != "" {
				m["servername"] = n.SNI
			}
			if n.Fingerprint != "" {
				m["client-fingerprint"] = n.Fingerprint
			}
			if len(n.ALPN) > 0 {
				m["alpn"] = n.ALPN
			}
			if n.Insecure {
				m["skip-cert-verify"] = true
			}
		}
		if n.Security == "reality" {
			m["reality-opts"] = map[string]any{
				"public-key": n.PublicKey,
				"short-id":   n.ShortID,
			}
		}
		attachMihomoTransport(m, n)
	case "vmess":
		m["uuid"] = n.UUID
		m["alterId"] = 0
		m["cipher"] = "auto"
		m["network"] = n.Network
		if n.Security == "tls" {
			m["tls"] = true
			if n.SNI != "" {
				m["servername"] = n.SNI
			}
			if n.Fingerprint != "" {
				m["client-fingerprint"] = n.Fingerprint
			}
		}
		attachMihomoTransport(m, n)
	case "trojan":
		m["password"] = n.Password
		m["network"] = n.Network
		if n.SNI != "" {
			m["sni"] = n.SNI
		}
		if n.Fingerprint != "" {
			m["client-fingerprint"] = n.Fingerprint
		}
		if len(n.ALPN) > 0 {
			m["alpn"] = n.ALPN
		}
		if n.Insecure {
			m["skip-cert-verify"] = true
		}
		attachMihomoTransport(m, n)
	case "hysteria2":
		m["password"] = n.Password
		if n.SNI != "" {
			m["sni"] = n.SNI
		}
		if n.Insecure {
			m["skip-cert-verify"] = true
		}
		if n.Obfs != "" {
			m["obfs"] = n.Obfs
			m["obfs-password"] = n.ObfsPassword
		}
	case "tuic":
		m["uuid"] = n.UUID
		m["password"] = n.Password
		m["congestion-controller"] = n.CongestionControl
		m["udp-relay-mode"] = n.UDPRelayMode
		m["reduce-rtt"] = n.ZeroRTT
		if n.SNI != "" {
			m["sni"] = n.SNI
		}
		if len(n.ALPN) > 0 {
			m["alpn"] = n.ALPN
		}
		if n.Insecure {
			m["skip-cert-verify"] = true
		}
	case "ss":
		m["cipher"] = n.Method
		m["password"] = n.Password
	}
	return m
}

func attachMihomoTransport(m map[string]any, n ProxyNodeIR) {
	switch n.Network {
	case "ws":
		wsOpts := map[string]any{"path": defaultStr(n.Path, "/")}
		if n.Host != "" {
			wsOpts["headers"] = map[string]string{"Host": n.Host}
		}
		m["ws-opts"] = wsOpts
	case "grpc":
		m["grpc-opts"] = map[string]any{"grpc-service-name": defaultStr(n.ServiceName, "grpc")}
	case "xhttp":
		opts := map[string]any{"path": defaultStr(n.Path, "/")}
		if n.Host != "" {
			opts["host"] = n.Host
		}
		m["xhttp-opts"] = opts
	}
}

func buildMihomoRules(profile *model.DeploySubProfile) []string {
	rules := make([]string, 0, len(profile.CustomRules)+16)
	rules = append(rules, profile.CustomRules...)
	rules = append(rules,
		"DOMAIN-SUFFIX,openai.com,🤖 AI Services",
		"DOMAIN-SUFFIX,chatgpt.com,🤖 AI Services",
		"DOMAIN-SUFFIX,anthropic.com,🤖 AI Services",
		"DOMAIN-SUFFIX,claude.ai,🤖 AI Services",
		"DOMAIN-SUFFIX,gemini.google.com,🤖 AI Services",
		"DOMAIN-SUFFIX,netflix.com,🎬 Streaming",
		"DOMAIN-SUFFIX,disneyplus.com,🎬 Streaming",
		"DOMAIN-SUFFIX,youtube.com,🎬 Streaming",
	)
	switch profile.RoutingMode {
	case "global":
		rules = append(rules, "MATCH,🚀 Proxy Select")
	case "minimal":
		rules = append(rules,
			"IP-CIDR,127.0.0.0/8,DIRECT,no-resolve",
			"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
			"IP-CIDR,172.16.0.0/12,DIRECT,no-resolve",
			"IP-CIDR,192.168.0.0/16,DIRECT,no-resolve",
			"MATCH,🚀 Proxy Select",
		)
	default:
		rules = append(rules,
			"IP-CIDR,127.0.0.0/8,DIRECT,no-resolve",
			"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
			"IP-CIDR,172.16.0.0/12,DIRECT,no-resolve",
			"IP-CIDR,192.168.0.0/16,DIRECT,no-resolve",
			"GEOIP,LAN,DIRECT,no-resolve",
			"GEOIP,CN,DIRECT,no-resolve",
			"MATCH,🚀 Proxy Select",
		)
	}
	return rules
}

func renderSingBoxJSON(nodes []ProxyNodeIR, groups []policyGroupSpec, profile *model.DeploySubProfile) (string, error) {
	outbounds := make([]map[string]any, 0, len(groups)+len(nodes)+2)
	for _, g := range groups {
		sbType := "selector"
		if g.Type == "url-test" || g.Type == "fallback" {
			sbType = "urltest"
		}
		members := make([]string, 0, len(g.Members))
		for _, m := range g.Members {
			if m == "DIRECT" {
				members = append(members, "direct")
			} else {
				members = append(members, m)
			}
		}
		entry := map[string]any{
			"tag":       g.Name,
			"type":      sbType,
			"outbounds": members,
		}
		if sbType == "urltest" {
			entry["url"] = g.URL
			entry["interval"] = fmt.Sprintf("%ds", g.Interval)
			entry["tolerance"] = 50
		}
		outbounds = append(outbounds, entry)
	}

	for _, n := range nodes {
		outbounds = append(outbounds, nodeToSingBoxOutbound(n))
	}
	outbounds = append(outbounds, map[string]any{"type": "direct", "tag": "direct"})

	routeRules := []map[string]any{
		{"action": "sniff"},
		{"protocol": "dns", "action": "hijack-dns"},
		{"domain_suffix": []string{"openai.com", "chatgpt.com", "anthropic.com", "claude.ai", "gemini.google.com"}, "outbound": "🤖 AI Services"},
		{"domain_suffix": []string{"netflix.com", "disneyplus.com", "youtube.com"}, "outbound": "🎬 Streaming"},
	}
	if profile.RoutingMode != "global" {
		routeRules = append(routeRules, map[string]any{"ip_is_private": true, "outbound": "direct"})
	}

	doc := map[string]any{
		"log": map[string]any{"level": "info", "timestamp": true},
		"dns": map[string]any{
			"servers": []map[string]any{
				{"tag": "remote", "type": "https", "server": "1.1.1.1"},
				{"tag": "local", "type": "udp", "server": "223.5.5.5"},
			},
			"final": "remote",
		},
		"inbounds": []map[string]any{{
			"type":        "mixed",
			"tag":         "mixed-in",
			"listen":      "127.0.0.1",
			"listen_port": 7890,
		}},
		"outbounds": outbounds,
		"route": map[string]any{
			"rules":                   routeRules,
			"final":                   "🚀 Proxy Select",
			"auto_detect_interface":   true,
			"default_domain_resolver": "local",
		},
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func nodeToSingBoxOutbound(n ProxyNodeIR) map[string]any {
	sbType := n.Protocol
	if sbType == "ss" {
		sbType = "shadowsocks"
	}
	o := map[string]any{
		"tag":         n.Name,
		"type":        sbType,
		"server":      n.Server,
		"server_port": n.Port,
	}
	buildTLS := func() map[string]any {
		t := map[string]any{"enabled": true}
		if n.SNI != "" {
			t["server_name"] = n.SNI
		}
		if n.Insecure {
			t["insecure"] = true
		}
		if len(n.ALPN) > 0 {
			t["alpn"] = n.ALPN
		}
		if n.Fingerprint != "" {
			t["utls"] = map[string]any{"enabled": true, "fingerprint": n.Fingerprint}
		}
		if n.Security == "reality" {
			t["reality"] = map[string]any{
				"enabled":    true,
				"public_key": n.PublicKey,
				"short_id":   n.ShortID,
			}
		}
		return t
	}

	switch n.Protocol {
	case "vless":
		o["uuid"] = n.UUID
		if n.Flow != "" {
			o["flow"] = n.Flow
		}
		if n.Security == "tls" || n.Security == "reality" {
			o["tls"] = buildTLS()
		}
		attachSingBoxTransport(o, n)
	case "vmess":
		o["uuid"] = n.UUID
		o["security"] = "auto"
		if n.Security == "tls" {
			o["tls"] = buildTLS()
		}
		attachSingBoxTransport(o, n)
	case "trojan":
		o["password"] = n.Password
		o["tls"] = buildTLS()
		attachSingBoxTransport(o, n)
	case "hysteria2":
		o["password"] = n.Password
		o["tls"] = buildTLS()
		if n.Obfs != "" {
			o["obfs"] = map[string]any{"type": n.Obfs, "password": n.ObfsPassword}
		}
	case "tuic":
		o["uuid"] = n.UUID
		o["password"] = n.Password
		o["congestion_control"] = n.CongestionControl
		o["udp_relay_mode"] = n.UDPRelayMode
		o["zero_rtt_handshake"] = n.ZeroRTT
		o["tls"] = buildTLS()
	case "ss":
		o["method"] = n.Method
		o["password"] = n.Password
	}
	return o
}

func attachSingBoxTransport(o map[string]any, n ProxyNodeIR) {
	switch n.Network {
	case "ws":
		tr := map[string]any{"type": "ws", "path": defaultStr(n.Path, "/")}
		if n.Host != "" {
			tr["headers"] = map[string]string{"Host": n.Host}
		}
		o["transport"] = tr
	case "grpc":
		o["transport"] = map[string]any{"type": "grpc", "service_name": defaultStr(n.ServiceName, "grpc")}
	case "httpupgrade":
		tr := map[string]any{"type": "httpupgrade", "path": defaultStr(n.Path, "/")}
		if n.Host != "" {
			tr["host"] = n.Host
		}
		o["transport"] = tr
	}
}

func renderAppleINI(nodes []ProxyNodeIR, groups []policyGroupSpec, profile *model.DeploySubProfile) string {
	var b strings.Builder
	b.WriteString("[General]\n")
	b.WriteString("bypass-system = true\n")
	b.WriteString("skip-proxy = 192.168.0.0/16, 10.0.0.0/8, 172.16.0.0/12, localhost, *.local\n")
	b.WriteString("dns-server = 223.5.5.5, 1.1.1.1\n\n")

	b.WriteString("[Proxy]\n")
	b.WriteString("DIRECT = direct\n")
	for _, n := range nodes {
		line := formatAppleProxyLine(n)
		if line != "" {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}

	b.WriteString("\n[Proxy Group]\n")
	for _, g := range groups {
		members := strings.Join(g.Members, ", ")
		switch g.Type {
		case "url-test":
			fmt.Fprintf(&b, "%s = url-test, %s, url=%s, interval=%d\n", g.Name, members, g.URL, g.Interval)
		case "fallback":
			fmt.Fprintf(&b, "%s = fallback, %s, url=%s, interval=%d\n", g.Name, members, g.URL, g.Interval)
		default:
			fmt.Fprintf(&b, "%s = select, %s\n", g.Name, members)
		}
	}

	b.WriteString("\n[Rule]\n")
	for _, r := range buildMihomoRules(profile) {
		if strings.HasPrefix(r, "MATCH,") {
			b.WriteString("FINAL," + strings.TrimPrefix(r, "MATCH,") + "\n")
		} else {
			b.WriteString(r + "\n")
		}
	}
	return b.String()
}

func formatAppleProxyLine(n ProxyNodeIR) string {
	switch n.Protocol {
	case "trojan":
		return fmt.Sprintf("%s = trojan, %s, %d, password=%s, sni=%s, skip-cert-verify=%t", n.Name, n.Server, n.Port, n.Password, defaultStr(n.SNI, n.Server), n.Insecure)
	case "ss":
		return fmt.Sprintf("%s = ss, %s, %d, encrypt-method=%s, password=%s", n.Name, n.Server, n.Port, n.Method, n.Password)
	case "vmess":
		return fmt.Sprintf("%s = vmess, %s, %d, username=%s, tls=%t, sni=%s", n.Name, n.Server, n.Port, n.UUID, n.Security == "tls", defaultStr(n.SNI, n.Server))
	case "hysteria2":
		return fmt.Sprintf("%s = hysteria2, %s, %d, password=%s, sni=%s, skip-cert-verify=%t", n.Name, n.Server, n.Port, n.Password, defaultStr(n.SNI, n.Server), n.Insecure)
	case "tuic":
		return fmt.Sprintf("%s = tuic, %s, %d, token=%s, password=%s, sni=%s, skip-cert-verify=%t", n.Name, n.Server, n.Port, n.UUID, n.Password, defaultStr(n.SNI, n.Server), n.Insecure)
	case "vless":
		extra := ""
		if n.Security == "reality" {
			extra = fmt.Sprintf(", reality-public-key=%s, reality-short-id=%s", n.PublicKey, n.ShortID)
		}
		return fmt.Sprintf("%s = vless, %s, %d, username=%s, tls=%t, sni=%s%s", n.Name, n.Server, n.Port, n.UUID, n.Security == "tls" || n.Security == "reality", defaultStr(n.SNI, n.Server), extra)
	default:
		return ""
	}
}

// ExportPortableBundle creates a portable JSON snapshot of deploy metadata, blueprints, and subscription templates.
func ExportPortableBundle() (*PortableBundle, error) {
	metas, err := ListNodeMetas()
	if err != nil {
		return nil, err
	}
	blueprints, err := ListBlueprints()
	if err != nil {
		return nil, err
	}
	exports, err := ListExportProfiles()
	if err != nil {
		return nil, err
	}
	subs, err := ListSubProfiles()
	if err != nil {
		return nil, err
	}
	return &PortableBundle{
		Version:        "1",
		ExportedAt:     time.Now().Unix(),
		DeployMode:     string(config.GetDeployMode()),
		NodeMetas:      metas,
		Blueprints:     blueprints,
		ExportProfiles: exports,
		SubProfiles:    subs,
	}, nil
}

// ImportPortableBundle restores a PortableBundle onto this server without breaking existing rows.
func ImportPortableBundle(req BundleImportRequest) (*BundleImportReport, error) {
	db := database.GetDB()
	report := &BundleImportReport{}

	for _, meta := range req.Bundle.NodeMetas {
		if _, err := UpsertNodeMeta(meta); err != nil {
			return nil, err
		}
		report.NodeMetas++
	}
	for _, ep := range req.Bundle.ExportProfiles {
		var existing model.DeployExportProfile
		err := db.Where("name = ?", ep.Name).First(&existing).Error
		if err == nil {
			if !req.Overwrite {
				continue
			}
			ep.Id = existing.Id
		} else {
			ep.Id = 0
		}
		if _, err := SaveExportProfile(ep); err != nil {
			return nil, err
		}
		report.ExportProfiles++
	}
	for _, bp := range req.Bundle.Blueprints {
		var existing model.DeployBlueprint
		err := db.Where("name = ?", bp.Name).First(&existing).Error
		if err == nil {
			if !req.Overwrite {
				continue
			}
			bp.Id = existing.Id
		} else {
			bp.Id = 0
		}
		if _, err := SaveBlueprint(bp); err != nil {
			return nil, err
		}
		report.Blueprints++
	}
	for _, sp := range req.Bundle.SubProfiles {
		var existing model.DeploySubProfile
		err := db.Where("name = ?", sp.Name).First(&existing).Error
		if err == nil {
			if !req.Overwrite {
				continue
			}
			sp.Id = existing.Id
			if sp.ShareToken == "" {
				sp.ShareToken = existing.ShareToken
			}
		} else {
			sp.Id = 0
		}
		if _, err := SaveSubProfile(sp); err != nil {
			return nil, err
		}
		report.SubProfiles++
	}
	return report, nil
}

func deduplicateNodeNames(nodes []ProxyNodeIR) {
	seen := make(map[string]int, len(nodes))
	for i := range nodes {
		base := strings.TrimSpace(nodes[i].Name)
		if base == "" {
			base = fmt.Sprintf("%s-%d", strings.ToUpper(nodes[i].Protocol), nodes[i].Port)
		}
		count := seen[base]
		seen[base] = count + 1
		if count > 0 {
			nodes[i].Name = fmt.Sprintf("%s #%d", base, count+1)
		} else {
			nodes[i].Name = base
		}
	}
}

func groupNames(groups []policyGroupSpec) []string {
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		out = append(out, g.Name)
	}
	return out
}

func joinNodeURIs(nodes []ProxyNodeIR) string {
	lines := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n.RawURI != "" {
			lines = append(lines, n.RawURI)
		}
	}
	return strings.Join(lines, "\n")
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func containsFold(list []string, target string) bool {
	for _, item := range list {
		if strings.EqualFold(strings.TrimSpace(item), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

func defaultStr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func sanitizeFilename(name, suffix string) string {
	safe := certFileSanitizer.ReplaceAllString(strings.TrimSpace(name), "-")
	safe = strings.Trim(safe, "-")
	if safe == "" {
		safe = "3x-ui"
	}
	return safe + "-" + suffix
}
