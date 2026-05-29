package web

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed dist/*
var embeddedDist embed.FS

func ServeFrontend(r *gin.Engine, rootDir string) {
	// Try filesystem dist first (development mode)
	devPaths := []string{
		filepath.Join(rootDir, "frontend", "dist"),
		filepath.Join(rootDir, "dist"),
		filepath.Join(rootDir, "..", "frontend", "dist"),
	}

	for _, p := range devPaths {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			r.Static("/assets", filepath.Join(p, "assets"))
			r.NoRoute(func(c *gin.Context) {
				if strings.HasPrefix(c.Request.URL.Path, "/api/") {
					c.JSON(http.StatusNotFound, gin.H{"detail": "接口不存在"})
					return
				}
				c.File(filepath.Join(p, "index.html"))
			})
			return
		}
	}

	// Fallback to embedded dist (production mode)
	subFS, err := fs.Sub(embeddedDist, "dist")
	if err != nil {
		r.NoRoute(func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") {
				c.JSON(http.StatusNotFound, gin.H{"detail": "接口不存在"})
				return
			}
			c.String(http.StatusOK, `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><title>ETL Flow</title></head><body><h1>ETL Flow</h1><p>前端未构建，请运行前端构建命令后重新编译。</p></body></html>`)
		})
		return
	}

	r.StaticFS("/assets", http.FS(subFS))

	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"detail": "接口不存在"})
			return
		}
		data, err := embeddedDist.ReadFile("dist/index.html")
		if err != nil {
			c.String(http.StatusOK, `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><title>ETL Flow</title></head><body><h1>ETL Flow</h1></body></html>`)
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", data)
	})
}
