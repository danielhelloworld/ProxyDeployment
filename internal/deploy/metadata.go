package deploy

import (
	"encoding/json"
	"errors"
	"strings"

	"gorm.io/gorm"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func GetOrInitLocalNodeMeta() (*model.DeployNodeMeta, error) {
	db := database.GetDB()
	if db == nil {
		return nil, errors.New("database is not initialized")
	}
	var meta model.DeployNodeMeta
	err := db.Where("node_id = ?", 0).First(&meta).Error
	if err == nil {
		return &meta, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	region := LookupRegion(config.GetDeployRegion())
	var tags []string
	if rawTags := config.GetDeployTags(); rawTags != "" {
		for part := range strings.SplitSeq(rawTags, ",") {
			if t := strings.TrimSpace(part); t != "" {
				tags = append(tags, t)
			}
		}
	}
	ipv4, ipv6 := detectLocalInterfaceIPs()
	meta = model.DeployNodeMeta{
		NodeId:      0,
		RegionCode:  region.Code,
		RegionName:  region.Name,
		CountryFlag: region.Flag,
		LineType:    region.LineProfile,
		PublicIPv4:  ipv4,
		PublicIPv6:  ipv6,
		Tags:        tags,
	}
	if createErr := db.Create(&meta).Error; createErr != nil {
		return &meta, nil
	}
	return &meta, nil
}

func ListNodeMetas() ([]model.DeployNodeMeta, error) {
	_, _ = GetOrInitLocalNodeMeta()
	var list []model.DeployNodeMeta
	err := database.GetDB().Order("node_id ASC").Find(&list).Error
	return list, err
}

func UpsertNodeMeta(req model.DeployNodeMeta) (*model.DeployNodeMeta, error) {
	db := database.GetDB()
	region := LookupRegion(req.RegionCode)
	req.RegionCode = region.Code
	if strings.TrimSpace(req.RegionName) == "" {
		req.RegionName = region.Name
	}
	if strings.TrimSpace(req.CountryFlag) == "" {
		req.CountryFlag = region.Flag
	}
	if strings.TrimSpace(req.LineType) == "" {
		req.LineType = region.LineProfile
	}

	var existing model.DeployNodeMeta
	err := db.Where("node_id = ?", req.NodeId).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		req.Id = 0
		if err := db.Create(&req).Error; err != nil {
			return nil, err
		}
		return &req, nil
	}
	if err != nil {
		return nil, err
	}
	req.Id = existing.Id
	if err := db.Save(&req).Error; err != nil {
		return nil, err
	}
	return &req, nil
}

func resolveNodeMetaForInbound(inbound *model.Inbound) *model.DeployNodeMeta {
	db := database.GetDB()
	if db == nil {
		return nil
	}
	nodeID := 0
	if inbound != nil && inbound.NodeID != nil && *inbound.NodeID > 0 {
		nodeID = *inbound.NodeID
	}
	var meta model.DeployNodeMeta
	if err := db.Where("node_id = ?", nodeID).First(&meta).Error; err == nil {
		return &meta
	}
	if nodeID == 0 {
		m, _ := GetOrInitLocalNodeMeta()
		return m
	}
	return nil
}

func ListExportProfiles() ([]model.DeployExportProfile, error) {
	var list []model.DeployExportProfile
	err := database.GetDB().Order("is_default DESC, id ASC").Find(&list).Error
	return list, err
}

func GetExportProfileByID(id int) (*model.DeployExportProfile, error) {
	var p model.DeployExportProfile
	if err := database.GetDB().First(&p, id).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func SaveExportProfile(p model.DeployExportProfile) (*model.DeployExportProfile, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return nil, errors.New("export profile name is required")
	}
	if p.Scope == "" {
		p.Scope = "global"
	}
	if strings.TrimSpace(p.RemarkTemplate) == "" {
		p.RemarkTemplate = "{{flag}} {{region}} | {{protocol}} | {{remark}}"
	}
	db := database.GetDB()
	if p.IsDefault {
		_ = db.Model(&model.DeployExportProfile{}).Where("is_default = ?", true).Update("is_default", false).Error
	}
	if p.Id > 0 {
		if err := db.Save(&p).Error; err != nil {
			return nil, err
		}
		return &p, nil
	}
	if err := db.Create(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func DeleteExportProfile(id int) error {
	return database.GetDB().Delete(&model.DeployExportProfile{}, id).Error
}

func ListBlueprints() ([]model.DeployBlueprint, error) {
	var list []model.DeployBlueprint
	err := database.GetDB().Order("id DESC").Find(&list).Error
	return list, err
}

func GetBlueprintByID(id int) (*model.DeployBlueprint, error) {
	var bp model.DeployBlueprint
	if err := database.GetDB().First(&bp, id).Error; err != nil {
		return nil, err
	}
	return &bp, nil
}

func SaveBlueprint(bp model.DeployBlueprint) (*model.DeployBlueprint, error) {
	bp.Name = strings.TrimSpace(bp.Name)
	if bp.Name == "" {
		return nil, errors.New("blueprint name is required")
	}
	bp.Protocol = strings.ToLower(strings.TrimSpace(bp.Protocol))
	if bp.Protocol == "" {
		return nil, errors.New("blueprint protocol is required")
	}
	if strings.TrimSpace(bp.ConfigJSON) == "" {
		bp.ConfigJSON = "{}"
	}
	db := database.GetDB()
	if bp.Id > 0 {
		if err := db.Save(&bp).Error; err != nil {
			return nil, err
		}
		return &bp, nil
	}
	if err := db.Create(&bp).Error; err != nil {
		return nil, err
	}
	return &bp, nil
}

func SaveBlueprintFromWizard(name string, req WizardDeployRequest) (*model.DeployBlueprint, error) {
	sanitized := req
	sanitized.NodeId = nil
	sanitized.SaveBlueprintName = ""
	raw, err := json.Marshal(sanitized)
	if err != nil {
		return nil, err
	}
	var regions []string
	if rc := strings.ToUpper(strings.TrimSpace(req.RegionCode)); rc != "" {
		regions = []string{rc}
	}
	return SaveBlueprint(model.DeployBlueprint{
		Name:            name,
		Description:     "Saved from Protocol Guided Wizard",
		RegionCodes:     regions,
		Protocol:        req.ProtocolSlug,
		ConfigJSON:      string(raw),
		ExportProfileId: req.ExportProfileId,
	})
}

func DeleteBlueprint(id int) error {
	return database.GetDB().Delete(&model.DeployBlueprint{}, id).Error
}

func ListSubProfiles() ([]model.DeploySubProfile, error) {
	var list []model.DeploySubProfile
	err := database.GetDB().Order("id ASC").Find(&list).Error
	return list, err
}

func GetSubProfileByID(id int) (*model.DeploySubProfile, error) {
	var p model.DeploySubProfile
	if err := database.GetDB().First(&p, id).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func GetSubProfileByToken(token string) (*model.DeploySubProfile, error) {
	var p model.DeploySubProfile
	if err := database.GetDB().Where("share_token = ? AND enabled = ?", strings.TrimSpace(token), true).First(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func SaveSubProfile(p model.DeploySubProfile) (*model.DeploySubProfile, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return nil, errors.New("subscription profile name is required")
	}
	if strings.TrimSpace(p.DefaultTarget) == "" {
		p.DefaultTarget = "mihomo"
	}
	if strings.TrimSpace(p.RoutingMode) == "" {
		p.RoutingMode = "bypass_cn"
	}
	if strings.TrimSpace(p.TestURL) == "" {
		p.TestURL = "https://www.gstatic.com/generate_204"
	}
	if p.TestInterval <= 0 {
		p.TestInterval = 300
	}
	db := database.GetDB()
	if p.Id > 0 {
		var existing model.DeploySubProfile
		if err := db.First(&existing, p.Id).Error; err == nil && p.ShareToken == "" {
			p.ShareToken = existing.ShareToken
		}
		if p.ShareToken == "" {
			tok, err := GenerateRandomTokenHex(16)
			if err != nil {
				return nil, err
			}
			p.ShareToken = tok
		}
		if err := db.Save(&p).Error; err != nil {
			return nil, err
		}
		return &p, nil
	}
	if strings.TrimSpace(p.ShareToken) == "" {
		tok, err := GenerateRandomTokenHex(16)
		if err != nil {
			return nil, err
		}
		p.ShareToken = tok
	}
	if err := db.Create(&p).Error; err != nil {
		return nil, err
	}
	return &p, nil
}

func DeleteSubProfile(id int) error {
	return database.GetDB().Delete(&model.DeploySubProfile{}, id).Error
}
