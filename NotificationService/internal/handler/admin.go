package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/dto"
	"github.com/sustatov027-max/ScamBreak/pkg/logger"
	"github.com/sustatov027-max/ScamBreak/pkg/pagination"
	"github.com/sustatov027-max/ScamBreak/pkg/ratelimit"
)

type IncidentService interface {
	GetIncident(ctx context.Context, uid uuid.UUID) (*dto.IncidentResponse, error)
	ListIncidents(ctx context.Context, f dto.IncidentFilter) (*pagination.PagedResponse[dto.IncidentResponse], error)
	UpdateIncidentStatus(ctx context.Context, uid uuid.UUID, status string) (*dto.IncidentResponse, error)
}

type AuditService interface {
	GetEventChain(ctx context.Context, paymentUID uuid.UUID) ([]dto.AuditLogResponse, error)
}

type AdminHandler struct {
	incidents IncidentService
	audits    AuditService
}

func NewAdminHandler(incidents IncidentService, audits AuditService) *AdminHandler {
	return &AdminHandler{
		incidents: incidents,
		audits:    audits,
	}
}

// RegisterAdminRoutes регистрирует маршруты администратора для NotificationService
func RegisterAdminRoutes(adminGroup *gin.RouterGroup, h *AdminHandler) {
	// Инциденты безопасности
	incidents := adminGroup.Group("/incidents")
	incidents.Use(ratelimit.AdminRateLimit())
	{
		incidents.GET("", h.ListIncidents)
		incidents.GET("/:uid", h.GetIncident)
		incidents.PATCH("/:uid/status", h.UpdateIncidentStatus)
	}

	// Журнал аудита
	audit := adminGroup.Group("/audit")
	audit.Use(ratelimit.AdminRateLimit())
	{
		audit.GET("/:paymentUid", h.GetAuditChain)
	}
}

// ListIncidents возвращает постраничный список инцидентов с динамической фильтрацией
func (h *AdminHandler) ListIncidents(c *gin.Context) {
	pag, err := pagination.Parse(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var filter dto.IncidentFilter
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

	// Дополнительный парсинг query-параметров при необходимости
	if uUID := c.Query("user_uid"); uUID != "" {
		if parsed, err := uuid.Parse(uUID); err == nil {
			filter.UserUID = &parsed
		}
	}
	if rl := c.Query("risk_level"); rl != "" {
		filter.RiskLevel = &rl
	}
	if st := c.Query("status"); st != "" {
		filter.Status = &st
	}
	if it := c.Query("incident_type"); it != "" {
		filter.IncidentType = &it
	}
	if minScore := c.Query("min_risk_score"); minScore != "" {
		if val, err := strconv.Atoi(minScore); err == nil {
			filter.MinRiskScore = &val
		}
	}
	if maxScore := c.Query("max_risk_score"); maxScore != "" {
		if val, err := strconv.Atoi(maxScore); err == nil {
			filter.MaxRiskScore = &val
		}
	}

	filter.Page = pag.Page
	filter.PageSize = pag.PageSize

	res, err := h.incidents.ListIncidents(c.Request.Context(), filter)
	if err != nil {
		logger.Error("ошибка при получении списка инцидентов", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}

	c.JSON(http.StatusOK, res)
}

// GetIncident возвращает детальную информацию об инциденте
func (h *AdminHandler) GetIncident(c *gin.Context) {
	uid, err := uuid.Parse(c.Param("uid"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный uid инцидента"})
		return
	}

	res, err := h.incidents.GetIncident(c.Request.Context(), uid)
	if err != nil {
		if errors.Is(err, domain.ErrIncidentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		logger.Error("ошибка при получении деталей инцидента", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}

	c.JSON(http.StatusOK, res)
}

// UpdateIncidentStatus изменяет статус инцидента (OPEN, IN_REVIEW, RESOLVED, CLOSED)
func (h *AdminHandler) UpdateIncidentStatus(c *gin.Context) {
	uid, err := uuid.Parse(c.Param("uid"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный uid инцидента"})
		return
	}

	var req dto.UpdateIncidentStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректное тело запроса: " + err.Error()})
		return
	}

	res, err := h.incidents.UpdateIncidentStatus(c.Request.Context(), uid, req.Status)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidIncidentStatus) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, domain.ErrIncidentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		logger.Error("ошибка при обновлении статуса инцидента", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}

	c.JSON(http.StatusOK, res)
}

// GetAuditChain возвращает хронологическую цепочку событий аудита по payment_uid
func (h *AdminHandler) GetAuditChain(c *gin.Context) {
	paymentUID, err := uuid.Parse(c.Param("paymentUid"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "некорректный paymentUid"})
		return
	}

	chain, err := h.audits.GetEventChain(c.Request.Context(), paymentUID)
	if err != nil {
		logger.Error("ошибка при получении цепочки событий аудита", logger.Err(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "внутренняя ошибка сервера"})
		return
	}

	if chain == nil {
		chain = []dto.AuditLogResponse{}
	}

	c.JSON(http.StatusOK, chain)
}
