package main

import (
	"log"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"

	"github.com/morodik/chat-monitor-backend/db"
	"github.com/morodik/chat-monitor-backend/handlers"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println(".env не найден")
	}
	handlers.Init()

	r := gin.New()
	r.Use(gin.Logger())
	r.Use(gin.Recovery())
	setupCORS(r)
	r.OPTIONS("/*path", func(c *gin.Context) { c.Status(204) })

	db.Init()

	if err := handlers.InitMinio(); err != nil {
		log.Printf("MinIO недоступен: %v", err)
	}

	// seo маршруты
	r.GET("/sitemap.xml", handlers.Sitemap)
	r.GET("/robots.txt", handlers.RobotsTxt)

	r.POST("/register", handlers.Register)
	r.POST("/login", handlers.Login)
	r.POST("/logout", handlers.Logout)
	r.POST("/refresh", handlers.RefreshToken)

	protected := r.Group("/api")
	protected.Use(handlers.AuthMiddleware())
	{
		protected.GET("/user", handlers.GetUser)
		protected.POST("/start-tracking", handlers.StartTracking)
		protected.GET("/problematic-messages", handlers.GetProblematicMessages)
		protected.POST("/stop-tracking", handlers.StopTracking)

		protected.GET("/listening-history", handlers.GetListeningHistory)
		protected.DELETE("/listening-history", handlers.ClearListeningHistory)

		protected.GET("/favorite-channels", handlers.GetFavorites)
		protected.POST("/favorite-channels", handlers.AddFavorite)
		protected.DELETE("/favorite-channels", handlers.RemoveFavorite)

		protected.POST("/session-report", handlers.SaveSessionReport)
		protected.GET("/session-reports", handlers.GetSessionReports)
		protected.DELETE("/session-reports/:name", handlers.DeleteSessionReport)

		// Twitch API
		protected.GET("/channel-info", handlers.GetChannelInfo)

		admin := protected.Group("/admin")
		admin.Use(handlers.RequireRole("admin"))
		{
			admin.GET("/users", handlers.AdminGetUsers)
			admin.PATCH("/users/:id/role", handlers.AdminSetUserRole)
			admin.DELETE("/users/:id", handlers.AdminDeleteUser)
		}
	}

	log.Println("Сервер запущен на :8080")
	r.Run("0.0.0.0:8080")
}

func setupCORS(r *gin.Engine) {
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"http://localhost:5173", "http://172.20.10.10:5173"},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "Accept", "X-Requested-With"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))
}
