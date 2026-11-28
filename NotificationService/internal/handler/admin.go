package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/sustatov027-max/ScamBreak/pkg/ratelimit"
)

type AdminHandler struct{}

func NewAdminHandler() *AdminHandler {
	return &AdminHandler{}
}

// RegisterAdminRoutes регистрирует маршруты администратора для NotificationService
func RegisterAdminRoutes(adminGroup *gin.RouterGroup, h *AdminHandler) {
	admin := adminGroup.Group("/notifications")
	admin.Use(ratelimit.AdminRateLimit())
	{
		admin.GET("/ping", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"status":  "ok",
				"service": "NotificationService",
			})
		})
	}
}
