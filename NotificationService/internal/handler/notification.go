package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/dto"
	"github.com/sustatov027-max/ScamBreak/pkg/auth"
	"github.com/sustatov027-max/ScamBreak/pkg/logger"
	"github.com/sustatov027-max/ScamBreak/pkg/pagination"
	"github.com/sustatov027-max/ScamBreak/pkg/ratelimit"
)

type UserNotificationService interface {
	ListByUser(ctx context.Context, userUID uuid.UUID, f dto.NotificationFilter) (*pagination.PagedResponse[dto.NotificationResponse], error)
	MarkRead(ctx context.Context, uid, userUID uuid.UUID) error
}

type NotificationHandler struct {
	notifications UserNotificationService
}

func NewNotificationHandler(notifications UserNotificationService) *NotificationHandler {
	return &NotificationHandler{
		notifications: notifications,
	}
}

// RegisterNotificationRoutes регистрирует маршруты уведомлений для аутентифицированных пользователей
func RegisterNotificationRoutes(apiGroup *gin.RouterGroup, h *NotificationHandler) {
	userNotifs := apiGroup.Group("/notifications")
	userNotifs.Use(ratelimit.UserRateLimit())
	{
		userNotifs.GET("", h.ListMyNotifications)
		userNotifs.PATCH("/:uid/read", h.MarkAsRead)
	}
}

// ListMyNotifications возвращает список уведомлений текущего авторизованного пользователя
func (h *NotificationHandler) ListMyNotifications(c *gin.Context) {
	userUID, ok := auth.GetUserUID(c)
	if !ok || userUID == uuid.Nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "пользователь не аутентифицирован"})
		return
	}

	pag, err := pagination.Parse(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var filter dto.NotificationFilter
	if err := c.ShouldBindQuery(&filter); err != nil {
		fromStr := c.Query("from")
		toStr := c.Query("to")
		var parseErr error
		if fromStr != "" {
			fromStr = strings.Replace(fromStr, " ", "+", 1)
			t, err := time.Parse(time.RFC3339, fromStr)
			if err != nil {
				parseErr = err
			} else {
				filter.From = &t
			}
		}
		if toStr != "" {
			toStr = strings.Replace(toStr, " ", "+", 1)
			t, err := time.Parse(time.RFC3339, toStr)
			if err != nil {
				parseErr = err
			} else {
				filter.To = &t
			}
		}
		if parseErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "неверный формат параметров периода: " + parseErr.Error()})
			return
		}
	}

	if st := c.Query("status"); st != "" {
		filter.Status = &st
	}
	if ch := c.Query("channel"); ch != "" {
		filter.Channel = &ch
	}

	filter.Page = pag.Page
	filter.PageSize = pag.PageSize

	res, err := h.notifications.ListByUser(c.Request.Context(), userUID, filter)
	if err != nil {
		logger.Error("ошибка при получении уведомлений пользователя", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}

	c.JSON(http.StatusOK, res)
}

// MarkAsRead отмечает уведомление текущего пользователя как прочитанное
func (h *NotificationHandler) MarkAsRead(c *gin.Context) {
	userUID, ok := auth.GetUserUID(c)
	if !ok || userUID == uuid.Nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "пользователь не аутентифицирован"})
		return
	}

	uid, err := uuid.Parse(c.Param("uid"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный uid уведомления"})
		return
	}

	if err := h.notifications.MarkRead(c.Request.Context(), uid, userUID); err != nil {
		if errors.Is(err, domain.ErrNotificationNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		logger.Error("ошибка при отметке уведомления как прочитанного", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
