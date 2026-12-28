package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/crypto"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// BootstrapTokenCreateRequest mints a short-lived token used by bootstrap.sh to enroll a remote VPS agent.
type BootstrapTokenCreateRequest struct {
	Name       string   `json:"name" example:"jp-tokyo-node"`
	RegionCode string   `json:"regionCode" example:"JP"`
	RegionName string   `json:"regionName" example:"Japan"`
	Tags       []string `json:"tags"`
	MaxUses    int      `json:"maxUses" example:"1"`
	TTLMinutes int      `json:"ttlMinutes" example:"60"`
	MasterURL  string   `json:"masterUrl" example:"https://master.example.com:2053"`
}

// BootstrapTokenCreateResponse returns the created token metadata, one-time secret, and copyable install command.
type BootstrapTokenCreateResponse struct {
	Token          *model.DeployBootstrapToken `json:"token"`
	PlaintextToken string                      `json:"plaintextToken" example:"xui_join_..."`
	InstallCommand string                      `json:"installCommand" example:"bash <(curl -fsSL ...) --mode agent ..."`
}

// AgentEnrollRequest is sent by a remote VPS agent during automated pairing with the master panel.
type AgentEnrollRequest struct {
	Token      string   `json:"token" validate:"required" example:"xui_join_..."`
	Name       string   `json:"name" validate:"required" example:"jp-tokyo-01"`
	Address    string   `json:"address" validate:"required" example:"203.0.113.10"`
	Port       int      `json:"port" validate:"gte=1,lte=65535" example:"2053"`
	Scheme     string   `json:"scheme" example:"https"`
	BasePath   string   `json:"basePath" example:"/"`
	ApiToken   string   `json:"apiToken" example:""`
	RegionCode string   `json:"regionCode" example:"JP"`
	RegionName string   `json:"regionName" example:"Japan"`
	ISP        string   `json:"isp" example:"IIJ"`
	LineType   string   `json:"lineType" example:"low-latency"`
	PublicIPv4 string   `json:"publicIpv4" example:"203.0.113.10"`
	PublicIPv6 string   `json:"publicIpv6" example:""`
	Tags       []string `json:"tags"`
}

// AgentEnrollResponse returns the registered node id and master mTLS CA PEM for the agent to trust.
type AgentEnrollResponse struct {
	NodeId           int    `json:"nodeId" example:"2"`
	NodeName         string `json:"nodeName" example:"jp-tokyo-01"`
	MasterMtlsCACert string `json:"masterMtlsCaCert"`
	RegionCode       string `json:"regionCode" example:"JP"`
	Message          string `json:"message" example:"Node enrolled and ready for unified remote dispatch"`
}

// FleetDispatchRequest pushes a protocol blueprint across multiple selected or region-matched nodes.
type FleetDispatchRequest struct {
	BlueprintId    int                  `json:"blueprintId" example:"1"`
	WizardOverride *WizardDeployRequest `json:"wizardOverride,omitempty"`
	NodeIds        []int                `json:"nodeIds"`
	RegionCodes    []string             `json:"regionCodes"`
	IncludeLocal   bool                 `json:"includeLocal" example:"false"`
	DryRun         bool                 `json:"dryRun" example:"false"`
}

// FleetDispatchNodeResult reports the outcome of dispatching a blueprint to one node.
type FleetDispatchNodeResult struct {
	NodeId     int      `json:"nodeId" example:"2"`
	NodeName   string   `json:"nodeName" example:"jp-tokyo-01"`
	RegionCode string   `json:"regionCode" example:"JP"`
	Status     string   `json:"status" example:"applied"`
	InboundId  int      `json:"inboundId" example:"5"`
	Links      []string `json:"links"`
	Error      string   `json:"error" example:""`
}

// FleetDispatchResponse aggregates batch deployment outcomes across all targeted VPS regions.
type FleetDispatchResponse struct {
	DryRun    bool                      `json:"dryRun" example:"false"`
	Total     int                       `json:"total" example:"2"`
	Succeeded int                       `json:"succeeded" example:"2"`
	Failed    int                       `json:"failed" example:"0"`
	Results   []FleetDispatchNodeResult `json:"results"`
}

func CreateBootstrapToken(req BootstrapTokenCreateRequest, fallbackMasterURL string) (*BootstrapTokenCreateResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "agent-enroll-" + time.Now().Format("0102-1504")
	}
	maxUses := req.MaxUses
	if maxUses <= 0 {
		maxUses = 1
	}
	ttl := req.TTLMinutes
	if ttl <= 0 {
		ttl = 60
	}
	region := LookupRegion(req.RegionCode)
	regionName := strings.TrimSpace(req.RegionName)
	if regionName == "" {
		regionName = region.Name
	}

	rawHex, err := GenerateRandomTokenHex(24)
	if err != nil {
		return nil, err
	}
	plaintext := "xui_join_" + rawHex
	row := &model.DeployBootstrapToken{
		Name:       name,
		TokenHash:  crypto.HashTokenSHA256(plaintext),
		RegionCode: region.Code,
		RegionName: regionName,
		Tags:       req.Tags,
		MaxUses:    maxUses,
		ExpiresAt:  time.Now().Add(time.Duration(ttl) * time.Minute).Unix(),
		Enabled:    true,
	}
	if err := database.GetDB().Create(row).Error; err != nil {
		return nil, err
	}

	masterURL := strings.TrimRight(strings.TrimSpace(req.MasterURL), "/")
	if masterURL == "" {
		masterURL = strings.TrimRight(strings.TrimSpace(fallbackMasterURL), "/")
	}
	if masterURL == "" {
		masterURL = "https://<MASTER_HOST>:2053"
	}

	cmd := fmt.Sprintf("bash <(curl -fsSL https://raw.githubusercontent.com/danielhelloworld/ProxyDeployment/main/scripts/bootstrap.sh) --mode agent --master %s --join-token %s --region %s",
		masterURL, plaintext, region.Code)
	return &BootstrapTokenCreateResponse{
		Token:          row,
		PlaintextToken: plaintext,
		InstallCommand: cmd,
	}, nil
}

func ListBootstrapTokens() ([]model.DeployBootstrapToken, error) {
	var list []model.DeployBootstrapToken
	err := database.GetDB().Order("id DESC").Find(&list).Error
	return list, err
}

func RevokeBootstrapToken(id int) error {
	return database.GetDB().Model(&model.DeployBootstrapToken{}).Where("id = ?", id).Update("enabled", false).Error
}

// EnrollAgentNode validates a one-time bootstrap token, registers the node, and returns the master mTLS CA.
func EnrollAgentNode(req AgentEnrollRequest) (*AgentEnrollResponse, error) {
	tok := strings.TrimSpace(req.Token)
	if tok == "" {
		return nil, errors.New("bootstrap token is required")
	}
	hash := crypto.HashTokenSHA256(tok)
	db := database.GetDB()

	var tokenRow model.DeployBootstrapToken
	if err := db.Where("token_hash = ? AND enabled = ?", hash, true).First(&tokenRow).Error; err != nil {
		return nil, errors.New("invalid or disabled bootstrap token")
	}
	now := time.Now().Unix()
	if tokenRow.ExpiresAt > 0 && now > tokenRow.ExpiresAt {
		return nil, errors.New("bootstrap token has expired")
	}
	if tokenRow.MaxUses > 0 && tokenRow.UsedCount >= tokenRow.MaxUses {
		return nil, errors.New("bootstrap token usage limit reached")
	}

	scheme := strings.ToLower(strings.TrimSpace(req.Scheme))
	if scheme != "http" && scheme != "https" {
		scheme = "https"
	}
	basePath := strings.TrimSpace(req.BasePath)
	if basePath == "" {
		basePath = "/"
	}
	tlsMode := "mtls"
	if scheme == "http" {
		tlsMode = "skip"
	}

	nodeSvc := &service.NodeService{}
	caCert, err := nodeSvc.NodeMtlsCaCert()
	if err != nil {
		return nil, fmt.Errorf("prepare master mTLS CA: %w", err)
	}

	regionCode := strings.ToUpper(strings.TrimSpace(req.RegionCode))
	if regionCode == "" {
		regionCode = tokenRow.RegionCode
	}
	region := LookupRegion(regionCode)
	regionName := strings.TrimSpace(req.RegionName)
	if regionName == "" {
		regionName = region.Name
	}

	var savedNode model.Node
	err = db.Transaction(func(tx *gorm.DB) error {
		var existing model.Node
		findErr := tx.Where("name = ?", strings.TrimSpace(req.Name)).First(&existing).Error
		switch {
		case errors.Is(findErr, gorm.ErrRecordNotFound):
			savedNode = model.Node{
				Name:            strings.TrimSpace(req.Name),
				Remark:          fmt.Sprintf("%s %s (enrolled)", region.Flag, regionName),
				Scheme:          scheme,
				Address:         strings.TrimSpace(req.Address),
				Port:            req.Port,
				BasePath:        basePath,
				ApiToken:        strings.TrimSpace(req.ApiToken),
				Enable:          true,
				TlsVerifyMode:   tlsMode,
				InboundSyncMode: "all",
				Status:          "unknown",
			}
			if err := tx.Create(&savedNode).Error; err != nil {
				return err
			}
		case findErr != nil:
			return findErr
		default:
			existing.Scheme = scheme
			existing.Address = strings.TrimSpace(req.Address)
			existing.Port = req.Port
			existing.BasePath = basePath
			if strings.TrimSpace(req.ApiToken) != "" {
				existing.ApiToken = strings.TrimSpace(req.ApiToken)
			}
			existing.TlsVerifyMode = tlsMode
			existing.Enable = true
			if err := tx.Save(&existing).Error; err != nil {
				return err
			}
			savedNode = existing
		}

		tokenRow.UsedCount++
		if tokenRow.MaxUses > 0 && tokenRow.UsedCount >= tokenRow.MaxUses {
			tokenRow.Enabled = false
		}
		return tx.Save(&tokenRow).Error
	})
	if err != nil {
		return nil, err
	}

	mergedTags := append([]string{}, tokenRow.Tags...)
	for _, t := range req.Tags {
		if t = strings.TrimSpace(t); t != "" && !slices.Contains(mergedTags, t) {
			mergedTags = append(mergedTags, t)
		}
	}
	_, _ = UpsertNodeMeta(model.DeployNodeMeta{
		NodeId:      savedNode.Id,
		RegionCode:  region.Code,
		RegionName:  regionName,
		CountryFlag: region.Flag,
		ISP:         strings.TrimSpace(req.ISP),
		LineType:    defaultStr(req.LineType, region.LineProfile),
		PublicIPv4:  defaultStr(req.PublicIPv4, req.Address),
		PublicIPv6:  strings.TrimSpace(req.PublicIPv6),
		Tags:        mergedTags,
	})

	return &AgentEnrollResponse{
		NodeId:           savedNode.Id,
		NodeName:         savedNode.Name,
		MasterMtlsCACert: caCert,
		RegionCode:       region.Code,
		Message:          "Node enrolled and ready for unified remote dispatch",
	}, nil
}

// DispatchBlueprintToFleet deploys a wizard blueprint across selected local/remote nodes via runtime.Runtime.
func DispatchBlueprintToFleet(userId int, requestHost string, req FleetDispatchRequest) (*FleetDispatchResponse, error) {
	var baseWizard WizardDeployRequest
	if req.BlueprintId > 0 {
		bp, err := GetBlueprintByID(req.BlueprintId)
		if err != nil {
			return nil, fmt.Errorf("load blueprint %d: %w", req.BlueprintId, err)
		}
		if err := json.Unmarshal([]byte(bp.ConfigJSON), &baseWizard); err != nil {
			return nil, fmt.Errorf("parse blueprint config: %w", err)
		}
		if baseWizard.ProtocolSlug == "" {
			baseWizard.ProtocolSlug = bp.Protocol
		}
		if baseWizard.ExportProfileId == 0 {
			baseWizard.ExportProfileId = bp.ExportProfileId
		}
	}
	if req.WizardOverride != nil {
		baseWizard = *req.WizardOverride
	}
	if strings.TrimSpace(baseWizard.ProtocolSlug) == "" {
		return nil, errors.New("either blueprintId or wizardOverride.protocolSlug is required")
	}

	type dispatchTarget struct {
		nodeID     int
		name       string
		regionCode string
	}
	metasByNode := loadNodeMetaMap()
	targets := make([]dispatchTarget, 0)

	var allNodes []model.Node
	_ = database.GetDB().Where("enable = ?", true).Order("id ASC").Find(&allNodes).Error

	if req.IncludeLocal || slices.Contains(req.NodeIds, 0) {
		rc := "OTHER"
		if m := metasByNode[0]; m != nil && m.RegionCode != "" {
			rc = m.RegionCode
		}
		if len(req.RegionCodes) == 0 || containsFold(req.RegionCodes, rc) {
			targets = append(targets, dispatchTarget{nodeID: 0, name: "local", regionCode: rc})
		}
	}
	for _, n := range allNodes {
		if len(req.NodeIds) > 0 && !slices.Contains(req.NodeIds, n.Id) {
			continue
		}
		rc := "OTHER"
		if m := metasByNode[n.Id]; m != nil && m.RegionCode != "" {
			rc = m.RegionCode
		}
		if len(req.RegionCodes) > 0 && !containsFold(req.RegionCodes, rc) {
			continue
		}
		targets = append(targets, dispatchTarget{nodeID: n.Id, name: n.Name, regionCode: rc})
	}
	if len(targets) == 0 {
		return nil, errors.New("no target nodes matched selection")
	}

	resp := &FleetDispatchResponse{
		DryRun:  req.DryRun,
		Total:   len(targets),
		Results: make([]FleetDispatchNodeResult, 0, len(targets)),
	}
	for _, tgt := range targets {
		nodeReq := baseWizard
		if tgt.nodeID > 0 {
			id := tgt.nodeID
			nodeReq.NodeId = &id
		} else {
			nodeReq.NodeId = nil
		}
		nodeReq.RegionCode = tgt.regionCode
		nodeReq.SaveBlueprintName = ""
		if strings.TrimSpace(nodeReq.Remark) != "" {
			nodeReq.Remark = fmt.Sprintf("%s-%s", LookupRegion(tgt.regionCode).DefaultRemarkPrefix, tgt.name)
		}

		if req.DryRun {
			_, _, _, _, err := BuildWizardInbound(userId, nodeReq)
			if err != nil {
				resp.Failed++
				resp.Results = append(resp.Results, FleetDispatchNodeResult{
					NodeId: tgt.nodeID, NodeName: tgt.name, RegionCode: tgt.regionCode,
					Status: "failed", Error: err.Error(),
				})
				continue
			}
			resp.Succeeded++
			resp.Results = append(resp.Results, FleetDispatchNodeResult{
				NodeId: tgt.nodeID, NodeName: tgt.name, RegionCode: tgt.regionCode,
				Status: "planned",
			})
			continue
		}

		deployRes, err := ExecuteWizardDeploy(userId, requestHost, nodeReq)
		if err != nil {
			resp.Failed++
			resp.Results = append(resp.Results, FleetDispatchNodeResult{
				NodeId: tgt.nodeID, NodeName: tgt.name, RegionCode: tgt.regionCode,
				Status: "failed", Error: err.Error(),
			})
			continue
		}
		resp.Succeeded++
		resp.Results = append(resp.Results, FleetDispatchNodeResult{
			NodeId:     tgt.nodeID,
			NodeName:   tgt.name,
			RegionCode: tgt.regionCode,
			Status:     "applied",
			InboundId:  deployRes.Inbound.Id,
			Links:      deployRes.CustomLinks,
		})
	}
	return resp, nil
}
