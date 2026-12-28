package model

// DeployNodeMeta stores region, network, and tagging metadata per node (NodeId 0 = local panel).
type DeployNodeMeta struct {
	Id            int      `json:"id" gorm:"primaryKey;autoIncrement" example:"1"`
	NodeId        int      `json:"nodeId" gorm:"uniqueIndex;not null;default:0" example:"0"`
	RegionCode    string   `json:"regionCode" gorm:"index;default:''" example:"JP"`
	RegionName    string   `json:"regionName" gorm:"default:''" example:"Japan"`
	CountryFlag   string   `json:"countryFlag" gorm:"default:''" example:"🇯🇵"`
	ISP           string   `json:"isp" gorm:"default:''" example:"IIJ"`
	LineType      string   `json:"lineType" gorm:"default:'direct'" example:"direct"`
	PublicIPv4    string   `json:"publicIpv4" gorm:"column:public_ipv4;default:''" example:"203.0.113.10"`
	PublicIPv6    string   `json:"publicIpv6" gorm:"column:public_ipv6;default:''" example:""`
	Tags          []string `json:"tags" gorm:"serializer:json"`
	DefaultDomain string   `json:"defaultDomain" gorm:"default:''" example:"jp01.example.com"`
	UpdatedAt     int64    `json:"updatedAt" gorm:"autoUpdateTime" example:"1765350000"`
}

// DeployExportProfile stores reusable share-link parameter override presets.
type DeployExportProfile struct {
	Id                  int               `json:"id" gorm:"primaryKey;autoIncrement" example:"1"`
	Name                string            `json:"name" gorm:"uniqueIndex;not null" example:"CF Preferred IP"`
	Scope               string            `json:"scope" gorm:"not null;default:'global'" example:"global"`
	TargetId            int               `json:"targetId" gorm:"not null;default:0" example:"0"`
	OverrideAddress     string            `json:"overrideAddress" gorm:"default:''" example:"104.16.132.229"`
	OverridePort        int               `json:"overridePort" gorm:"default:0" example:"443"`
	OverrideSNI         string            `json:"overrideSni" gorm:"column:override_sni;default:''" example:"node.example.com"`
	OverrideHost        string            `json:"overrideHost" gorm:"default:''" example:"node.example.com"`
	OverridePath        string            `json:"overridePath" gorm:"default:''" example:"/ws"`
	OverrideFingerprint string            `json:"overrideFingerprint" gorm:"default:''" example:"chrome"`
	OverrideALPN        string            `json:"overrideAlpn" gorm:"column:override_alpn;default:''" example:"h2,http/1.1"`
	OverrideFlow        string            `json:"overrideFlow" gorm:"default:''" example:"xtls-rprx-vision"`
	AllowInsecure       *bool             `json:"allowInsecure,omitempty" gorm:"default:null"`
	ExtraParams         map[string]string `json:"extraParams" gorm:"serializer:json"`
	RemarkTemplate      string            `json:"remarkTemplate" gorm:"default:'{{flag}} {{region}} | {{protocol}} | {{remark}}'" example:"{{flag}} {{region}} | {{protocol}} | {{remark}}"`
	IsDefault           bool              `json:"isDefault" gorm:"default:false" example:"false"`
	UpdatedAt           int64             `json:"updatedAt" gorm:"autoUpdateTime" example:"1765350000"`
}

// DeploySubProfile defines a multi-client node-group subscription template.
type DeploySubProfile struct {
	Id               int      `json:"id" gorm:"primaryKey;autoIncrement" example:"1"`
	Name             string   `json:"name" gorm:"uniqueIndex;not null" example:"Global Multi-Region"`
	ShareToken       string   `json:"shareToken" gorm:"uniqueIndex;not null" example:"a1b2c3d4e5f60718293a4b5c6d7e8f90"`
	Enabled          bool     `json:"enabled" gorm:"default:true" example:"true"`
	DefaultTarget    string   `json:"defaultTarget" gorm:"not null;default:'mihomo'" example:"mihomo"`
	IncludeNodeIds   []int    `json:"includeNodeIds" gorm:"serializer:json"`
	IncludeRegions   []string `json:"includeRegions" gorm:"serializer:json"`
	IncludeProtocols []string `json:"includeProtocols" gorm:"serializer:json"`
	ClientEmail      string   `json:"clientEmail" gorm:"default:''" example:""`
	ExportProfileId  int      `json:"exportProfileId" gorm:"default:0" example:"0"`
	GroupByRegion    bool     `json:"groupByRegion" gorm:"default:true" example:"true"`
	GroupByProtocol  bool     `json:"groupByProtocol" gorm:"default:false" example:"false"`
	EnableAutoTest   bool     `json:"enableAutoTest" gorm:"default:true" example:"true"`
	EnableFallback   bool     `json:"enableFallback" gorm:"default:true" example:"true"`
	RoutingMode      string   `json:"routingMode" gorm:"not null;default:'bypass_cn'" example:"bypass_cn"`
	TestURL          string   `json:"testUrl" gorm:"column:test_url;default:'https://www.gstatic.com/generate_204'" example:"https://www.gstatic.com/generate_204"`
	TestInterval     int      `json:"testInterval" gorm:"default:300" example:"300"`
	CustomRules      []string `json:"customRules" gorm:"serializer:json"`
	UpdatedAt        int64    `json:"updatedAt" gorm:"autoUpdateTime" example:"1765350000"`
}

// DeployBlueprint stores reusable protocol deployment templates for single or multi-region dispatch.
type DeployBlueprint struct {
	Id              int      `json:"id" gorm:"primaryKey;autoIncrement" example:"1"`
	Name            string   `json:"name" gorm:"uniqueIndex;not null" example:"APAC VLESS REALITY"`
	Description     string   `json:"description" gorm:"default:''" example:"Zero-domain REALITY Vision preset for low-latency APAC nodes"`
	RegionCodes     []string `json:"regionCodes" gorm:"serializer:json"`
	Protocol        string   `json:"protocol" gorm:"not null" example:"vless-reality"`
	ConfigJSON      string   `json:"configJson" gorm:"column:config_json;type:text;not null" example:"{\"port\":443}"`
	ExportProfileId int      `json:"exportProfileId" gorm:"default:0" example:"0"`
	UpdatedAt       int64    `json:"updatedAt" gorm:"autoUpdateTime" example:"1765350000"`
}

// DeployBootstrapToken authorizes one or more remote agent nodes to self-enroll via mTLS.
type DeployBootstrapToken struct {
	Id         int      `json:"id" gorm:"primaryKey;autoIncrement" example:"1"`
	Name       string   `json:"name" gorm:"not null" example:"jp-tokyo-batch"`
	TokenHash  string   `json:"-" gorm:"uniqueIndex;not null"`
	RegionCode string   `json:"regionCode" gorm:"default:''" example:"JP"`
	RegionName string   `json:"regionName" gorm:"default:''" example:"Japan"`
	Tags       []string `json:"tags" gorm:"serializer:json"`
	MaxUses    int      `json:"maxUses" gorm:"not null;default:1" example:"1"`
	UsedCount  int      `json:"usedCount" gorm:"not null;default:0" example:"0"`
	ExpiresAt  int64    `json:"expiresAt" gorm:"not null" example:"1765360000"`
	Enabled    bool     `json:"enabled" gorm:"not null;default:true" example:"true"`
	CreatedAt  int64    `json:"createdAt" gorm:"autoCreateTime" example:"1765350000"`
}
