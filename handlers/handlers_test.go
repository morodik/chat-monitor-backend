package handlers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/morodik/chat-monitor-backend/db"
	"github.com/morodik/chat-monitor-backend/handlers"
	"github.com/morodik/chat-monitor-backend/models"
	"golang.org/x/crypto/bcrypt"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite" // Для тестов используем in-memory SQLite
	"gorm.io/gorm"
)

// Тестовая настройка: используем in-memory SQLite вместо Postgres
func setupTestDB() {
	var err error
	db.DB, err = gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		panic("Не удалось открыть тестовую БД")
	}
	err = db.DB.AutoMigrate(&models.User{})
	if err != nil {
		panic("Не удалось мигрировать тестовую БД")
	}
}

// Очистка после тестов (не обязательно для in-memory, но на всякий случай)
func teardownTestDB() {
	sqlDB, _ := db.DB.DB()
	sqlDB.Close()
}

// Инициализация JWT ключа для тестов (чтобы избежать зависимости от .env)
func init() {
	os.Setenv("JWT_SECRET_KEY", "test-secret-key") // Устанавливаем тестовый ключ
	handlers.Init()                                // Вызываем init из handlers для загрузки ключа
}

func TestRegister(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	router := gin.Default()
	router.POST("/register", handlers.Register)

	tests := []struct {
		name       string
		body       map[string]string
		statusCode int
		response   map[string]string
	}{
		{
			name: "Successful registration",
			body: map[string]string{
				"email":            "test@example.com",
				"password":         "password123",
				"confirm_password": "password123",
			},
			statusCode: http.StatusCreated,
			response:   map[string]string{"message": "Регистрация успешна"},
		},
		{
			name: "Passwords do not match",
			body: map[string]string{
				"email":            "test@example.com",
				"password":         "password123",
				"confirm_password": "wrongpassword",
			},
			statusCode: http.StatusBadRequest,
			response:   map[string]string{"error": "Пароли не совпадают"},
		},
		{
			name: "User already exists",
			body: map[string]string{
				"email":            "existing@example.com",
				"password":         "password123",
				"confirm_password": "password123",
			},
			statusCode: http.StatusBadRequest,
			response:   map[string]string{"error": "Пользователь уже существует"},
		},
		{
			name: "Invalid email",
			body: map[string]string{
				"email":            "invalid",
				"password":         "password123",
				"confirm_password": "password123",
			},
			statusCode: http.StatusBadRequest,
			response:   map[string]string{"error": "Неверный ввод"},
		},
	}

	// Предварительно создаем существующего пользователя для теста на дубликат
	db.DB.Create(&models.User{Email: "existing@example.com", Password: "hashed"})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, _ := json.Marshal(tt.body)
			req, _ := http.NewRequest("POST", "/register", bytes.NewBuffer(jsonBody))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			assert.Equal(t, tt.statusCode, w.Code)

			var resp map[string]string
			json.Unmarshal(w.Body.Bytes(), &resp)
			assert.Equal(t, tt.response, resp)
		})
	}
}

func TestLogin(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	router := gin.Default()
	router.POST("/login", handlers.Login)

	// Создаем тестового пользователя
	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	db.DB.Create(&models.User{Email: "test@example.com", Password: string(hashedPassword)})

	tests := []struct {
		name       string
		body       map[string]string
		statusCode int
		hasToken   bool
		errorMsg   string
	}{
		{
			name: "Successful login",
			body: map[string]string{
				"email":    "test@example.com",
				"password": "password123",
			},
			statusCode: http.StatusOK,
			hasToken:   true,
		},
		{
			name: "Invalid email",
			body: map[string]string{
				"email":    "wrong@example.com",
				"password": "password123",
			},
			statusCode: http.StatusUnauthorized,
			errorMsg:   "Неверные данные",
		},
		{
			name: "Invalid password",
			body: map[string]string{
				"email":    "test@example.com",
				"password": "wrongpassword",
			},
			statusCode: http.StatusUnauthorized,
			errorMsg:   "Неверные данные",
		},
		{
			name: "Invalid input",
			body: map[string]string{
				"email": "invalid",
			},
			statusCode: http.StatusBadRequest,
			errorMsg:   "Неверный ввод",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, _ := json.Marshal(tt.body)
			req, _ := http.NewRequest("POST", "/login", bytes.NewBuffer(jsonBody))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			assert.Equal(t, tt.statusCode, w.Code)

			var resp map[string]interface{}
			json.Unmarshal(w.Body.Bytes(), &resp)

			if tt.hasToken {
				assert.NotEmpty(t, resp["token"])
			} else if tt.errorMsg != "" {
				assert.Equal(t, tt.errorMsg, resp["error"])
			}
		})
	}
}

func TestLogout(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	router := gin.Default()
	router.POST("/logout", handlers.Logout)

	req, _ := http.NewRequest("POST", "/logout", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]string
	json.Unmarshal(w.Body.Bytes(), &resp)
	assert.Equal(t, map[string]string{"message": "Выход выполнен"}, resp)
}

func TestAuthMiddleware(t *testing.T) {
	setupTestDB()
	defer teardownTestDB()

	router := gin.Default()
	router.Use(handlers.AuthMiddleware())
	router.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "Protected"})
	})

	// Создаем тестового пользователя и генерируем валидный токен
	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	user := models.User{ID: 1, Email: "test@example.com", Password: string(hashedPassword)}
	db.DB.Create(&user)

	expiration := time.Now().Add(24 * time.Hour)
	claims := &handlers.Claims{
		UserID: user.ID,
		Email:  user.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiration),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenStr, _ := token.SignedString(handlers.JwtKey) // Используем jwtKey из handlers

	tests := []struct {
		name       string
		header     string
		statusCode int
		response   map[string]string
	}{
		{
			name:       "No token",
			header:     "",
			statusCode: http.StatusUnauthorized,
			response:   map[string]string{"error": "Тaокен не предоставлен"},
		},
		{
			name:       "Invalid token",
			header:     "Bearer invalidtoken",
			statusCode: http.StatusUnauthorized,
			response:   map[string]string{"error": "Неверный токен"},
		},
		{
			name:       "Valid token",
			header:     "Bearer " + tokenStr,
			statusCode: http.StatusOK,
			response:   map[string]string{"message": "Protected"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req, _ := http.NewRequest("GET", "/protected", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			assert.Equal(t, tt.statusCode, w.Code)

			var resp map[string]string
			json.Unmarshal(w.Body.Bytes(), &resp)
			assert.Equal(t, tt.response, resp)
		})
	}
}
