// handlers/session_report.go
// Сохранение отчёта сессии мониторинга в MinIO
package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"os"

	"github.com/gin-gonic/gin"
	"github.com/minio/minio-go/v7"
	"github.com/morodik/chat-monitor-backend/db"
	"github.com/morodik/chat-monitor-backend/models"
	"github.com/morodik/chat-monitor-backend/services"

	minioLib "github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var minioClient *minioLib.Client
var reportBucket = "session-reports"

func InitMinio() error {
	endpoint := os.Getenv("MINIO_ENDPOINT")
	accessKey := os.Getenv("MINIO_ACCESS_KEY")
	secretKey := os.Getenv("MINIO_SECRET_KEY")

	var err error
	minioClient, err = minioLib.New(endpoint, &minioLib.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: false,
	})
	if err != nil {
		return fmt.Errorf("ошибка подключения к MinIO: %w", err)
	}

	ctx := context.Background()
	exists, err := minioClient.BucketExists(ctx, reportBucket)
	if err != nil {
		return fmt.Errorf("ошибка проверки bucket: %w", err)
	}
	if !exists {
		if err := minioClient.MakeBucket(ctx, reportBucket, minioLib.MakeBucketOptions{}); err != nil {
			return fmt.Errorf("ошибка создания bucket: %w", err)
		}
	}

	return nil
}

type SessionReport struct {
	UserID              uint             `json:"user_id"`
	Platform            string           `json:"platform"`
	Channel             string           `json:"channel"`
	StartedAt           time.Time        `json:"started_at"`
	EndedAt             time.Time        `json:"ended_at"`
	DurationMinutes     int              `json:"duration_minutes"`
	TotalMessages       int              `json:"total_messages"`
	ProblematicCount    int              `json:"problematic_count"`
	ProblematicMessages []ProblematicMsg `json:"problematic_messages"`
	GeneratedAt         time.Time        `json:"generated_at"`
}

type ProblematicMsg struct {
	Text     string `json:"text"`
	Username string `json:"username"`
}

// POST /api/session-report сохранить отчёт текущей/последней сессии в MinIO
func SaveSessionReport(c *gin.Context) {
	userID := c.GetUint("user_id")

	// Получаем последнюю сессию пользователя
	var session models.ListeningHistory
	if err := db.DB.Where("user_id = ?", userID).
		Order("started_at DESC").
		First(&session).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Сессия не найдена"})
		return
	}

	// Получаем проблемные сообщения из текущей сессии
	rawMessages := services.GetChatService().GetProblematicMessages()
	msgs := make([]ProblematicMsg, 0, len(rawMessages))
	for _, m := range rawMessages {
		msgs = append(msgs, ProblematicMsg{
			Text:     m.Text,
			Username: m.Username,
		})
	}

	// Считаем длительность
	endedAt := time.Now()
	if session.EndedAt != nil {
		endedAt = *session.EndedAt
	}
	duration := int(endedAt.Sub(session.StartedAt).Minutes())

	// Формируем отчёт
	report := SessionReport{
		UserID:              userID,
		Platform:            session.Platform,
		Channel:             session.Nickname,
		StartedAt:           session.StartedAt,
		EndedAt:             endedAt,
		DurationMinutes:     duration,
		ProblematicCount:    len(msgs),
		ProblematicMessages: msgs,
		GeneratedAt:         time.Now(),
	}

	// Сериализуем в JSON
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка создания отчёта"})
		return
	}

	// Имя файла: reports/user_1_twitch_channel_20240101_120000.json
	objectName := fmt.Sprintf(
		"user_%d_%s_%s_%s.json",
		userID,
		session.Platform,
		session.Nickname,
		time.Now().Format("20060102_150405"),
	)

	// Загружаем в MinIO
	ctx := context.Background()
	reader := bytes.NewReader(data)
	_, err = minioClient.PutObject(
		ctx, reportBucket, objectName, reader, int64(len(data)),
		minioLib.PutObjectOptions{ContentType: "application/json"},
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка сохранения отчёта"})
		return
	}

	// Генерируем pre-signed URL (действует 24 часа)
	url, err := minioClient.PresignedGetObject(
		ctx, reportBucket, objectName, 24*time.Hour, nil,
	)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка генерации ссылки"})
		return
	}

	// Сохраняем ключ отчёта в сессию
	db.DB.Model(&session).Update("report_key", objectName)

	c.JSON(http.StatusOK, gin.H{
		"message":     "Отчёт сохранён",
		"report_url":  url.String(),
		"object_name": objectName,
		"report":      report,
	})
}

// GET /api/session-reports — список отчётов пользователя
func GetSessionReports(c *gin.Context) {
	userID := c.GetUint("user_id")

	ctx := context.Background()
	prefix := fmt.Sprintf("user_%d_", userID)

	// Перечисляем объекты с префиксом пользователя
	objects := minioClient.ListObjects(ctx, reportBucket, minio.ListObjectsOptions{
		Prefix:    prefix,
		Recursive: true,
	})

	type ReportInfo struct {
		Name         string    `json:"name"`
		Size         int64     `json:"size"`
		LastModified time.Time `json:"last_modified"`
		URL          string    `json:"url"`
	}

	result := []ReportInfo{}
	for obj := range objects {
		if obj.Err != nil {
			continue
		}

		// Генерируем ссылку для каждого файла
		url, err := minioClient.PresignedGetObject(
			ctx, reportBucket, obj.Key, 24*time.Hour, nil,
		)
		if err != nil {
			continue
		}

		result = append(result, ReportInfo{
			Name:         obj.Key,
			Size:         obj.Size,
			LastModified: obj.LastModified,
			URL:          url.String(),
		})
	}

	c.JSON(http.StatusOK, result)
}

// DELETE /api/session-reports/:name — удалить конкретный отчёт
func DeleteSessionReport(c *gin.Context) {
	userID := c.GetUint("user_id")
	name := c.Param("name")

	// Проверяем что файл принадлежит пользователю
	expectedPrefix := fmt.Sprintf("user_%d_", userID)
	if len(name) < len(expectedPrefix) || name[:len(expectedPrefix)] != expectedPrefix {
		c.JSON(http.StatusForbidden, gin.H{"error": "Нет доступа к этому файлу"})
		return
	}

	ctx := context.Background()
	if err := minioClient.RemoveObject(ctx, reportBucket, name, minioLib.RemoveObjectOptions{}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Ошибка удаления"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Отчёт удалён"})
}
