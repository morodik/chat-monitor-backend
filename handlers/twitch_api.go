// handlers/twitch_api.go
// Интеграция с Twitch API — получение информации о канале
package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// ─── Структуры ответа Twitch API ────────────────────────────────────────────

type TwitchTokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

type TwitchStream struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	UserLogin    string    `json:"user_login"`
	UserName     string    `json:"user_name"`
	GameName     string    `json:"game_name"`
	Title        string    `json:"title"`
	ViewerCount  int       `json:"viewer_count"`
	StartedAt    time.Time `json:"started_at"`
	ThumbnailURL string    `json:"thumbnail_url"`
}

type TwitchUser struct {
	ID              string `json:"id"`
	Login           string `json:"login"`
	DisplayName     string `json:"display_name"`
	ProfileImageURL string `json:"profile_image_url"`
	Description     string `json:"description"`
	ViewCount       int    `json:"view_count"`
}

// Ответ нашего API клиенту
type ChannelInfo struct {
	Login           string  `json:"login"`
	DisplayName     string  `json:"display_name"`
	ProfileImageURL string  `json:"profile_image_url"`
	Description     string  `json:"description"`
	IsLive          bool    `json:"is_live"`
	ViewerCount     *int    `json:"viewer_count,omitempty"`
	StreamTitle     *string `json:"stream_title,omitempty"`
	GameName        *string `json:"game_name,omitempty"`
	ThumbnailURL    *string `json:"thumbnail_url,omitempty"`
	StartedAt       *string `json:"started_at,omitempty"`
}

// Кэш токена

type tokenCache struct {
	mu        sync.Mutex
	token     string
	expiresAt time.Time
}

var twitchToken = &tokenCache{}

func getTwitchToken() (string, error) {
	twitchToken.mu.Lock()
	defer twitchToken.mu.Unlock()

	if twitchToken.token != "" && time.Now().Before(twitchToken.expiresAt) {
		return twitchToken.token, nil
	}

	clientID := os.Getenv("TWITCH_CLIENT_ID")
	clientSecret := os.Getenv("TWITCH_CLIENT_SECRET")

	if clientID == "" || clientSecret == "" {
		return "", fmt.Errorf("TWITCH_CLIENT_ID или TWITCH_CLIENT_SECRET не заданы")
	}

	url := fmt.Sprintf(
		"https://id.twitch.tv/oauth2/token?client_id=%s&client_secret=%s&grant_type=client_credentials",
		clientID, clientSecret,
	)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(url, "application/json", nil)
	if err != nil {
		return "", fmt.Errorf("ошибка получения токена Twitch: %w", err)
	}
	defer resp.Body.Close()

	var tokenResp TwitchTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", fmt.Errorf("ошибка парсинга токена: %w", err)
	}

	twitchToken.token = tokenResp.AccessToken
	twitchToken.expiresAt = time.Now().Add(time.Duration(tokenResp.ExpiresIn-60) * time.Second)

	log.Printf("Twitch token получен, действует до: %v", twitchToken.expiresAt)
	return twitchToken.token, nil
}

// GET /api/channel-info?login=nickname

func GetChannelInfo(c *gin.Context) {
	login := c.Query("login")
	if login == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Параметр login обязателен"})
		return
	}

	clientID := os.Getenv("TWITCH_CLIENT_ID")

	token, err := getTwitchToken()
	if err != nil {
		log.Printf("Ошибка Twitch token: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Twitch API недоступен",
			"code":  "TWITCH_UNAVAILABLE",
		})
		return
	}

	httpClient := &http.Client{Timeout: 5 * time.Second}

	// получение данных пользователя
	userReq, _ := http.NewRequest("GET",
		fmt.Sprintf("https://api.twitch.tv/helix/users?login=%s", login), nil)
	userReq.Header.Set("Client-Id", clientID)
	userReq.Header.Set("Authorization", "Bearer "+token)

	userResp, err := httpClient.Do(userReq)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Ошибка запроса к Twitch"})
		return
	}
	defer userResp.Body.Close()

	body, _ := io.ReadAll(userResp.Body)

	var usersData struct {
		Data []TwitchUser `json:"data"`
	}
	if err := json.Unmarshal(body, &usersData); err != nil || len(usersData.Data) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Канал не найден"})
		return
	}

	user := usersData.Data[0]
	result := ChannelInfo{
		Login:           user.Login,
		DisplayName:     user.DisplayName,
		ProfileImageURL: user.ProfileImageURL,
		Description:     user.Description,
		IsLive:          false,
	}

	//проверка онлайна
	streamReq, _ := http.NewRequest("GET",
		fmt.Sprintf("https://api.twitch.tv/helix/streams?user_login=%s", login), nil)
	streamReq.Header.Set("Client-Id", clientID)
	streamReq.Header.Set("Authorization", "Bearer "+token)

	streamResp, err := httpClient.Do(streamReq)
	if err == nil {
		defer streamResp.Body.Close()

		var streamsData struct {
			Data []TwitchStream `json:"data"`
		}
		streamBody, _ := io.ReadAll(streamResp.Body)
		if err := json.Unmarshal(streamBody, &streamsData); err == nil && len(streamsData.Data) > 0 {
			stream := streamsData.Data[0]
			result.IsLive = true
			result.ViewerCount = &stream.ViewerCount
			result.StreamTitle = &stream.Title
			result.GameName = &stream.GameName

			thumbURL := fmt.Sprintf(
				"%s",
				replaceSize(stream.ThumbnailURL, "320x180"),
			)
			result.ThumbnailURL = &thumbURL

			startedStr := stream.StartedAt.Format(time.RFC3339)
			result.StartedAt = &startedStr
		}
	}

	c.JSON(http.StatusOK, result)
}

func replaceSize(url string, size string) string {
	result := ""
	i := 0
	for i < len(url) {
		if url[i] == '{' {
			j := i
			for j < len(url) && url[j] != '}' {
				j++
			}
			result += size
			i = j + 1
		} else {
			result += string(url[i])
			i++
		}
	}
	if result == "" {
		return url
	}
	return result
}
