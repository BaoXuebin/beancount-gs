package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func (h *LedgerHandlers) Members(c *gin.Context) {
	l, ok := requireLedger(c, h.Store, "")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	if c.Request.Method == http.MethodGet {
		rows, err := h.Store.Members(ctx, l.ID)
		if err != nil {
			Error(c, 500, "INTERNAL", "读取成员失败", nil)
			return
		}
		c.JSON(200, rows)
		return
	}
	if l.Role != "owner" {
		Error(c, 403, "FORBIDDEN", "仅账本所有者可管理成员", nil)
		return
	}
	owner := CurrentUser(c).ID
	var err error
	if c.Request.Method == http.MethodDelete {
		ok, err = h.Store.RemoveMember(ctx, l.ID, owner, c.Param("user_id"))
	} else {
		var f struct {
			Login string `json:"login"`
			Role  string `json:"role"`
		}
		if c.ContentType() != "application/json" || c.ShouldBindJSON(&f) != nil {
			BadRequest(c, "请填写账号和角色")
			return
		}
		ok, err = h.Store.SetMember(ctx, l.ID, owner, strings.TrimSpace(f.Login), f.Role)
	}
	if err != nil {
		Error(c, 500, "INTERNAL", "保存成员失败", nil)
		return
	}
	if !ok {
		BadRequest(c, "请检查账号是否已启用、角色是否有效，不能修改所有者")
		return
	}
	c.Status(http.StatusNoContent)
}
