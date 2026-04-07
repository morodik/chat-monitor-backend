package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/morodik/chat-monitor-backend/db"
	"github.com/morodik/chat-monitor-backend/models"
	"github.com/morodik/chat-monitor-backend/services"
)

type StartReq struct {
	Platform   string `json:"platform" binding:"required"`
	Identifier string `json:"identifier" binding:"required"`
}

func StartTracking(c *gin.Context) {
	userID := c.GetUint("user_id")

	var req StartReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Неверный формат данных"})
		return
	}

	svc := services.GetChatService()
	if err := svc.Start(req.Platform, req.Identifier); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	historyEntry := models.ListeningHistory{
		UserID:    userID,
		Platform:  req.Platform,
		Nickname:  req.Identifier,
		StartedAt: time.Now(),
	}

	if err := db.DB.Create(&historyEntry).Error; err != nil {
		svc.StopService()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Не удалось сохранить сессию"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "Прослушка запущена",
		"channel":  req.Identifier,
		"platform": req.Platform,
	})
}

func GetProblematicMessages(c *gin.Context) {
	msgs := services.GetChatService().GetProblematicMessages()
	c.JSON(http.StatusOK, msgs)
}

func StopTracking(c *gin.Context) {
	userID := c.GetUint("user_id")

	services.GetChatService().StopService()

	var lastSession models.ListeningHistory
	if err := db.DB.Where("user_id = ? AND ended_at IS NULL", userID).
		Order("started_at DESC").
		First(&lastSession).Error; err == nil {
		now := time.Now()
		lastSession.EndedAt = &now
		db.DB.Save(&lastSession)
	}

	c.JSON(http.StatusOK, gin.H{"message": "Остановлено"})
}
