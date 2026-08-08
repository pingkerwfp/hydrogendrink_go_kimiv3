package api

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"hydrogen-drink/water-server/internal/middleware"
	"hydrogen-drink/water-server/internal/module/wallet/service"
	"hydrogen-drink/water-server/internal/pkg/errcode"
	"hydrogen-drink/water-server/internal/pkg/response"
)

type Handler struct {
	svc *service.Service
}

func New(svc *service.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Balance(c *gin.Context) {
	uid := middleware.UID(c)
	w, err := h.svc.Balance(c.Request.Context(), uid)
	if err != nil {
		if ec, ok := err.(errcode.ErrCode); ok {
			response.Fail(c, ec)
			return
		}
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OK(c, gin.H{
		"balance":      w.Balance,
		"gift_balance": w.GiftBalance,
		"total":        w.Balance + w.GiftBalance,
		"frozen":       w.Frozen,
	})
}

func (h *Handler) Logs(c *gin.Context) {
	uid := middleware.UID(c)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	total, logs, err := h.svc.ListLogs(c.Request.Context(), uid, page, size)
	if err != nil {
		response.FailWithMsg(c, errcode.ErrInternal, err.Error())
		return
	}
	response.OKList(c, logs, total)
}
