package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/config"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/database"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/middleware"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/models"
	natsPkg "github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/nats"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	natsio "github.com/nats-io/nats.go"
	"gorm.io/gorm"
)

var (
	db       *gorm.DB
	cfg      *config.Config
	natsConn *natsio.Conn
)

func main() {
	cfg = config.Load()
	logger := log.New(os.Stdout, "[notification-service] ", log.LstdFlags)

	var err error
	db, err = database.Connect(cfg.Database.DSN(), cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns, cfg.Database.ConnMaxLifetime)
	if err != nil {
		logger.Fatalf("Failed to connect to database: %v", err)
	}

	natsConn, err = natsio.Connect(cfg.NATS.URL)
	if err != nil {
		logger.Printf("Warning: NATS unavailable: %v", err)
	} else {
		defer natsConn.Close()
		// Subscribe to notification events
		natsConn.Subscribe(natsPkg.SubjectNotificationSend, handleNotificationEvent)
		natsConn.Subscribe(natsPkg.SubjectEscalationCreated, handleEscalationEvent)
	}

	db.AutoMigrate(&models.Notification{}, &models.EscalationFlag{})

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "notification-service"})
	})

	api := r.Group("/api/v1")
	api.Use(middleware.AuthRequired(cfg.JWT.Secret))
	{
		api.GET("/notifications", listNotifications)
		api.PUT("/notifications/:id/read", markRead)
		api.PUT("/notifications/read-all", markAllRead)
		api.GET("/notifications/unread-count", getUnreadCount)
		api.GET("/escalations", listEscalations)
		api.PUT("/escalations/:id/resolve", resolveEscalation)
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	logger.Printf("Notification service starting on %s", addr)
	if err := r.Run(addr); err != nil {
		logger.Fatalf("Failed to start: %v", err)
	}
}

func handleNotificationEvent(msg *natsio.Msg) {
	var evt struct {
		TenantID uuid.UUID       `json:"tenant_id"`
		UserID   uuid.UUID       `json:"user_id"`
		Type     string          `json:"type"`
		Title    string          `json:"title"`
		Message  string          `json:"message"`
		Priority string          `json:"priority"`
		Metadata json.RawMessage `json:"metadata"`
	}
	if err := json.Unmarshal(msg.Data, &evt); err != nil {
		return
	}

	notif := models.Notification{
		TenantID: evt.TenantID,
		UserID:   evt.UserID,
		Type:     evt.Type,
		Title:    evt.Title,
		Message:  evt.Message,
		Priority: evt.Priority,
		Metadata: models.JSONB{},
	}
	db.Create(&notif)
}

func handleEscalationEvent(msg *natsio.Msg) {
	log.Printf("Processing escalation event")
}

func listNotifications(c *gin.Context) {
	userID := middleware.GetUserID(c)
	tenantID := middleware.GetTenantID(c)

	var notifications []models.Notification
	db.Where("user_id = ? AND tenant_id = ?", userID, tenantID).
		Order("created_at DESC").
		Limit(50).
		Find(&notifications)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: notifications})
}

func markRead(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetUserID(c)

	db.Model(&models.Notification{}).Where("id = ? AND user_id = ?", id, userID).
		Update("is_read", true)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Notification marked as read"})
}

func markAllRead(c *gin.Context) {
	userID := middleware.GetUserID(c)
	tenantID := middleware.GetTenantID(c)

	db.Model(&models.Notification{}).Where("user_id = ? AND tenant_id = ? AND is_read = false", userID, tenantID).
		Update("is_read", true)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "All notifications marked as read"})
}

func getUnreadCount(c *gin.Context) {
	userID := middleware.GetUserID(c)
	tenantID := middleware.GetTenantID(c)

	var count int64
	db.Model(&models.Notification{}).Where("user_id = ? AND tenant_id = ? AND is_read = false", userID, tenantID).
		Count(&count)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: map[string]int64{"count": count}})
}

func listEscalations(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)

	var escalations []models.EscalationFlag
	query := db.Where("tenant_id = ?", tenantID)

	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}

	query.Order("created_at DESC").Find(&escalations)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: escalations})
}

func resolveEscalation(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	userID := middleware.GetUserID(c)
	id := c.Param("id")

	now := time.Now()
	db.Model(&models.EscalationFlag{}).Where("id = ? AND tenant_id = ?", id, tenantID).
		Updates(map[string]interface{}{
			"status":      "resolved",
			"resolved_by": userID,
			"resolved_at": now,
		})

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Escalation resolved"})
}
