package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/config"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/database"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/middleware"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	db  *gorm.DB
	cfg *config.Config
)

func main() {
	cfg = config.Load()
	logger := log.New(os.Stdout, "[analytics-service] ", log.LstdFlags)

	var err error
	db, err = database.Connect(cfg.Database.DSN(), cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns, cfg.Database.ConnMaxLifetime)
	if err != nil {
		logger.Fatalf("Failed to connect to database: %v", err)
	}

	db.AutoMigrate(&models.Call{}, &models.Agent{}, &models.QoSMetric{}, &models.AISummary{})

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "analytics-service"})
	})

	api := r.Group("/api/v1")
	api.Use(middleware.AuthRequired(cfg.JWT.Secret))
	{
		api.GET("/analytics/dashboard", getDashboardStats)
		api.GET("/analytics/team", getTeamAnalytics)
		api.GET("/analytics/agent/:id", getAgentAnalytics)
		api.GET("/analytics/qos", getQoSAnalytics)
		api.GET("/analytics/calls/timeline", getCallsTimeline)
		api.GET("/analytics/sentiment", getSentimentAnalytics)
		api.GET("/analytics/escalations", getEscalationAnalytics)
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	logger.Printf("Analytics service starting on %s", addr)
	if err := r.Run(addr); err != nil {
		logger.Fatalf("Failed to start: %v", err)
	}
}

func getDashboardStats(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	today := time.Now().Truncate(24 * time.Hour)

	stats := models.DashboardStats{}

	// Active calls
	db.Model(&models.Call{}).Where("tenant_id = ? AND status IN ?", tenantID,
		[]string{"ringing", "connected", "on_hold", "transferring"}).Count(&stats.ActiveCalls)

	// Total calls today
	db.Model(&models.Call{}).Where("tenant_id = ? AND started_at >= ?", tenantID, today).Count(&stats.TotalCallsToday)

	// Missed calls today
	db.Model(&models.Call{}).Where("tenant_id = ? AND status = 'missed' AND started_at >= ?", tenantID, today).Count(&stats.MissedCalls)

	// Average duration
	db.Model(&models.Call{}).Where("tenant_id = ? AND status = 'completed' AND started_at >= ?", tenantID, today).
		Select("COALESCE(AVG(duration_seconds), 0)").Scan(&stats.AvgDuration)

	// Average wait time
	db.Model(&models.Call{}).Where("tenant_id = ? AND wait_time_seconds > 0 AND started_at >= ?", tenantID, today).
		Select("COALESCE(AVG(wait_time_seconds), 0)").Scan(&stats.AvgWaitTime)

	// Available agents
	db.Model(&models.Agent{}).Where("tenant_id = ? AND status = 'available'", tenantID).Count(&stats.AvailableAgents)

	// Total agents
	db.Model(&models.Agent{}).Where("tenant_id = ?", tenantID).Count(&stats.TotalAgents)

	// Escalations today
	db.Model(&models.Call{}).Where("tenant_id = ? AND is_escalated = true AND started_at >= ?", tenantID, today).Count(&stats.Escalations)

	// Average sentiment
	db.Model(&models.AISummary{}).
		Joins("JOIN calls ON calls.id = ai_summaries.call_id").
		Where("calls.tenant_id = ? AND calls.started_at >= ?", tenantID, today).
		Select("COALESCE(AVG(ai_summaries.sentiment_score), 0)").Scan(&stats.AvgSentiment)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: stats})
}

func getTeamAnalytics(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	daysStr := c.DefaultQuery("days", "30")
	days := 30
	fmt.Sscanf(daysStr, "%d", &days)
	since := time.Now().AddDate(0, 0, -days)

	var agents []models.Agent
	db.Where("tenant_id = ?", tenantID).Preload("User").Find(&agents)

	performances := make([]models.AgentPerformance, 0, len(agents))
	for _, agent := range agents {
		perf := models.AgentPerformance{
			AgentID:   agent.ID,
			AgentName: agent.User.FullName(),
		}

		db.Model(&models.Call{}).Where("agent_id = ? AND started_at > ?", agent.ID, since).Count(&perf.TotalCalls)
		db.Model(&models.Call{}).Where("agent_id = ? AND started_at > ?", agent.ID, since).
			Select("COALESCE(AVG(duration_seconds), 0)").Scan(&perf.AvgHandleTime)
		db.Model(&models.Call{}).Where("agent_id = ? AND status = 'missed' AND started_at > ?", agent.ID, since).Count(&perf.MissedCalls)
		db.Model(&models.Call{}).Where("agent_id = ? AND is_escalated = true AND started_at > ?", agent.ID, since).Count(&perf.Escalations)

		performances = append(performances, perf)
	}

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: performances})
}

func getAgentAnalytics(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	agentID := c.Param("id")
	daysStr := c.DefaultQuery("days", "30")
	days := 30
	fmt.Sscanf(daysStr, "%d", &days)
	since := time.Now().AddDate(0, 0, -days)

	var agent models.Agent
	if err := db.Where("id = ? AND tenant_id = ?", agentID, tenantID).Preload("User").First(&agent).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Agent not found"})
		return
	}

	type DayStats struct {
		Date        string `json:"date"`
		TotalCalls  int64  `json:"total_calls"`
		AvgDuration float64 `json:"avg_duration"`
		MissedCalls int64  `json:"missed_calls"`
	}

	var dailyStats []DayStats
	db.Model(&models.Call{}).
		Select("DATE(started_at) as date, COUNT(*) as total_calls, AVG(duration_seconds) as avg_duration, COUNT(CASE WHEN status = 'missed' THEN 1 END) as missed_calls").
		Where("agent_id = ? AND started_at > ?", agentID, since).
		Group("DATE(started_at)").
		Order("date ASC").
		Scan(&dailyStats)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: map[string]interface{}{
		"agent":        agent,
		"daily_stats":  dailyStats,
	}})
}

func getQoSAnalytics(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	daysStr := c.DefaultQuery("days", "7")
	days := 7
	fmt.Sscanf(daysStr, "%d", &days)
	since := time.Now().AddDate(0, 0, -days)

	type QoSSummary struct {
		AvgMOSScore    float64 `json:"avg_mos_score"`
		AvgJitter      float64 `json:"avg_jitter_ms"`
		AvgPacketLoss  float64 `json:"avg_packet_loss_percent"`
		AvgLatency     float64 `json:"avg_latency_ms"`
		AvgRTT         float64 `json:"avg_rtt_ms"`
		TotalReports   int64   `json:"total_reports"`
		PoorQualityCount int64 `json:"poor_quality_count"`
	}

	var summary QoSSummary
	db.Model(&models.QoSMetric{}).Where("tenant_id = ? AND measured_at > ?", tenantID, since).
		Select("AVG(mos_score) as avg_mos_score, AVG(jitter_ms) as avg_jitter_ms, AVG(packet_loss_percent) as avg_packet_loss_percent, AVG(latency_ms) as avg_latency_ms, AVG(rtt_ms) as avg_rtt_ms, COUNT(*) as total_reports").
		Scan(&summary)

	db.Model(&models.QoSMetric{}).Where("tenant_id = ? AND measured_at > ? AND mos_score < 3.5", tenantID, since).
		Count(&summary.PoorQualityCount)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: summary})
}

func getCallsTimeline(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	daysStr := c.DefaultQuery("days", "7")
	days := 7
	fmt.Sscanf(daysStr, "%d", &days)
	since := time.Now().AddDate(0, 0, -days)

	type TimelinePoint struct {
		Date       string `json:"date"`
		Inbound    int64  `json:"inbound"`
		Outbound   int64  `json:"outbound"`
		Missed     int64  `json:"missed"`
		AvgDuration float64 `json:"avg_duration"`
	}

	var timeline []TimelinePoint
	db.Model(&models.Call{}).
		Select("DATE(started_at) as date, COUNT(CASE WHEN direction = 'inbound' THEN 1 END) as inbound, COUNT(CASE WHEN direction = 'outbound' THEN 1 END) as outbound, COUNT(CASE WHEN status = 'missed' THEN 1 END) as missed, AVG(duration_seconds) as avg_duration").
		Where("tenant_id = ? AND started_at > ?", tenantID, since).
		Group("DATE(started_at)").
		Order("date ASC").
		Scan(&timeline)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: timeline})
}

func getSentimentAnalytics(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	daysStr := c.DefaultQuery("days", "7")
	days := 7
	fmt.Sscanf(daysStr, "%d", &days)
	since := time.Now().AddDate(0, 0, -days)

	type SentimentDist struct {
		Positive int64 `json:"positive"`
		Neutral  int64 `json:"neutral"`
		Negative int64 `json:"negative"`
	}

	var dist SentimentDist
	db.Model(&models.AISummary{}).
		Joins("JOIN calls ON calls.id = ai_summaries.call_id").
		Where("calls.tenant_id = ? AND calls.started_at > ?", tenantID, since).
		Select("COUNT(CASE WHEN sentiment_label = 'positive' THEN 1 END) as positive, COUNT(CASE WHEN sentiment_label = 'neutral' THEN 1 END) as neutral, COUNT(CASE WHEN sentiment_label = 'negative' THEN 1 END) as negative").
		Scan(&dist)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: dist})
}

func getEscalationAnalytics(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	daysStr := c.DefaultQuery("days", "30")
	days := 30
	fmt.Sscanf(daysStr, "%d", &days)
	since := time.Now().AddDate(0, 0, -days)

	type EscStats struct {
		Total    int64   `json:"total"`
		Open     int64   `json:"open"`
		Resolved int64   `json:"resolved"`
		AutoDetected int64 `json:"auto_detected"`
		AvgResolutionTime float64 `json:"avg_resolution_hours"`
	}

	var stats EscStats
	db.Model(&models.EscalationFlag{}).Where("tenant_id = ? AND created_at > ?", tenantID, since).Count(&stats.Total)
	db.Model(&models.EscalationFlag{}).Where("tenant_id = ? AND status = 'open' AND created_at > ?", tenantID, since).Count(&stats.Open)
	db.Model(&models.EscalationFlag{}).Where("tenant_id = ? AND status = 'resolved' AND created_at > ?", tenantID, since).Count(&stats.Resolved)
	db.Model(&models.EscalationFlag{}).Where("tenant_id = ? AND auto_detected = true AND created_at > ?", tenantID, since).Count(&stats.AutoDetected)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: stats})
}
