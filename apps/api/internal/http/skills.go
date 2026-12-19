package httpapi

import (
	"github.com/beancount-gs/api/internal/agent"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"strings"
)

func (h *AIHandlers) Skills(c *gin.Context) {
	l, ok := requireLedger(c, h.Store, "viewer")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	admin := CurrentUser(c).IsAdmin
	owner := l.Role == "owner"
	if c.Request.Method == "GET" && strings.HasSuffix(c.Request.URL.Path, "/depreciation.zip") {
		data, err := agent.OfficialZip()
		if err != nil {
			Error(c, 500, "PACKAGE", "无法生成插件包", nil)
			return
		}
		c.Header("Content-Disposition", "attachment; filename=depreciation-1.0.0.zip")
		c.Data(200, "application/zip", data)
		return
	}
	if (c.Request.Method == "POST" || c.Request.Method == "DELETE") && !admin {
		Error(c, 403, "FORBIDDEN", "仅实例管理员可安装或卸载插件", nil)
		return
	}
	if c.Request.Method == "PUT" && !owner {
		Error(c, 403, "FORBIDDEN", "仅账本所有者可更改技能开关", nil)
		return
	}
	_, list, err := h.Service.SkillSnapshot(ctx, l.ID)
	if err != nil {
		Error(c, 500, "SKILLS", "读取技能失败，请检查本地技能目录及 ID 冲突", nil)
		return
	}
	id := c.Param("skill_id")
	var current agent.Info
	for _, item := range list {
		if item.ID == id {
			current = item
		}
	}
	switch c.Request.Method {
	case "GET":
		c.JSON(200, gin.H{"items": list, "admin": admin, "owner": owner})
		return
	case "POST":
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, agent.MaxArchive)
		data, e := io.ReadAll(c.Request.Body)
		if e != nil {
			BadRequest(c, "ZIP 大小不能超过 1 MiB")
			return
		}
		skill, doc, e := agent.ReadPackage(data)
		if e != nil {
			BadRequest(c, e.Error())
			return
		}
		for _, item := range list {
			if item.ID == skill.ID {
				Error(c, 409, "DUPLICATE", "该技能 ID 已存在", nil)
				return
			}
		}
		var added bool
		added, err = h.Store.InstallSkill(ctx, skill.ID, doc)
		if err == nil && !added {
			Error(c, 409, "LIMIT", "技能已存在或已达到 64 个插件上限", nil)
			return
		}
	case "PUT", "DELETE":
		if current.ID == "" {
			Error(c, 404, "NOT_FOUND", "技能不存在", nil)
			return
		}
		installed := current.Source == "installed" || current.Source == "official"
		if c.Request.Method == "DELETE" {
			if !installed {
				BadRequest(c, "仅可卸载通过 ZIP 安装的技能")
				return
			}
			err = h.Store.UninstallSkill(ctx, id)
		} else {
			var form struct {
				Enabled *bool `json:"enabled"`
			}
			if c.ShouldBindJSON(&form) != nil || form.Enabled == nil {
				BadRequest(c, "请指定启用状态")
				return
			}
			var changed bool
			changed, err = h.Store.EnableSkill(ctx, l.ID, id, *form.Enabled, installed)
			if err == nil && !changed {
				Error(c, 409, "STALE", "插件已变更，请刷新", nil)
				return
			}
		}
	}
	if err != nil {
		Error(c, 500, "SKILLS", "保存技能设置失败", nil)
		return
	}
	c.Status(204)
}
