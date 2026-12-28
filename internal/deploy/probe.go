package deploy

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// ProbeRequest controls optional DNS and REALITY scans during environment preflight.
type ProbeRequest struct {
	RegionCode    string   `json:"regionCode" example:"JP"`
	Domain        string   `json:"domain" example:"jp01.example.com"`
	PreferredPort int      `json:"preferredPort" example:"443"`
	ScanReality   bool     `json:"scanReality" example:"false"`
	Targets       []string `json:"targets"`
}

// DomainCheckResult reports whether a manually configured domain resolves to this server for HTTP-01 TLS.
type DomainCheckResult struct {
	Domain          string   `json:"domain" example:"jp01.example.com"`
	ResolvedIPs     []string `json:"resolvedIps"`
	MatchesServerIP bool     `json:"matchesServerIp" example:"true"`
	ReadyForHTTP01  bool     `json:"readyForHttp01" example:"true"`
	Message         string   `json:"message" example:"DNS A/AAAA record matches server public IP"`
}

// EnvironmentProbe captures host network, port, cert, and region readiness for the deployment wizard.
type EnvironmentProbe struct {
	DeployMode      string                      `json:"deployMode" example:"local"`
	PublicIPv4      string                      `json:"publicIpv4" example:"203.0.113.10"`
	PublicIPv6      string                      `json:"publicIpv6" example:""`
	SuggestedRegion RegionPreset                `json:"suggestedRegion"`
	NodeMeta        *model.DeployNodeMeta       `json:"nodeMeta,omitempty"`
	SuggestedPort   int                         `json:"suggestedPort" example:"24443"`
	ListeningPorts  []int                       `json:"listeningPorts"`
	HasWebCert      bool                        `json:"hasWebCert" example:"false"`
	WebCertFile     string                      `json:"webCertFile" example:""`
	WebKeyFile      string                      `json:"webKeyFile" example:""`
	DomainCheck     *DomainCheckResult          `json:"domainCheck,omitempty"`
	RealityScan     []service.RealityScanResult `json:"realityScan,omitempty"`
}

// ProbeEnvironment inspects local DB/ports, region metadata, optional DNS readiness, and REALITY targets.
func ProbeEnvironment(ctx context.Context, req ProbeRequest) (*EnvironmentProbe, error) {
	meta, _ := GetOrInitLocalNodeMeta()

	regionCode := strings.TrimSpace(req.RegionCode)
	if regionCode == "" && meta != nil {
		regionCode = meta.RegionCode
	}
	if regionCode == "" {
		regionCode = config.GetDeployRegion()
	}
	region := LookupRegion(regionCode)

	usedPorts := collectUsedInboundPorts(nil)
	suggestedPort := pickFreePort(req.PreferredPort, usedPorts)

	var certFile, keyFile string
	settingSvc := &service.SettingService{}
	if cf, err := settingSvc.GetCertFile(); err == nil {
		certFile = strings.TrimSpace(cf)
	}
	if kf, err := settingSvc.GetKeyFile(); err == nil {
		keyFile = strings.TrimSpace(kf)
	}

	ipv4, ipv6 := "", ""
	if meta != nil {
		ipv4 = meta.PublicIPv4
		ipv6 = meta.PublicIPv6
	}
	if ipv4 == "" && ipv6 == "" {
		ipv4, ipv6 = detectLocalInterfaceIPs()
	}

	probe := &EnvironmentProbe{
		DeployMode:      string(config.GetDeployMode()),
		PublicIPv4:      ipv4,
		PublicIPv6:      ipv6,
		SuggestedRegion: region,
		NodeMeta:        meta,
		SuggestedPort:   suggestedPort,
		ListeningPorts:  usedPorts,
		HasWebCert:      certFile != "" && keyFile != "",
		WebCertFile:     certFile,
		WebKeyFile:      keyFile,
	}

	if domain := strings.TrimSpace(req.Domain); domain != "" {
		probe.DomainCheck = checkDomainDNS(ctx, domain, ipv4, ipv6)
	}

	if req.ScanReality {
		targets := req.Targets
		if len(targets) == 0 {
			targets = region.RealityTargets
		}
		if results, err := (&service.ServerService{}).ScanRealityTargets(strings.Join(targets, ",")); err == nil {
			flat := make([]service.RealityScanResult, 0, len(results))
			for _, r := range results {
				if r != nil {
					flat = append(flat, *r)
				}
			}
			probe.RealityScan = flat
		}
	}

	return probe, nil
}

func checkDomainDNS(ctx context.Context, domain, serverIPv4, serverIPv6 string) *DomainCheckResult {
	res := &DomainCheckResult{Domain: domain}
	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	addrs, err := net.DefaultResolver.LookupIPAddr(lookupCtx, domain)
	if err != nil {
		res.Message = fmt.Sprintf("DNS lookup failed: %v", err)
		return res
	}
	ips := make([]string, 0, len(addrs))
	for _, a := range addrs {
		ipStr := a.IP.String()
		if !slices.Contains(ips, ipStr) {
			ips = append(ips, ipStr)
		}
		if (serverIPv4 != "" && ipStr == serverIPv4) || (serverIPv6 != "" && ipStr == serverIPv6) {
			res.MatchesServerIP = true
		}
	}
	res.ResolvedIPs = ips
	if len(ips) == 0 {
		res.Message = "Domain has no A or AAAA records yet."
		return res
	}
	if res.MatchesServerIP {
		res.ReadyForHTTP01 = true
		res.Message = "Domain resolves to this server IP and is ready for HTTP-01 TLS."
		return res
	}
	if serverIPv4 == "" && serverIPv6 == "" {
		res.ReadyForHTTP01 = true
		res.Message = fmt.Sprintf("Domain resolves to %s (verify it matches your VPS public IP).", strings.Join(ips, ", "))
		return res
	}
	res.Message = fmt.Sprintf("Domain resolves to %s, which does not match server IP (%s).", strings.Join(ips, ", "), strings.Trim(serverIPv4+" "+serverIPv6, " "))
	return res
}

func collectUsedInboundPorts(nodeID *int) []int {
	db := database.GetDB()
	if db == nil {
		return nil
	}
	q := db.Model(&model.Inbound{}).Select("port")
	if nodeID == nil || *nodeID <= 0 {
		q = q.Where("node_id IS NULL OR node_id = 0")
	} else {
		q = q.Where("node_id = ?", *nodeID)
	}
	var ports []int
	_ = q.Pluck("port", &ports)
	slices.Sort(ports)
	return slices.Compact(ports)
}

func pickFreePort(preferred int, usedPorts []int) int {
	isFree := func(p int) bool {
		if p < 1 || p > 65535 || slices.Contains(usedPorts, p) {
			return false
		}
		ln, err := net.Listen("tcp", ":"+strconv.Itoa(p))
		if err != nil {
			return false
		}
		_ = ln.Close()
		pc, err := net.ListenPacket("udp", ":"+strconv.Itoa(p))
		if err != nil {
			return false
		}
		_ = pc.Close()
		return true
	}

	if preferred > 0 && isFree(preferred) {
		return preferred
	}
	// Try common clean high ports first, then random unprivileged range.
	for _, candidate := range []int{8443, 20530, 24443, 34443, 44443} {
		if isFree(candidate) {
			return candidate
		}
	}
	for range 32 {
		n, err := rand.Int(rand.Reader, big.NewInt(40000))
		if err != nil {
			break
		}
		p := 15000 + int(n.Int64())
		if isFree(p) {
			return p
		}
	}
	return 24443
}

func detectLocalInterfaceIPs() (ipv4, ipv6 string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsPrivate() {
				continue
			}
			if v4 := ip.To4(); v4 != nil {
				if ipv4 == "" {
					ipv4 = v4.String()
				}
			} else if ipv6 == "" {
				ipv6 = ip.String()
			}
		}
	}
	return ipv4, ipv6
}
