package deploy

import "strings"

// RegionPreset describes recommended protocols and camouflage targets for a VPS region.
type RegionPreset struct {
	Code                 string   `json:"code" example:"JP"`
	Name                 string   `json:"name" example:"Japan"`
	Flag                 string   `json:"flag" example:"🇯🇵"`
	LineProfile          string   `json:"lineProfile" example:"low-latency"`
	Description          string   `json:"description" example:"Low-latency APAC edge; ideal for VLESS REALITY and XHTTP"`
	RecommendedProtocols []string `json:"recommendedProtocols"`
	RealityTargets       []string `json:"realityTargets"`
	DefaultRemarkPrefix  string   `json:"defaultRemarkPrefix" example:"🇯🇵 JP"`
}

var builtinRegionPresets = []RegionPreset{
	{
		Code:                 "HK",
		Name:                 "Hong Kong",
		Flag:                 "🇭🇰",
		LineProfile:          "low-latency",
		Description:          "Ultra-low latency APAC hub; VLESS REALITY Vision or XHTTP recommended.",
		RecommendedProtocols: []string{"vless-reality", "vless-tls", "shadowsocks-2022"},
		RealityTargets:       []string{"www.microsoft.com:443", "www.cloudflare.com:443", "www.apple.com:443", "aws.amazon.com:443"},
		DefaultRemarkPrefix:  "🇭🇰 HK",
	},
	{
		Code:                 "JP",
		Name:                 "Japan",
		Flag:                 "🇯🇵",
		LineProfile:          "low-latency",
		Description:          "Stable APAC route; ideal for VLESS REALITY, Trojan TLS, and TUIC v5.",
		RecommendedProtocols: []string{"vless-reality", "tuic", "vless-tls", "trojan-tls"},
		RealityTargets:       []string{"www.sony.com:443", "www.microsoft.com:443", "www.amazon.com:443", "dl.google.com:443"},
		DefaultRemarkPrefix:  "🇯🇵 JP",
	},
	{
		Code:                 "SG",
		Name:                 "Singapore",
		Flag:                 "🇸🇬",
		LineProfile:          "balanced",
		Description:          "Southeast Asia hub; VLESS REALITY and Hysteria2 cover peak congestion.",
		RecommendedProtocols: []string{"vless-reality", "hysteria2", "tuic"},
		RealityTargets:       []string{"www.cloudflare.com:443", "aws.amazon.com:443", "www.nvidia.com:443", "www.amd.com:443"},
		DefaultRemarkPrefix:  "🇸🇬 SG",
	},
	{
		Code:                 "TW",
		Name:                 "Taiwan",
		Flag:                 "🇹🇼",
		LineProfile:          "low-latency",
		Description:          "Low-latency East Asia streaming & general egress.",
		RecommendedProtocols: []string{"vless-reality", "trojan-tls", "shadowsocks-2022"},
		RealityTargets:       []string{"www.microsoft.com:443", "www.asus.com:443", "www.cloudflare.com:443"},
		DefaultRemarkPrefix:  "🇹🇼 TW",
	},
	{
		Code:                 "KR",
		Name:                 "South Korea",
		Flag:                 "🇰🇷",
		LineProfile:          "low-latency",
		Description:          "Fast East Asia route; REALITY and AmneziaWG perform well.",
		RecommendedProtocols: []string{"vless-reality", "amneziawg", "tuic"},
		RealityTargets:       []string{"www.samsung.com:443", "www.microsoft.com:443", "www.cloudflare.com:443"},
		DefaultRemarkPrefix:  "🇰🇷 KR",
	},
	{
		Code:                 "US",
		Name:                 "United States",
		Flag:                 "🇺🇸",
		LineProfile:          "high-loss",
		Description:          "Trans-Pacific long-haul route; Hysteria2 / TUIC v5 boost throughput alongside REALITY.",
		RecommendedProtocols: []string{"hysteria2", "vless-reality", "tuic", "vless-tls"},
		RealityTargets:       []string{"www.microsoft.com:443", "www.amazon.com:443", "www.nvidia.com:443", "www.intel.com:443"},
		DefaultRemarkPrefix:  "🇺🇸 US",
	},
	{
		Code:                 "DE",
		Name:                 "Germany",
		Flag:                 "🇩🇪",
		LineProfile:          "high-loss",
		Description:          "Central Europe core; pair Hysteria2 or TUIC v5 with VLESS REALITY for reliability.",
		RecommendedProtocols: []string{"hysteria2", "vless-reality", "tuic", "amneziawg"},
		RealityTargets:       []string{"www.cloudflare.com:443", "www.microsoft.com:443", "www.amd.com:443"},
		DefaultRemarkPrefix:  "🇩🇪 DE",
	},
	{
		Code:                 "GB",
		Name:                 "United Kingdom",
		Flag:                 "🇬🇧",
		LineProfile:          "high-loss",
		Description:          "Western Europe egress; Hysteria2 and VLESS REALITY handle long-distance RTT.",
		RecommendedProtocols: []string{"hysteria2", "vless-reality", "trojan-tls"},
		RealityTargets:       []string{"www.cloudflare.com:443", "www.microsoft.com:443", "aws.amazon.com:443"},
		DefaultRemarkPrefix:  "🇬🇧 GB",
	},
	{
		Code:                 "NL",
		Name:                 "Netherlands",
		Flag:                 "🇳🇱",
		LineProfile:          "high-loss",
		Description:          "High-bandwidth EU peering; great for Hysteria2, TUIC v5, and VLESS REALITY.",
		RecommendedProtocols: []string{"hysteria2", "tuic", "vless-reality"},
		RealityTargets:       []string{"www.cloudflare.com:443", "www.microsoft.com:443", "dl.google.com:443"},
		DefaultRemarkPrefix:  "🇳🇱 NL",
	},
	{
		Code:                 "FR",
		Name:                 "France",
		Flag:                 "🇫🇷",
		LineProfile:          "high-loss",
		Description:          "Western Europe node; Hysteria2 and VLESS REALITY recommended.",
		RecommendedProtocols: []string{"hysteria2", "vless-reality", "vless-tls"},
		RealityTargets:       []string{"www.cloudflare.com:443", "www.microsoft.com:443"},
		DefaultRemarkPrefix:  "🇫🇷 FR",
	},
	{
		Code:                 "CA",
		Name:                 "Canada",
		Flag:                 "🇨🇦",
		LineProfile:          "high-loss",
		Description:          "North America alternative egress; Hysteria2 and VLESS REALITY recommended.",
		RecommendedProtocols: []string{"hysteria2", "vless-reality", "tuic"},
		RealityTargets:       []string{"www.microsoft.com:443", "www.amazon.com:443"},
		DefaultRemarkPrefix:  "🇨🇦 CA",
	},
	{
		Code:                 "AU",
		Name:                 "Australia",
		Flag:                 "🇦🇺",
		LineProfile:          "balanced",
		Description:          "Oceania egress; VLESS REALITY and Hysteria2 balance latency and stability.",
		RecommendedProtocols: []string{"vless-reality", "hysteria2", "tuic"},
		RealityTargets:       []string{"www.cloudflare.com:443", "aws.amazon.com:443"},
		DefaultRemarkPrefix:  "🇦🇺 AU",
	},
	{
		Code:                 "OTHER",
		Name:                 "Other Region",
		Flag:                 "🌐",
		LineProfile:          "balanced",
		Description:          "General-purpose VPS preset starting with zero-domain VLESS REALITY and Hysteria2.",
		RecommendedProtocols: []string{"vless-reality", "hysteria2", "vless-tls", "shadowsocks-2022"},
		RealityTargets:       []string{"www.microsoft.com:443", "www.cloudflare.com:443", "aws.amazon.com:443"},
		DefaultRemarkPrefix:  "🌐 VPS",
	},
}

func RegionPresets() []RegionPreset {
	out := make([]RegionPreset, len(builtinRegionPresets))
	copy(out, builtinRegionPresets)
	return out
}

func LookupRegion(code string) RegionPreset {
	norm := strings.ToUpper(strings.TrimSpace(code))
	for _, preset := range builtinRegionPresets {
		if preset.Code == norm {
			return preset
		}
	}
	fallback := builtinRegionPresets[len(builtinRegionPresets)-1]
	if norm != "" {
		fallback.Code = norm
		fallback.Name = norm
		fallback.DefaultRemarkPrefix = fallback.Flag + " " + norm
	}
	return fallback
}
