package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"etl-flow/internal/app"
	"etl-flow/internal/config"
	"etl-flow/internal/license"
	"etl-flow/internal/web"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

func main() {
	exePath, _ := os.Executable()
	rootDir := filepath.Dir(exePath)

	cfg := config.DefaultConfig()
	if err := config.LoadFromFile(filepath.Join(rootDir, "config", "config.json"), cfg); err != nil {
	}

	logFile, _ := os.OpenFile(filepath.Join(rootDir, "data", "logs", "app.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if logFile != nil {
		defer logFile.Close()
	}

	var writers []io.Writer
	writers = append(writers, zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: "2006-01-02 15:04:05"})
	if logFile != nil {
		writers = append(writers, logFile)
	}
	multi := zerolog.MultiLevelWriter(writers...)
	log := zerolog.New(multi).With().Timestamp().Logger()

	licenseDir := filepath.Join(os.Getenv("ProgramData"), "ETLFlow")
	os.MkdirAll(licenseDir, 0755)

	ls := license.NewStore(licenseDir)
	lic, licErr := ls.Load()

	ginMode := gin.ReleaseMode
	if cfg.Debug {
		ginMode = gin.DebugMode
	}
	gin.SetMode(ginMode)

	r := gin.New()
	r.Use(gin.Recovery())

	r.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type,Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	r.Use(func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.Next()
			return
		}
		start := time.Now()
		c.Next()
		duration := time.Since(start)
		event := log.Info()
		if c.Writer.Status() >= 500 {
			event = log.Error()
		} else if c.Writer.Status() >= 400 {
			event = log.Warn()
		}
		event.
			Str("method", c.Request.Method).
			Str("path", c.Request.URL.Path).
			Str("query", c.Request.URL.RawQuery).
			Int("status", c.Writer.Status()).
			Int("bytes", c.Writer.Size()).
			Int64("duration_ms", duration.Milliseconds()).
			Str("client_ip", c.ClientIP()).
			Str("errors", c.Errors.String()).
			Msg("api_request")
	})

	app.RegisterRoutes(r, cfg, ls, lic, licErr, log, rootDir)

	addr := fmt.Sprintf("127.0.0.1:%d", cfg.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		var opErr *net.OpError
		if errors.As(err, &opErr) && opErr.Err != nil {
			log.Fatal().Err(err).Str("addr", addr).Msg("端口被占用，请确保没有其他实例在运行")
		}
		log.Fatal().Err(err).Msg("无法监听端口")
	}

	web.ServeFrontend(r, rootDir)

	go startSidecar(log, rootDir)

	log.Info().Str("addr", addr).Msg("ETL Flow 服务启动")

	srv := &http.Server{
		Handler: r,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal().Err(err).Msg("服务异常退出")
		}
	}()

	<-quit
	log.Info().Msg("正在关闭服务...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Error().Err(err).Msg("关闭服务超时")
	}

	log.Info().Msg("服务已关闭")
}

func startSidecar(log zerolog.Logger, rootDir string) {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/sidecar/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	mux.HandleFunc("/api/sidecar/restart", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "application/json")
		startBat := filepath.Join(rootDir, "..", "start.bat")
		cmd := exec.Command("cmd", "/c", startBat)
		cmd.Start()
		json.NewEncoder(w).Encode(map[string]string{"status": "restarting"})
		go func() {
			time.Sleep(2 * time.Second)
			os.Exit(0)
		}()
	})

	mux.HandleFunc("/api/sidecar/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "OPTIONS" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.WriteHeader(204)
			return
		}
	})

	sidecarAddr := "127.0.0.1:15979"
	listener, err := net.Listen("tcp", sidecarAddr)
	if err != nil {
		log.Warn().Err(err).Str("addr", sidecarAddr).Msg("sidecar 端口被占用")
		return
	}
	log.Info().Str("addr", sidecarAddr).Msg("sidecar 已启动")
	http.Serve(listener, mux)
}
