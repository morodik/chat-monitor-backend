package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/morodik/chat-monitor-backend/db"
	"github.com/morodik/chat-monitor-backend/handlers"
	"github.com/morodik/chat-monitor-backend/models"
	"github.com/stretchr/testify/assert"
)

func mockAdminAuth(adminID uint) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("user_id", adminID)
		c.Set("role", "admin")
		c.Next()
	}
}

func TestAdminGetUsers(t *testing.T) {
	setupTestDB(t)

	admin := models.User{Email: "admin@test.com", Password: "hashed", Role: "admin"}
	db.DB.Create(&admin)
	db.DB.Create(&models.User{Email: "user1@test.com", Password: "hashed", Role: "user"})
	db.DB.Create(&models.User{Email: "user2@test.com", Password: "hashed", Role: "moderator"})

	r := setupRouter()
	r.Use(mockAdminAuth(admin.ID))
	r.GET("/api/admin/users", handlers.AdminGetUsers)

	t.Run("получить список всех пользователей", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/admin/users", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp []map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.GreaterOrEqual(t, len(resp), 3)

		// Проверяем структуру ответа
		assert.Contains(t, resp[0], "id")
		assert.Contains(t, resp[0], "email")
		assert.Contains(t, resp[0], "role")
	})
}

func TestAdminSetUserRole(t *testing.T) {
	setupTestDB(t)

	admin := models.User{Email: "admin2@test.com", Password: "hashed", Role: "admin"}
	db.DB.Create(&admin)
	target := models.User{Email: "target@test.com", Password: "hashed", Role: "user"}
	db.DB.Create(&target)

	r := setupRouter()
	r.Use(mockAdminAuth(admin.ID))
	r.PATCH("/api/admin/users/:id/role", handlers.AdminSetUserRole)

	t.Run("успешная смена роли", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"role": "moderator"})
		req := httptest.NewRequest(
			"PATCH",
			fmt.Sprintf("/api/admin/users/%d/role", target.ID),
			bytes.NewBuffer(body),
		)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		// Проверяем что роль изменилась в БД
		var updated models.User
		db.DB.First(&updated, target.ID)
		assert.Equal(t, "moderator", updated.Role)
	})

	t.Run("недопустимая роль — ошибка", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"role": "superadmin"})
		req := httptest.NewRequest(
			"PATCH",
			fmt.Sprintf("/api/admin/users/%d/role", target.ID),
			bytes.NewBuffer(body),
		)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("нельзя изменить собственную роль", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"role": "user"})
		req := httptest.NewRequest(
			"PATCH",
			fmt.Sprintf("/api/admin/users/%d/role", admin.ID), // сам себе
			bytes.NewBuffer(body),
		)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("несуществующий пользователь — 404", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"role": "user"})
		req := httptest.NewRequest(
			"PATCH",
			"/api/admin/users/99999/role",
			bytes.NewBuffer(body),
		)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

func TestAdminDeleteUser(t *testing.T) {
	setupTestDB(t)

	admin := models.User{Email: "admin3@test.com", Password: "hashed", Role: "admin"}
	db.DB.Create(&admin)
	toDelete := models.User{Email: "delete_me@test.com", Password: "hashed", Role: "user"}
	db.DB.Create(&toDelete)

	r := setupRouter()
	r.Use(mockAdminAuth(admin.ID))
	r.DELETE("/api/admin/users/:id", handlers.AdminDeleteUser)

	t.Run("нельзя удалить самого себя", func(t *testing.T) {
		req := httptest.NewRequest(
			"DELETE",
			fmt.Sprintf("/api/admin/users/%d", admin.ID),
			nil,
		)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("успешное удаление пользователя", func(t *testing.T) {
		req := httptest.NewRequest(
			"DELETE",
			fmt.Sprintf("/api/admin/users/%d", toDelete.ID),
			nil,
		)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)

		// Проверяем что пользователь удалён
		var count int64
		db.DB.Model(&models.User{}).Where("id = ?", toDelete.ID).Count(&count)
		assert.Equal(t, int64(0), count)
	})
}
