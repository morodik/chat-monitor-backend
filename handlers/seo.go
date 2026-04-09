// handlers/seo.go
// Генерация sitemap.xml и robots.txt на бэкенде
package handlers

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// GET /sitemap.xml
func Sitemap(c *gin.Context) {
	baseURL := "https://streammonitor.app"
	now := time.Now().Format("2006-01-02")

	pages := []struct {
		URL      string
		Priority string
		Freq     string
	}{
		{"/", "1.0", "weekly"},
		{"/login", "0.8", "monthly"},
		{"/register", "0.8", "monthly"},
	}

	xml := `<?xml version="1.0" encoding="UTF-8"?>` + "\n"
	xml += `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n"

	for _, page := range pages {
		xml += fmt.Sprintf(`  <url>
    <loc>%s%s</loc>
    <lastmod>%s</lastmod>
    <changefreq>%s</changefreq>
    <priority>%s</priority>
  </url>`+"\n", baseURL, page.URL, now, page.Freq, page.Priority)
	}

	xml += `</urlset>`

	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.String(http.StatusOK, xml)
}

// GET /robots.txt
func RobotsTxt(c *gin.Context) {
	robots := `User-agent: *
Allow: /
Allow: /login
Allow: /register

#закрытые страницы не индекс
Disallow: /profile
Disallow: /dashboard
Disallow: /platform-select
Disallow: /admin
Disallow: /favorites
Disallow: /twitch
Disallow: /forbidden
Disallow: /api/

Sitemap: https://streammonitor.app/sitemap.xml`

	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.String(http.StatusOK, robots)
}
