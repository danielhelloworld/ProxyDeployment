package deploy

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/sub"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// LinkExportRequest specifies which inbounds/clients to export and which overrides to apply.
type LinkExportRequest struct {
	InboundId       int                        `json:"inboundId" example:"1"`
	NodeId          *int                       `json:"nodeId,omitempty" example:"0"`
	ClientEmail     string                     `json:"clientEmail" example:""`
	ExportProfileId int                        `json:"exportProfileId" example:"0"`
	InlineProfile   *model.DeployExportProfile `json:"inlineProfile,omitempty"`
	Host            string                     `json:"host" example:""`
}

// LinkExportItem pairs one generated raw protocol link with its customized variant.
type LinkExportItem struct {
	InboundId  int    `json:"inboundId" example:"1"`
	NodeId     int    `json:"nodeId" example:"0"`
	RegionCode string `json:"regionCode" example:"JP"`
	Protocol   string `json:"protocol" example:"vless"`
	Remark     string `json:"remark" example:"🇯🇵 JP | VLESS | node1"`
	Email      string `json:"email" example:"user1"`
	RawLink    string `json:"rawLink" example:"vless://..."`
	CustomLink string `json:"customLink" example:"vless://..."`
}

// LinkExportResponse returns per-node customized links plus a newline-joined bundle.
type LinkExportResponse struct {
	Items        []LinkExportItem `json:"items"`
	CombinedText string           `json:"combinedText"`
}

// ExportCustomizedLinks builds share links for selected inbounds and applies ExportProfile overrides.
func ExportCustomizedLinks(userId int, requestHost string, req LinkExportRequest) (*LinkExportResponse, error) {
	inbounds, err := loadTargetInbounds(userId, req.InboundId, req.NodeId)
	if err != nil {
		return nil, err
	}

	var profile *model.DeployExportProfile
	if req.InlineProfile != nil {
		profile = req.InlineProfile
	} else if req.ExportProfileId > 0 {
		profile, err = GetExportProfileByID(req.ExportProfileId)
		if err != nil {
			return nil, err
		}
	}

	metasByNode := loadNodeMetaMap()
	host := strings.TrimSpace(req.Host)
	if host == "" {
		if localMeta := metasByNode[0]; localMeta != nil && localMeta.PublicIPv4 != "" {
			host = localMeta.PublicIPv4
		} else {
			host = requestHost
		}
	}

	provider := sub.NewLinkProvider()
	items := make([]LinkExportItem, 0)
	combined := make([]string, 0)

	for _, ib := range inbounds {
		if !ib.Enable && req.InboundId == 0 {
			continue
		}
		nodeID := 0
		if ib.NodeID != nil && *ib.NodeID > 0 {
			nodeID = *ib.NodeID
		}
		meta := metasByNode[nodeID]
		regionCode := ""
		if meta != nil {
			regionCode = meta.RegionCode
		}

		emails := resolveInboundEmails(ib, req.ClientEmail)
		if len(emails) == 0 {
			rawLinks := provider.LinksForInbounds(host, []*model.Inbound{ib})
			for _, raw := range rawLinks {
				custom := RewriteProtocolURI(raw, profile, meta, ib, "")
				items = append(items, LinkExportItem{
					InboundId:  ib.Id,
					NodeId:     nodeID,
					RegionCode: regionCode,
					Protocol:   string(ib.Protocol),
					Remark:     extractLinkRemark(custom, ib.Remark),
					RawLink:    raw,
					CustomLink: custom,
				})
				combined = append(combined, custom)
			}
			continue
		}

		for _, email := range emails {
			rawLinks := provider.LinksForClient(host, ib, email)
			for _, raw := range rawLinks {
				custom := RewriteProtocolURI(raw, profile, meta, ib, email)
				items = append(items, LinkExportItem{
					InboundId:  ib.Id,
					NodeId:     nodeID,
					RegionCode: regionCode,
					Protocol:   string(ib.Protocol),
					Remark:     extractLinkRemark(custom, ib.Remark),
					Email:      email,
					RawLink:    raw,
					CustomLink: custom,
				})
				combined = append(combined, custom)
			}
		}
	}

	return &LinkExportResponse{
		Items:        items,
		CombinedText: strings.Join(combined, "\n"),
	}, nil
}

// ApplyExportProfileToLinks rewrites each link using the profile and region metadata.
func ApplyExportProfileToLinks(links []string, profile *model.DeployExportProfile, meta *model.DeployNodeMeta, inbound *model.Inbound, email string) []string {
	out := make([]string, 0, len(links))
	for _, raw := range links {
		out = append(out, RewriteProtocolURI(raw, profile, meta, inbound, email))
	}
	return out
}

// RewriteProtocolURI applies address, port, TLS/transport, query, and remark-template overrides to a protocol URI.
func RewriteProtocolURI(rawURI string, profile *model.DeployExportProfile, meta *model.DeployNodeMeta, inbound *model.Inbound, email string) string {
	trimmed := strings.TrimSpace(rawURI)
	if trimmed == "" {
		return trimmed
	}
	if profile == nil && meta == nil {
		return trimmed
	}

	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasPrefix(lower, "vmess://"):
		return rewriteVMessURI(trimmed, profile, meta, inbound, email)
	case strings.HasPrefix(lower, "vless://"),
		strings.HasPrefix(lower, "trojan://"),
		strings.HasPrefix(lower, "hysteria2://"),
		strings.HasPrefix(lower, "hy2://"),
		strings.HasPrefix(lower, "tuic://"),
		strings.HasPrefix(lower, "ss://"):
		return rewriteStandardURI(trimmed, profile, meta, inbound, email)
	case strings.Contains(trimmed, "[Interface]") && strings.Contains(trimmed, "Endpoint"):
		return rewriteWireGuardConf(trimmed, profile)
	default:
		return trimmed
	}
}

func rewriteStandardURI(rawURI string, profile *model.DeployExportProfile, meta *model.DeployNodeMeta, inbound *model.Inbound, email string) string {
	u, err := url.Parse(rawURI)
	if err != nil {
		return rawURI
	}
	scheme := strings.ToLower(u.Scheme)
	origRemark := u.Fragment
	if origRemark == "" && inbound != nil {
		origRemark = inbound.Remark
	}

	if profile != nil {
		host := u.Hostname()
		port := u.Port()
		if addr := strings.TrimSpace(profile.OverrideAddress); addr != "" {
			host = addr
		}
		if profile.OverridePort > 0 && profile.OverridePort <= 65535 {
			port = strconv.Itoa(profile.OverridePort)
		}
		if host != "" {
			if port != "" {
				u.Host = net.JoinHostPort(host, port)
			} else {
				u.Host = host
			}
		}

		q := u.Query()
		if v := strings.TrimSpace(profile.OverrideSNI); v != "" {
			q.Set("sni", v)
		}
		if v := strings.TrimSpace(profile.OverrideHost); v != "" {
			if scheme == "vless" || scheme == "trojan" {
				if q.Get("type") == "grpc" {
					q.Set("authority", v)
				} else {
					q.Set("host", v)
				}
			}
		}
		if v := strings.TrimSpace(profile.OverridePath); v != "" {
			if scheme == "vless" || scheme == "trojan" {
				if q.Get("type") == "grpc" {
					q.Set("serviceName", strings.TrimPrefix(v, "/"))
				} else {
					q.Set("path", v)
				}
			}
		}
		if v := strings.TrimSpace(profile.OverrideFingerprint); v != "" && (scheme == "vless" || scheme == "trojan") {
			q.Set("fp", v)
		}
		if v := strings.TrimSpace(profile.OverrideALPN); v != "" && scheme != "ss" {
			q.Set("alpn", v)
		}
		if v := strings.TrimSpace(profile.OverrideFlow); v != "" && scheme == "vless" {
			q.Set("flow", v)
		}
		if profile.AllowInsecure != nil && scheme != "ss" {
			flag := "0"
			if *profile.AllowInsecure {
				flag = "1"
			}
			switch scheme {
			case "hysteria2", "hy2":
				q.Set("insecure", flag)
			case "tuic":
				q.Set("allow_insecure", flag)
			default:
				q.Set("allowInsecure", flag)
			}
		}
		for k, v := range profile.ExtraParams {
			k = strings.TrimSpace(k)
			if k != "" {
				q.Set(k, v)
			}
		}
		u.RawQuery = q.Encode()
	}

	tmpl := ""
	if profile != nil {
		tmpl = strings.TrimSpace(profile.RemarkTemplate)
	}
	if tmpl != "" {
		u.Fragment = renderRemarkTemplate(tmpl, meta, inbound, email, origRemark, scheme)
	}
	return u.String()
}

func rewriteVMessURI(rawURI string, profile *model.DeployExportProfile, meta *model.DeployNodeMeta, inbound *model.Inbound, email string) string {
	encoded := strings.TrimPrefix(rawURI, "vmess://")
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		decoded, err = base64.RawStdEncoding.DecodeString(encoded)
		if err != nil {
			return rawURI
		}
	}
	var payload map[string]any
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return rawURI
	}
	origRemark, _ := payload["ps"].(string)
	if profile != nil {
		if v := strings.TrimSpace(profile.OverrideAddress); v != "" {
			payload["add"] = v
		}
		if profile.OverridePort > 0 && profile.OverridePort <= 65535 {
			payload["port"] = strconv.Itoa(profile.OverridePort)
		}
		if v := strings.TrimSpace(profile.OverrideSNI); v != "" {
			payload["sni"] = v
		}
		if v := strings.TrimSpace(profile.OverrideHost); v != "" {
			payload["host"] = v
		}
		if v := strings.TrimSpace(profile.OverridePath); v != "" {
			payload["path"] = v
		}
		if v := strings.TrimSpace(profile.OverrideFingerprint); v != "" {
			payload["fp"] = v
		}
		if v := strings.TrimSpace(profile.OverrideALPN); v != "" {
			payload["alpn"] = v
		}
		for k, v := range profile.ExtraParams {
			if k = strings.TrimSpace(k); k != "" {
				payload[k] = v
			}
		}
		if tmpl := strings.TrimSpace(profile.RemarkTemplate); tmpl != "" {
			payload["ps"] = renderRemarkTemplate(tmpl, meta, inbound, email, origRemark, "vmess")
		}
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return rawURI
	}
	return "vmess://" + base64.StdEncoding.EncodeToString(out)
}

func rewriteWireGuardConf(conf string, profile *model.DeployExportProfile) string {
	if profile == nil || (strings.TrimSpace(profile.OverrideAddress) == "" && profile.OverridePort <= 0) {
		return conf
	}
	lines := strings.Split(conf, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "Endpoint") {
			continue
		}
		parts := strings.SplitN(trimmed, "=", 2)
		if len(parts) != 2 {
			continue
		}
		host, port, err := net.SplitHostPort(strings.TrimSpace(parts[1]))
		if err != nil {
			continue
		}
		if addr := strings.TrimSpace(profile.OverrideAddress); addr != "" {
			host = addr
		}
		if profile.OverridePort > 0 && profile.OverridePort <= 65535 {
			port = strconv.Itoa(profile.OverridePort)
		}
		lines[i] = "Endpoint = " + net.JoinHostPort(host, port)
	}
	return strings.Join(lines, "\n")
}

func renderRemarkTemplate(tmpl string, meta *model.DeployNodeMeta, inbound *model.Inbound, email, origRemark, proto string) string {
	flag := "🌐"
	regionCode := "VPS"
	regionName := "VPS"
	isp := ""
	if meta != nil {
		if meta.CountryFlag != "" {
			flag = meta.CountryFlag
		}
		if meta.RegionCode != "" {
			regionCode = meta.RegionCode
		}
		if meta.RegionName != "" {
			regionName = meta.RegionName
		}
		isp = meta.ISP
	}
	ibRemark := origRemark
	portStr := ""
	tag := ""
	if inbound != nil {
		if inbound.Remark != "" {
			ibRemark = inbound.Remark
		}
		portStr = strconv.Itoa(inbound.Port)
		tag = inbound.Tag
	}
	replacer := strings.NewReplacer(
		"{{flag}}", flag,
		"{{region}}", regionCode,
		"{{regionName}}", regionName,
		"{{isp}}", isp,
		"{{protocol}}", strings.ToUpper(proto),
		"{{remark}}", ibRemark,
		"{{email}}", email,
		"{{port}}", portStr,
		"{{tag}}", tag,
	)
	rendered := strings.TrimSpace(replacer.Replace(tmpl))
	for strings.Contains(rendered, "  ") {
		rendered = strings.ReplaceAll(rendered, "  ", " ")
	}
	return strings.Trim(rendered, "| -")
}

func extractLinkRemark(uri, fallback string) string {
	if strings.HasPrefix(strings.ToLower(uri), "vmess://") {
		encoded := strings.TrimPrefix(uri, "vmess://")
		if raw, err := base64.StdEncoding.DecodeString(encoded); err == nil {
			var p map[string]any
			if json.Unmarshal(raw, &p) == nil {
				if ps, _ := p["ps"].(string); ps != "" {
					return ps
				}
			}
		}
		return fallback
	}
	if u, err := url.Parse(uri); err == nil && u.Fragment != "" {
		return u.Fragment
	}
	return fallback
}

func loadTargetInbounds(userId, inboundId int, nodeId *int) ([]*model.Inbound, error) {
	inboundSvc := &service.InboundService{}
	if inboundId > 0 {
		ib, err := inboundSvc.GetInbound(inboundId)
		if err != nil {
			return nil, err
		}
		return []*model.Inbound{ib}, nil
	}
	all, err := inboundSvc.GetInbounds(userId)
	if err != nil {
		return nil, err
	}
	if nodeId == nil {
		return all, nil
	}
	filtered := make([]*model.Inbound, 0, len(all))
	for _, ib := range all {
		ibNode := 0
		if ib.NodeID != nil && *ib.NodeID > 0 {
			ibNode = *ib.NodeID
		}
		if ibNode == *nodeId {
			filtered = append(filtered, ib)
		}
	}
	return filtered, nil
}

func loadNodeMetaMap() map[int]*model.DeployNodeMeta {
	metas, _ := ListNodeMetas()
	m := make(map[int]*model.DeployNodeMeta, len(metas))
	for i := range metas {
		row := metas[i]
		m[row.NodeId] = &row
	}
	return m
}

func resolveInboundEmails(ib *model.Inbound, filterEmail string) []string {
	if strings.TrimSpace(filterEmail) != "" {
		return []string{strings.TrimSpace(filterEmail)}
	}
	var parsed struct {
		Clients []struct {
			Email  string `json:"email"`
			Enable *bool  `json:"enable"`
		} `json:"clients"`
	}
	if err := json.Unmarshal([]byte(ib.Settings), &parsed); err != nil {
		return nil
	}
	emails := make([]string, 0, len(parsed.Clients))
	for _, c := range parsed.Clients {
		if c.Email == "" {
			continue
		}
		if c.Enable != nil && !*c.Enable {
			continue
		}
		emails = append(emails, c.Email)
	}
	return emails
}

func loadAllEnabledInboundsForSub() ([]*model.Inbound, error) {
	var inbounds []*model.Inbound
	err := database.GetDB().Where("enable = ?", true).Order("node_id ASC, sub_sort_index ASC, id ASC").Find(&inbounds).Error
	return inbounds, err
}
