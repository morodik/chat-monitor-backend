// handlers/history_favorites_test.go
package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/morodik/chat-monitor-backend/db"
	"github.com/morodik/chat-monitor-backend/handlers"
	"github.com/morodik/chat-monitor-backend/models"
	"github.com/stretchr/testify/assert"
)

// middleware подставляющий user_id в контекст (без реального JWT)
func mockAuth(userID uint) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set("role", "user")
		c.Next()
	}
}

//Тесты избранных каналов

func TestFavorites(t *testing.T) {
	setupTestDB(t)

	user := models.User{Email: "fav@test.com", Password: "hashed", Role: "user"}
	db.DB.Create(&user)

	r := setupRouter()
	r.Use(mockAuth(user.ID))
	r.GET("/api/favorite-channels", handlers.GetFavorites)
	r.POST("/api/favorite-channels", handlers.AddFavorite)
	r.DELETE("/api/favorite-channels", handlers.RemoveFavorite)

	t.Run("получить пустой список избранного", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/favorite-channels", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp []interface{}
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Empty(t, resp)
	})

	t.Run("добавить канал в избранное", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{
			"Platform": "twitch",
			"Nickname": "teststreamer",
		})
		req := httptest.NewRequest("POST", "/api/favorite-channels", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)

		var resp map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, "twitch", resp["platform"])
		assert.Equal(t, "teststreamer", resp["nickname"])
	})

	t.Run("получить список с одним каналом", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/favorite-channels", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp []interface{}
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Len(t, resp, 1)
	})

	t.Run("добавить дубликат — не создаёт новую запись", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{
			"Platform": "twitch",
			"Nickname": "teststreamer",
		})
		req := httptest.NewRequest("POST", "/api/favorite-channels", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		// Должен вернуть существующий
		assert.Equal(t, http.StatusOK, w.Code)

		// Проверяем что в БД всё ещё одна запись
		var count int64
		db.DB.Model(&models.FavoriteChannel{}).
			Where("user_id = ?", user.ID).Count(&count)
		assert.Equal(t, int64(1), count)
	})

	t.Run("добавить без Platform — ошибка валидации", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{
			"Nickname": "streamer",
		})
		req := httptest.NewRequest("POST", "/api/favorite-channels", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("удалить канал из избранного", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{
			"Platform": "twitch",
			"Nickname": "teststreamer",
		})
		req := httptest.NewRequest("DELETE", "/api/favorite-channels", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		// Проверяем что запись удалена
		var count int64
		db.DB.Model(&models.FavoriteChannel{}).
			Where("user_id = ? AND platform = ? AND nickname = ?",
				user.ID, "twitch", "teststreamer").Count(&count)
		assert.Equal(t, int64(0), count)
	})
}

//Тесты истории прослушиваний

func TestListeningHistory(t *testing.T) {
	setupTestDB(t)

	// Мигрируем нужные таблицы
	db.DB.AutoMigrate(&models.ListeningHistory{})

	user := models.User{Email: "history@test.com", Password: "hashed", Role: "user"}
	db.DB.Create(&user)

	// Создаём тестовые записи истории
	now := time.Now()
	for i := 0; i < 5; i++ {
		ended := now.Add(-time.Duration(i) * time.Hour)
		db.DB.Create(&models.ListeningHistory{
			UserID:    user.ID,
			Platform:  "twitch",
			Nickname:  fmt.Sprintf("channel%d", i),
			StartedAt: now.Add(-time.Duration(i+1) * time.Hour),
			EndedAt:   &ended,
		})
	}

	r := setupRouter()
	r.Use(mockAuth(user.ID))
	r.GET("/api/listening-history", handlers.GetListeningHistory)
	r.DELETE("/api/listening-history", handlers.ClearListeningHistory)

	t.Run("получить историю — возвращает записи пользователя", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/listening-history", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp []interface{}
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Len(t, resp, 5)
	})

	t.Run("история другого пользователя недоступна", func(t *testing.T) {
		// Создаём второго пользователя с историей
		user2 := models.User{Email: "other@test.com", Password: "hashed", Role: "user"}
		db.DB.Create(&user2)
		db.DB.Create(&models.ListeningHistory{
			UserID:    user2.ID,
			Platform:  "youtube",
			Nickname:  "otherchannel",
			StartedAt: now,
		})

		// Запрашиваем от имени user1 — должны видеть только свои 5 записей
		req := httptest.NewRequest("GET", "/api/listening-history", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp []interface{}
		json.Unmarshal(w.Body.Bytes(), &resp)
		// Только 5 записей user1, не 6
		assert.Len(t, resp, 5)
	})

	t.Run("очистить историю", func(t *testing.T) {
		req := httptest.NewRequest("DELETE", "/api/listening-history", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, float64(5), resp["deleted_count"])

		// Проверяем что история пуста
		var count int64
		db.DB.Model(&models.ListeningHistory{}).
			Where("user_id = ?", user.ID).Count(&count)
		assert.Equal(t, int64(0), count)
	})
}

// Тесты GetUser

func TestGetUser(t *testing.T) {
	setupTestDB(t)

	user := models.User{Email: "getuser@test.com", Password: "hashed", Role: "admin"}
	db.DB.Create(&user)

	r := setupRouter()
	r.Use(mockAuth(user.ID))
	r.GET("/api/user", handlers.GetUser)

	t.Run("возвращает данные пользователя с ролью", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/user", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &resp)

		assert.Equal(t, "getuser@test.com", resp["email"])
		assert.Equal(t, "admin", resp["role"])
		assert.NotEmpty(t, resp["id"])
	})
}
