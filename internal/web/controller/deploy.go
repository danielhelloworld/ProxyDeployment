package controller

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/deploy"
	"github.com/mhsanaei/3x-ui/v3/internal/web/middleware"
	"github.com/mhsanaei/3x-ui/v3/internal/web/session"
)

// DeployController exposes the guided deployment wizard, link customizer, multi-client subscription, and fleet APIs.
type DeployController struct{}

func NewDeployController(g *gin.RouterGroup) *DeployController {
	a := &DeployController{}
	a.initRouter(g)
	return a
}

func (a *DeployController) initRouter(g *gin.RouterGroup) {
	g.GET("/guides", a.guides)
	g.GET("/regions", a.regions)
	g.POST("/probe", a.probe)
	g.POST("/wizard/deploy", a.wizardDeploy)

	g.GET("/nodeMeta", a.listNodeMeta)
	g.POST("/nodeMeta", a.upsertNodeMeta)

	g.GET("/exportProfiles", a.listExportProfiles)
	g.POST("/exportProfiles", a.saveExportProfile)
	g.POST("/exportProfiles/del/:id", a.deleteExportProfile)
	g.POST("/links/export", a.exportLinks)

	g.GET("/subProfiles", a.listSubProfiles)
	g.POST("/subProfiles", a.saveSubProfile)
	g.POST("/subProfiles/del/:id", a.deleteSubProfile)
	g.POST("/sub/render", a.renderSub)

	g.GET("/blueprints", a.listBlueprints)
	g.POST("/blueprints", a.saveBlueprint)
	g.POST("/blueprints/del/:id", a.deleteBlueprint)

	g.GET("/bootstrapTokens", a.listBootstrapTokens)
	g.POST("/bootstrapTokens", a.createBootstrapToken)
	g.POST("/bootstrapTokens/revoke/:id", a.revokeBootstrapToken)
	g.POST("/fleet/dispatch", a.dispatchFleet)

	g.GET("/bundle/export", a.exportBundle)
	g.POST("/bundle/import", a.importBundle)
}

// RegisterPublicDeployRoutes registers token-authenticated agent enrollment and public subscription download routes.
func RegisterPublicDeployRoutes(g *gin.RouterGroup) {
	g.POST("/deploy/enroll", middleware.MaxBodyBytes(64<<10), handlePublicAgentEnroll)
	g.GET("/deploy/sub/:token", handlePublicDeploySub)
}

func handlePublicAgentEnroll(c *gin.Context) {
	var req deploy.AgentEnrollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "enroll agent", err)
		return
	}
	res, err := deploy.EnrollAgentNode(req)
	jsonMsgObj(c, "enroll agent", res, err)
}

func handlePublicDeploySub(c *gin.Context) {
	token := strings.TrimSpace(c.Param("token"))
	profile, err := deploy.GetSubProfileByToken(token)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	target := strings.TrimSpace(c.Query("target"))
	if target == "" {
		target = detectSubTargetFromUA(c.GetHeader("User-Agent"), profile.DefaultTarget)
	}
	exportID, _ := strconv.Atoi(c.Query("exportProfileId"))
	res, err := deploy.RenderMultiClientSubscription(requestHostOnly(c), deploy.SubRenderRequest{
		InlineProfile:   profile,
		Target:          target,
		ExportProfileId: exportID,
		Host:            strings.TrimSpace(c.Query("host")),
	})
	if err != nil {
		c.String(http.StatusNotFound, err.Error())
		return
	}
	c.Header("Content-Disposition", "inline; filename=\""+res.Filename+"\"")
	c.Header("Profile-Update-Interval", "12")
	c.Data(http.StatusOK, res.ContentType, []byte(res.Content))
}

func detectSubTargetFromUA(ua, fallback string) string {
	lower := strings.ToLower(ua)
	switch {
	case strings.Contains(lower, "sing-box") || strings.Contains(lower, "sfa") || strings.Contains(lower, "sfi") || strings.Contains(lower, "sfm"):
		return "singbox"
	case strings.Contains(lower, "clash") || strings.Contains(lower, "mihomo") || strings.Contains(lower, "stash") || strings.Contains(lower, "flclash"):
		return "mihomo"
	case strings.Contains(lower, "shadowrocket"):
		return "shadowrocket"
	case strings.Contains(lower, "surge"):
		return "surge"
	case strings.Contains(lower, "v2ray") || strings.Contains(lower, "nekobox") || strings.Contains(lower, "nekoray"):
		return "v2ray"
	default:
		return fallback
	}
}

func requestHostOnly(c *gin.Context) string {
	host := strings.TrimSpace(c.Request.Host)
	if strings.HasPrefix(host, "[") {
		if idx := strings.LastIndex(host, "]"); idx > 0 {
			return host[1:idx]
		}
	}
	if idx := strings.LastIndex(host, ":"); idx > 0 && !strings.Contains(host[:idx], ":") {
		return host[:idx]
	}
	return host
}

func requestBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	basePath := strings.TrimRight(c.GetString("base_path"), "/")
	return scheme + "://" + c.Request.Host + basePath
}

func currentUserID(c *gin.Context) int {
	if u := session.GetLoginUser(c); u != nil && u.Id > 0 {
		return u.Id
	}
	return 1
}

func (a *DeployController) guides(c *gin.Context) {
	jsonObj(c, deploy.ProtocolGuides(), nil)
}

func (a *DeployController) regions(c *gin.Context) {
	jsonObj(c, deploy.RegionPresets(), nil)
}

func (a *DeployController) probe(c *gin.Context) {
	var req deploy.ProbeRequest
	_ = c.ShouldBindJSON(&req)
	res, err := deploy.ProbeEnvironment(c.Request.Context(), req)
	jsonMsgObj(c, "probe environment", res, err)
}

func (a *DeployController) wizardDeploy(c *gin.Context) {
	var req deploy.WizardDeployRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "deploy protocol", err)
		return
	}
	res, err := deploy.ExecuteWizardDeploy(currentUserID(c), requestHostOnly(c), req)
	jsonMsgObj(c, "deploy protocol", res, err)
}

func (a *DeployController) listNodeMeta(c *gin.Context) {
	list, err := deploy.ListNodeMetas()
	jsonObj(c, list, err)
}

func (a *DeployController) upsertNodeMeta(c *gin.Context) {
	var req model.DeployNodeMeta
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "save node metadata", err)
		return
	}
	saved, err := deploy.UpsertNodeMeta(req)
	jsonMsgObj(c, "save node metadata", saved, err)
}

func (a *DeployController) listExportProfiles(c *gin.Context) {
	list, err := deploy.ListExportProfiles()
	jsonObj(c, list, err)
}

func (a *DeployController) saveExportProfile(c *gin.Context) {
	var req model.DeployExportProfile
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "save export profile", err)
		return
	}
	saved, err := deploy.SaveExportProfile(req)
	jsonMsgObj(c, "save export profile", saved, err)
}

func (a *DeployController) deleteExportProfile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "delete export profile", err)
		return
	}
	jsonMsg(c, "delete export profile", deploy.DeleteExportProfile(id))
}

func (a *DeployController) exportLinks(c *gin.Context) {
	var req deploy.LinkExportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "export links", err)
		return
	}
	res, err := deploy.ExportCustomizedLinks(currentUserID(c), requestHostOnly(c), req)
	jsonMsgObj(c, "export links", res, err)
}

func (a *DeployController) listSubProfiles(c *gin.Context) {
	list, err := deploy.ListSubProfiles()
	jsonObj(c, list, err)
}

func (a *DeployController) saveSubProfile(c *gin.Context) {
	var req model.DeploySubProfile
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "save subscription profile", err)
		return
	}
	saved, err := deploy.SaveSubProfile(req)
	jsonMsgObj(c, "save subscription profile", saved, err)
}

func (a *DeployController) deleteSubProfile(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "delete subscription profile", err)
		return
	}
	jsonMsg(c, "delete subscription profile", deploy.DeleteSubProfile(id))
}

func (a *DeployController) renderSub(c *gin.Context) {
	var req deploy.SubRenderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "render subscription", err)
		return
	}
	res, err := deploy.RenderMultiClientSubscription(requestHostOnly(c), req)
	jsonMsgObj(c, "render subscription", res, err)
}

func (a *DeployController) listBlueprints(c *gin.Context) {
	list, err := deploy.ListBlueprints()
	jsonObj(c, list, err)
}

func (a *DeployController) saveBlueprint(c *gin.Context) {
	var req model.DeployBlueprint
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "save blueprint", err)
		return
	}
	saved, err := deploy.SaveBlueprint(req)
	jsonMsgObj(c, "save blueprint", saved, err)
}

func (a *DeployController) deleteBlueprint(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "delete blueprint", err)
		return
	}
	jsonMsg(c, "delete blueprint", deploy.DeleteBlueprint(id))
}

func (a *DeployController) listBootstrapTokens(c *gin.Context) {
	list, err := deploy.ListBootstrapTokens()
	jsonObj(c, list, err)
}

func (a *DeployController) createBootstrapToken(c *gin.Context) {
	var req deploy.BootstrapTokenCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "create bootstrap token", err)
		return
	}
	res, err := deploy.CreateBootstrapToken(req, requestBaseURL(c))
	jsonMsgObj(c, "create bootstrap token", res, err)
}

func (a *DeployController) revokeBootstrapToken(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "revoke bootstrap token", err)
		return
	}
	jsonMsg(c, "revoke bootstrap token", deploy.RevokeBootstrapToken(id))
}

func (a *DeployController) dispatchFleet(c *gin.Context) {
	var req deploy.FleetDispatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "dispatch fleet", err)
		return
	}
	res, err := deploy.DispatchBlueprintToFleet(currentUserID(c), requestHostOnly(c), req)
	jsonMsgObj(c, "dispatch fleet", res, err)
}

func (a *DeployController) exportBundle(c *gin.Context) {
	bundle, err := deploy.ExportPortableBundle()
	jsonMsgObj(c, "export bundle", bundle, err)
}

func (a *DeployController) importBundle(c *gin.Context) {
	var req deploy.BundleImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "import bundle", err)
		return
	}
	report, err := deploy.ImportPortableBundle(req)
	jsonMsgObj(c, "import bundle", report, err)
}
