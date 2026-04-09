package handlers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
	"github.com/morodik/chat-monitor-backend/db"
	"github.com/morodik/chat-monitor-backend/handlers"
	"github.com/morodik/chat-monitor-backend/models"
	"github.com/stretchr/testify/assert"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

//тестовая бд

func setupTestDB(t *testing.T) {
	var err error
	db.DB, err = gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal("Не удалось открыть тестовую БД:", err)
	}
	err = db.DB.AutoMigrate(&models.User{},
		&models.RefreshToken{},
		&models.FavoriteChannel{})
	if err != nil {
		t.Fatal("Ошибка миграции:", err)
	}
}

// func init() {
// 	os.Setenv("JWT_SECRET_KEY", "test-secret-key-for-testing")
// 	handlers.Init()
// }

func setupJWT() {
	os.Setenv("JWT_SECRET_KEY", "test-secret-key-for-testing")
	handlers.Init()
}

func setupRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	return r
}

func TestRegister(t *testing.T) {
	setupJWT()
	setupTestDB(t)
	r := setupRouter()
	r.POST("/register", handlers.Register)

	tests := []struct {
		name       string
		body       map[string]string
		wantStatus int
		wantMsg    string
	}{
		{
			name: "успешная регистрация",
			body: map[string]string{
				"email":            "new@test.com",
				"password":         "password123",
				"confirm_password": "password123",
			},
			wantStatus: http.StatusCreated,
			wantMsg:    "Регистрация успешна",
		},
		{
			name: "пароли не совпадают",
			body: map[string]string{
				"email":            "test@test.com",
				"password":         "password123",
				"confirm_password": "different",
			},
			wantStatus: http.StatusBadRequest,
			wantMsg:    "Пароли не совпадают",
		},
		{
			name: "некорректный email",
			body: map[string]string{
				"email":            "not-an-email",
				"password":         "password123",
				"confirm_password": "password123",
			},
			wantStatus: http.StatusBadRequest,
		},
	}

	db.DB.Create(&models.User{
		Email:    "existing@test.com",
		Password: "hashed",
		Role:     "user",
	})

	tests = append(tests, struct {
		name       string
		body       map[string]string
		wantStatus int
		wantMsg    string
	}{
		name: "пользователь уже существует",
		body: map[string]string{
			"email":            "existing@test.com",
			"password":         "password123",
			"confirm_password": "password123",
		},
		wantStatus: http.StatusBadRequest,
		wantMsg:    "Пользователь уже существует",
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.body)
			req := httptest.NewRequest("POST", "/register", bytes.NewBuffer(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			r.ServeHTTP(w, req)

			assert.Equal(t, tt.wantStatus, w.Code)

			if tt.wantMsg != "" {
				var resp map[string]string
				json.Unmarshal(w.Body.Bytes(), &resp)
				found := resp["message"] == tt.wantMsg || resp["error"] == tt.wantMsg
				assert.True(t, found, "ожидали '%s', получили: %v", tt.wantMsg, resp)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	setupJWT()
	setupTestDB(t)
	r := setupRouter()
	r.POST("/login", handlers.Login)

	// Создаём пользователя
	hashed, _ := bcrypt.GenerateFromPassword([]byte("correctpassword"), bcrypt.DefaultCost)
	db.DB.Create(&models.User{
		Email:    "user@test.com",
		Password: string(hashed),
		Role:     "user",
	})

	tests := []struct {
		name       string
		body       map[string]string
		wantStatus int
		hasTokens  bool
	}{
		{
			name:       "успешный вход",
			body:       map[string]string{"email": "user@test.com", "password": "correctpassword"},
			wantStatus: http.StatusOK,
			hasTokens:  true,
		},
		{
			name:       "неверный пароль",
			body:       map[string]string{"email": "user@test.com", "password": "wrongpassword"},
			wantStatus: http.StatusUnauthorized,
			hasTokens:  false,
		},
		{
			name:       "пользователь не существует",
			body:       map[string]string{"email": "nobody@test.com", "password": "password"},
			wantStatus: http.StatusUnauthorized,
			hasTokens:  false,
		},
		{
			name:       "пустые данные",
			body:       map[string]string{"email": "", "password": ""},
			wantStatus: http.StatusBadRequest,
			hasTokens:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(tt.body)
			req := httptest.NewRequest("POST", "/login", bytes.NewBuffer(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			r.ServeHTTP(w, req)

			assert.Equal(t, tt.wantStatus, w.Code)

			var resp map[string]interface{}
			json.Unmarshal(w.Body.Bytes(), &resp)

			if tt.hasTokens {
				assert.NotEmpty(t, resp["access_token"], "access_token должен быть в ответе")
				assert.NotEmpty(t, resp["refresh_token"], "refresh_token должен быть в ответе")
				assert.Equal(t, float64(900), resp["expires_in"], "expires_in должен быть 900")
			} else {
				assert.Empty(t, resp["access_token"])
			}
		})
	}
}

func TestAuthMiddleware(t *testing.T) {
	setupJWT()
	setupTestDB(t)
	r := setupRouter()
	r.Use(handlers.AuthMiddleware())
	r.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "ok"})
	})

	// Генерируем валидный токен
	validToken := generateTestToken(t, 1, "test@test.com", "user", time.Hour)
	expiredToken := generateTestToken(t, 1, "test@test.com", "user", -time.Hour)

	tests := []struct {
		name       string
		authHeader string
		wantStatus int
		wantCode   string
	}{
		{
			name:       "без токена",
			authHeader: "",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "невалидный токен",
			authHeader: "Bearer invalidtoken123",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "истёкший токен",
			authHeader: "Bearer " + expiredToken,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "TOKEN_EXPIRED",
		},
		{
			name:       "валидный токен",
			authHeader: "Bearer " + validToken,
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/protected", nil)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}
			w := httptest.NewRecorder()

			r.ServeHTTP(w, req)

			assert.Equal(t, tt.wantStatus, w.Code)

			if tt.wantCode != "" {
				var resp map[string]string
				json.Unmarshal(w.Body.Bytes(), &resp)
				assert.Equal(t, tt.wantCode, resp["code"])
			}
		})
	}
}

func TestRequireRole(t *testing.T) {
	setupJWT()
	r := setupRouter()

	adminToken := generateTestToken(t, 1, "admin@test.com", "admin", time.Hour)
	userToken := generateTestToken(t, 2, "user@test.com", "user", time.Hour)

	r.GET("/admin-only",
		handlers.AuthMiddleware(),
		handlers.RequireRole("admin"),
		func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"message": "admin access"})
		},
	)

	tests := []struct {
		name       string
		token      string
		wantStatus int
	}{
		{"admin может зайти", adminToken, http.StatusOK},
		{"user не может зайти", userToken, http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/admin-only", nil)
			req.Header.Set("Authorization", "Bearer "+tt.token)
			w := httptest.NewRecorder()

			r.ServeHTTP(w, req)
			assert.Equal(t, tt.wantStatus, w.Code)
		})
	}
}

func TestRefreshToken(t *testing.T) {
	setupJWT()
	setupTestDB(t)
	r := setupRouter()
	r.POST("/refresh", handlers.RefreshToken)

	user := models.User{Email: "refresh@test.com", Password: "hashed", Role: "user"}
	db.DB.Create(&user)

	validRT := models.RefreshToken{
		UserID:    user.ID,
		Token:     "valid-refresh-token-12345",
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
		Revoked:   false,
	}
	db.DB.Create(&validRT)

	revokedRT := models.RefreshToken{
		UserID:    user.ID,
		Token:     "revoked-refresh-token-12345",
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
		Revoked:   true,
	}
	db.DB.Create(&revokedRT)

	tests := []struct {
		name         string
		refreshToken string
		wantStatus   int
		hasNewTokens bool
	}{
		{
			name:         "валидный refresh токен",
			refreshToken: "valid-refresh-token-12345",
			wantStatus:   http.StatusOK,
			hasNewTokens: true,
		},
		{
			name:         "отозванный refresh токен",
			refreshToken: "revoked-refresh-token-12345",
			wantStatus:   http.StatusUnauthorized,
			hasNewTokens: false,
		},
		{
			name:         "несуществующий refresh токен",
			refreshToken: "does-not-exist",
			wantStatus:   http.StatusUnauthorized,
			hasNewTokens: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]string{
				"refresh_token": tt.refreshToken,
			})
			req := httptest.NewRequest("POST", "/refresh", bytes.NewBuffer(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			r.ServeHTTP(w, req)

			assert.Equal(t, tt.wantStatus, w.Code)

			var resp map[string]interface{}
			json.Unmarshal(w.Body.Bytes(), &resp)

			if tt.hasNewTokens {
				assert.NotEmpty(t, resp["access_token"])
				assert.NotEmpty(t, resp["refresh_token"])
			}
		})
	}
}

func generateTestToken(t *testing.T, userID uint, email, role string, duration time.Duration) string {
	setupJWT()
	t.Helper()
	claims := &handlers.Claims{
		UserID: userID,
		Email:  email,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(duration)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenStr, err := token.SignedString([]byte("test-secret-key-for-testing"))
	if err != nil {
		t.Fatal("Ошибка генерации токена:", err)
	}
	return tokenStr
}
