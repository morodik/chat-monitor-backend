package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/morodik/chat-monitor-backend/db"
	"github.com/morodik/chat-monitor-backend/models"
)

// GET /api/listening-history
// handlers/history_and_favorites.go
func GetListeningHistory(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Не авторизован"})
		return
	}

	var userIDUint uint
	switch v := userID.(type) {
	case uint:
		userIDUint = v
	case float64:
		userIDUint = uint(v)
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Некорректный тип user_id"})
		return
	}

	var history []models.ListeningHistory

	result := db.DB.
		Where("user_id = ?", userIDUint).
		Order("started_at DESC").
		Limit(30).
		Find(&history)

	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Ошибка при загрузке истории",
			"details": result.Error.Error(),
		})
		return
	}

	type ListeningHistoryDTO struct {
		ID        uint    `json:"id"`
		Platform  string  `json:"platform"`
		Nickname  string  `json:"nickname"`
		StartedAt string  `json:"startedAt"`
		EndedAt   *string `json:"endedAt,omitempty"`
	}

	var dto []ListeningHistoryDTO

	for _, h := range history {
		var ended *string
		if h.EndedAt != nil {
			s := h.EndedAt.UTC().Format(time.RFC3339)
			ended = &s
		}

		dto = append(dto, ListeningHistoryDTO{
			ID:        h.ID,
			Platform:  h.Platform,
			Nickname:  h.Nickname,
			StartedAt: h.StartedAt.UTC().Format(time.RFC3339),
			EndedAt:   ended,
		})
	}

	c.JSON(http.StatusOK, dto)
}

// GET /api/favorite-channels
func GetFavorites(c *gin.Context) {
	userID := c.GetUint("user_id")

	var favorites []models.FavoriteChannel
	db.DB.Where("user_id = ?", userID).Find(&favorites)

	// ← Явно задаём имена полей в JSON
	type FavDTO struct {
		ID       uint   `json:"id"`
		Platform string `json:"platform"`
		Nickname string `json:"nickname"`
	}

	var result []FavDTO
	for _, f := range favorites {
		result = append(result, FavDTO{
			ID:       f.ID,
			Platform: f.Platform,
			Nickname: f.Nickname,
		})
	}

	c.JSON(http.StatusOK, result)
}

func AddFavorite(c *gin.Context) {
	userID := c.GetUint("user_id")

	var payload struct {
		Platform string `json:"Platform" binding:"required"`
		Nickname string `json:"Nickname" binding:"required,min=1"`
	}

	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Некорректные данные: нужны Platform и Nickname",
		})
		return
	}

	// Убираем пробелы
	payload.Nickname = strings.TrimSpace(payload.Nickname)
	if payload.Nickname == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Никнейм не может быть пустым"})
		return
	}

	fav := models.FavoriteChannel{
		UserID:   userID,
		Platform: payload.Platform,
		Nickname: payload.Nickname,
	}

	if err := db.DB.Create(&fav).Error; err != nil {
		// Дубликат — возвращаем существующий
		var existing models.FavoriteChannel
		//добавил обработку ошибки
		err := db.DB.Where("user_id = ? AND platform = ? AND nickname = ?", userID, payload.Platform, payload.Nickname).
			First(&existing)
		if err == nil {
			c.JSON(http.StatusOK, gin.H{"message": "уже в избранном"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"id":       existing.ID,
			"platform": existing.Platform,
			"nickname": existing.Nickname,
		})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id":       fav.ID,
		"platform": fav.Platform,
		"nickname": fav.Nickname,
	})
}

func RemoveFavorite(c *gin.Context) {
	userID := c.GetUint("user_id")

	var payload struct {
		Platform string `json:"Platform" binding:"required"`
		Nickname string `json:"Nickname" binding:"required"`
	}

	if err := c.ShouldBindJSON(&payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Нужны Platform и Nickname"})
		return
	}

	db.DB.Where("user_id = ? AND platform = ? AND nickname = ?",
		userID, payload.Platform, payload.Nickname).
		Delete(&models.FavoriteChannel{})

	c.Status(http.StatusOK)
}

func ClearListeningHistory(c *gin.Context) {
	userID := c.GetUint("user_id")

	result := db.DB.Where("user_id = ?", userID).Delete(&models.ListeningHistory{})

	if result.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Не удалось очистить историю",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":       "История успешно очищена",
		"deleted_count": result.RowsAffected,
	})
}
