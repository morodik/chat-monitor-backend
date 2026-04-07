package handlers

import (
	"net/http"

	"github.com/morodik/chat-monitor-backend/db"
	"github.com/morodik/chat-monitor-backend/models"

	"github.com/gin-gonic/gin"
)

func GetUser(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Не авторизован"})
		return
	}

	var user models.User
	if err := db.DB.Where("id = ?", userID).First(&user).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Пользователь не найден"})
		return
	}

	role := user.Role
	if role == "" {
		role = "user"
	}

	c.JSON(http.StatusOK, gin.H{
		"id":    user.ID,
		"email": user.Email,
		"role":  role,
	})
}
