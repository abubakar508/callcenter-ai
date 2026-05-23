package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"time"

	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/config"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/middleware"
	"github.com/gin-gonic/gin"
)

var cfg *config.Config

func main() {
	cfg = config.Load()
	slog := slog.With("service", "api-gateway")

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":    "healthy",
			"service":   "api-gateway",
			"timestamp": time.Now().Format(time.RFC3339),
		})
	})

	r.GET("/metrics", gin.WrapH(prometheusHandler()))

	// Create reverse proxies
	authProxy := createReverseProxy(getEnv("AUTH_SERVICE_URL", "http://auth-service:8081"))
	callProxy := createReverseProxy(getEnv("CALL_SERVICE_URL", "http://call-service:8082"))
	analyticsProxy := createReverseProxy(getEnv("ANALYTICS_SERVICE_URL", "http://analytics-service:8084"))
	aiProxy := createReverseProxy(getEnv("AI_SERVICE_URL", "http://ai-service:8085"))
	recordingProxy := createReverseProxy(getEnv("RECORDING_SERVICE_URL", "http://recording-service:8086"))
	notificationProxy := createReverseProxy(getEnv("NOTIFICATION_SERVICE_URL", "http://notification-service:8087"))
	tenantProxy := createReverseProxy(getEnv("TENANT_SERVICE_URL", "http://tenant-service:8088"))

	// Public routes — no auth
	r.POST("/api/v1/auth/login", proxyHandler(authProxy))
	r.POST("/api/v1/auth/refresh", proxyHandler(authProxy))
	r.POST("/api/v1/auth/logout", proxyHandler(authProxy))

	// Protected routes
	api := r.Group("/api/v1")
	api.Use(middleware.AuthRequired(cfg.JWT.Secret))
	{
		api.GET("/auth/me", proxyHandler(authProxy))

		// Calls
		api.GET("/calls", proxyHandler(callProxy))
		api.GET("/calls/active", proxyHandler(callProxy))
		api.GET("/calls/:id", proxyHandler(callProxy))
		api.POST("/calls/dial", proxyHandler(callProxy))
		api.POST("/calls/:id/end", proxyHandler(callProxy))
		api.POST("/calls/:id/hold", proxyHandler(callProxy))
		api.POST("/calls/:id/unhold", proxyHandler(callProxy))
		api.POST("/calls/:id/transfer", proxyHandler(callProxy))
		api.POST("/calls/:id/tags", proxyHandler(callProxy))
		api.POST("/calls/:id/notes", proxyHandler(callProxy))

		// Agents
		api.GET("/agents", proxyHandler(callProxy))
		api.GET("/agents/:id", proxyHandler(callProxy))
		api.PUT("/agents/:id/status", proxyHandler(callProxy))
		api.GET("/agents/:id/performance", proxyHandler(callProxy))

		// Analytics
		api.GET("/analytics/dashboard", proxyHandler(analyticsProxy))
		api.GET("/analytics/team", proxyHandler(analyticsProxy))
		api.GET("/analytics/agent/:id", proxyHandler(analyticsProxy))
		api.GET("/analytics/qos", proxyHandler(analyticsProxy))
		api.GET("/analytics/calls/timeline", proxyHandler(analyticsProxy))
		api.GET("/analytics/sentiment", proxyHandler(analyticsProxy))
		api.GET("/analytics/escalations", proxyHandler(analyticsProxy))

		// AI
		api.POST("/ai/process/:call_id", proxyHandler(aiProxy))
		api.POST("/ai/transcribe/:call_id", proxyHandler(aiProxy))
		api.POST("/ai/summarize/:call_id", proxyHandler(aiProxy))
		api.GET("/ai/summary/:call_id", proxyHandler(aiProxy))
		api.GET("/ai/sentiment/:call_id", proxyHandler(aiProxy))
		api.GET("/ai/insights/:call_id", proxyHandler(aiProxy))
		api.GET("/ai/transcript/:call_id", proxyHandler(aiProxy))

		// Recordings
		api.GET("/recordings", proxyHandler(recordingProxy))
		api.GET("/recordings/:id", proxyHandler(recordingProxy))
		api.GET("/recordings/:id/play", proxyHandler(recordingProxy))
		api.DELETE("/recordings/:id", proxyHandler(recordingProxy))
		api.GET("/recordings/search", proxyHandler(recordingProxy))

		// Notifications
		api.GET("/notifications", proxyHandler(notificationProxy))
		api.PUT("/notifications/:id/read", proxyHandler(notificationProxy))
		api.PUT("/notifications/read-all", proxyHandler(notificationProxy))
		api.GET("/notifications/unread-count", proxyHandler(notificationProxy))

		// Escalations
		api.GET("/escalations", proxyHandler(notificationProxy))
		api.PUT("/escalations/:id/resolve", proxyHandler(notificationProxy))

		// Tenants
		api.GET("/tenants", proxyHandler(tenantProxy))
		api.GET("/tenants/:id", proxyHandler(tenantProxy))
		api.PUT("/tenants/:id", proxyHandler(tenantProxy))

		// Users
		api.GET("/users", proxyHandler(tenantProxy))
		api.GET("/users/:id", proxyHandler(tenantProxy))
		api.POST("/users", proxyHandler(tenantProxy))
		api.PUT("/users/:id", proxyHandler(tenantProxy))
		api.DELETE("/users/:id", proxyHandler(tenantProxy))

		// Roles
		api.GET("/roles", proxyHandler(tenantProxy))
		api.POST("/roles", proxyHandler(tenantProxy))
		api.PUT("/roles/:id", proxyHandler(tenantProxy))

		// Webhooks
		api.GET("/webhooks", proxyHandler(tenantProxy))
		api.POST("/webhooks", proxyHandler(tenantProxy))
		api.DELETE("/webhooks/:id", proxyHandler(tenantProxy))
		api.POST("/webhooks/:id/test", proxyHandler(tenantProxy))
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	slog.Info("API Gateway starting", "addr", addr)
	if err := r.Run(addr); err != nil {
		slog.Error("Failed to start", "error", err)
		os.Exit(1)
	}
}

func createReverseProxy(target string) *httputil.ReverseProxy {
	targetURL, err := url.Parse(target)
	if err != nil {
		slog := slog.With("service", "api-gateway")
		slog.Error("Invalid proxy target", "target", target, "error", err)
		os.Exit(1)
	}
	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	origDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		origDirector(req)
		req.Header.Set("X-Forwarded-Host", req.Host)
		req.Header.Set("X-Forwarded-Proto", "http")
	}
	return proxy
}

// proxyHandler returns a gin.HandlerFunc that proxies the request.
func proxyHandler(proxy *httputil.ReverseProxy) gin.HandlerFunc {
	return func(c *gin.Context) {
		if userID, ok := c.Get("user_id"); ok {
			c.Request.Header.Set("X-User-ID", fmt.Sprintf("%v", userID))
		}
		if tenantID, ok := c.Get("tenant_id"); ok {
			c.Request.Header.Set("X-Tenant-ID", fmt.Sprintf("%v", tenantID))
		}
		if role, ok := c.Get("role"); ok {
			c.Request.Header.Set("X-User-Role", fmt.Sprintf("%v", role))
		}
		proxy.ServeHTTP(c.Writer, c.Request)
	}
}

func prometheusHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "# CallCenterAI API Gateway Metrics\ncallcenter_api_gateway_up 1\n")
	})
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
