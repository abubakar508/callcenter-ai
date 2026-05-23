package main

import (
	"fmt"
	"net/http"
	"time"

	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/config"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/database"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/logger"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/middleware"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/models"
	natsPkg "github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/nats"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	natsio "github.com/nats-io/nats.go"
	"gorm.io/gorm"
)

var (
	log      *logger.Logger
	db       *gorm.DB
	cfg      *config.Config
	natsConn *natsio.Conn
)

func main() {
	cfg = config.Load()
	log = logger.New("call-service", cfg.App.Env, "json")

	var err error
	db, err = database.Connect(cfg.Database.DSN(), cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns, cfg.Database.ConnMaxLifetime)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// Connect to NATS
	natsConn, err = natsio.Connect(cfg.NATS.URL)
	if err != nil {
		log.Warnf("Failed to connect to NATS (continuing without): %v", err)
	} else {
		log.Info("Connected to NATS")
		defer natsConn.Close()

		// Subscribe to call events
		setupSubscriptions()
	}

	db.AutoMigrate(&models.Call{}, &models.CallEvent{}, &models.Recording{}, &models.Agent{})

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "call-service"})
	})

	api := r.Group("/api/v1")
	api.Use(middleware.AuthRequired(cfg.JWT.Secret))
	{
		calls := api.Group("/calls")
		{
			calls.GET("", listCalls)
			calls.GET("/active", getActiveCalls)
			calls.GET("/:id", getCall)
			calls.POST("/dial", dialCall)
			calls.POST("/:id/end", endCall)
			calls.POST("/:id/hold", holdCall)
			calls.POST("/:id/unhold", unholdCall)
			calls.POST("/:id/transfer", transferCall)
			calls.POST("/:id/tags", updateTags)
			calls.POST("/:id/notes", updateNotes)
		}

		agents := api.Group("/agents")
		{
			agents.GET("", listAgents)
			agents.GET("/:id", getAgent)
			agents.PUT("/:id/status", updateAgentStatus)
			agents.GET("/:id/performance", getAgentPerformance)
		}
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Infof("Call service starting on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func setupSubscriptions() {
	// Subscribe to call events from FreeSWITCH via NATS
	natsConn.Subscribe("freeswitch.call.start", func(msg *natsio.Msg) {
		log.Infof("Received FreeSWITCH call start event")
		// Process the event and update call state
	})

	natsConn.Subscribe("freeswitch.call.end", func(msg *natsio.Msg) {
		log.Infof("Received FreeSWITCH call end event")
		// Process end event, trigger AI pipeline
	})

	natsConn.Subscribe(natsPkg.SubjectRecordingReady, func(msg *natsio.Msg) {
		log.Infof("Recording ready for processing")
		// Trigger AI transcription request
	})
}

func listCalls(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	var pag models.PaginationRequest
	c.ShouldBindQuery(&pag)

	var calls []models.Call
	var total int64

	query := db.Where("tenant_id = ?", tenantID)

	// Filters
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	if direction := c.Query("direction"); direction != "" {
		query = query.Where("direction = ?", direction)
	}
	if agentID := c.Query("agent_id"); agentID != "" {
		query = query.Where("agent_id = ?", agentID)
	}

	query.Model(&models.Call{}).Count(&total)

	if err := query.Preload("Agent").
		Order("created_at DESC").
		Offset(pag.Offset()).
		Limit(pag.Limit()).
		Find(&calls).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to fetch calls"})
		return
	}

	totalPages := int(total) / pag.Limit()
	if int(total)%pag.Limit() > 0 {
		totalPages++
	}

	c.JSON(http.StatusOK, models.PaginatedResponse{
		Data:       calls,
		Total:      total,
		Page:       pag.Page,
		PageSize:   pag.Limit(),
		TotalPages: totalPages,
	})
}

func getActiveCalls(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)

	statuses := []string{"ringing", "connected", "on_hold", "transferring"}
	var calls []models.Call
	db.Where("tenant_id = ? AND status IN ?", tenantID, statuses).
		Preload("Agent").
		Order("started_at DESC").
		Find(&calls)

	// Convert to live call format
	liveCalls := make([]models.LiveCall, 0, len(calls))
	for _, call := range calls {
		duration := 0
		if call.StartedAt != nil {
			duration = int(time.Since(*call.StartedAt).Seconds())
		}
		agentName := ""
		if call.Agent != nil {
			agentName = call.Agent.User.FirstName + " " + call.Agent.User.LastName
		}
		liveCalls = append(liveCalls, models.LiveCall{
			CallID:       call.ID,
			AgentID:      *call.AgentID,
			AgentName:    agentName,
			Direction:    call.Direction,
			FromNumber:   call.FromNumber,
			ToNumber:     call.ToNumber,
			CustomerName: call.CustomerName,
			Duration:     duration,
			Status:       call.Status,
			QueueName:    call.QueueName,
		})
	}

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: liveCalls})
}

func getCall(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	callID := c.Param("id")

	var call models.Call
	if err := db.Where("id = ? AND tenant_id = ?", callID, tenantID).
		Preload("Agent").
		Preload("Events", func(db *gorm.DB) *gorm.DB {
			return db.Order("created_at ASC")
		}).
		Preload("Recordings").
		Preload("Summary").
		Preload("Transcript").
		Preload("QoS").
		First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Call not found"})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: call})
}

func dialCall(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	userID := middleware.GetUserID(c)

	var req models.DialRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: err.Error()})
		return
	}

	// Find agent for current user
	var agent models.Agent
	agentQuery := db.Where("user_id = ? AND tenant_id = ?", userID, tenantID)
	if req.AgentID != "" {
		agentQuery = db.Where("id = ? AND tenant_id = ?", req.AgentID, tenantID)
	}
	if err := agentQuery.Preload("User").First(&agent).Error; err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Agent not found"})
		return
	}

	// Update agent status
	db.Model(&agent).Updates(map[string]interface{}{
		"status":           "on_call",
		"status_changed_at": time.Now(),
	})

	// Create call record
	now := time.Now()
	call := models.Call{
		TenantID:         tenantID,
		AgentID:          &agent.ID,
		Direction:        "outbound",
		Status:           "ringing",
		FromNumber:       agent.Extension,
		ToNumber:         req.To,
		CustomerName:     req.CustomerName,
		CustomerPhone:    req.CustomerPhone,
		QueueName:        req.QueueName,
		Tags:             req.Tags,
		RecordingEnabled: true,
		StartedAt:        &now,
	}

	if err := db.Create(&call).Error; err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to create call"})
		return
	}

	// Create call event
	db.Create(&models.CallEvent{
		TenantID:  tenantID,
		CallID:    call.ID,
		EventType: "call.dial",
		EventData: models.JSONB{"to": req.To, "direction": "outbound"},
		AgentID:   &agent.ID,
	})

	// Publish event to NATS
	if natsConn != nil {
		go func() {
			natsPkg.PublishEvent(natsConn, natsPkg.SubjectCallCreated, tenantID, call)
			natsPkg.PublishWSMessage(natsConn, tenantID, &models.WSMessage{
				Type: "call.started",
				Payload: models.LiveCall{
					CallID:       call.ID,
					AgentID:      agent.ID,
					AgentName:    agent.User.FullName(),
					Direction:    "outbound",
					FromNumber:   call.FromNumber,
					ToNumber:     call.ToNumber,
					CustomerName: call.CustomerName,
					Status:       "ringing",
				},
				Timestamp: time.Now(),
			})
		}()
	}

	c.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: call})
}

func endCall(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	callID := c.Param("id")

	var call models.Call
	if err := db.Where("id = ? AND tenant_id = ?", callID, tenantID).First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Call not found"})
		return
	}

	now := time.Now()
	call.EndedAt = &now
	call.Status = "completed"

	if call.StartedAt != nil {
		call.DurationSeconds = int(now.Sub(*call.StartedAt).Seconds())
	}
	if call.AnsweredAt != nil {
		call.TalkTimeSeconds = int(now.Sub(*call.AnsweredAt).Seconds())
	}

	db.Save(&call)

	// Create event
	db.Create(&models.CallEvent{
		TenantID:  tenantID,
		CallID:    call.ID,
		EventType: "call.end",
		EventData: models.JSONB{"duration": call.DurationSeconds},
	})

	// Update agent status back
	if call.AgentID != nil {
		db.Model(&models.Agent{}).Where("id = ?", call.AgentID).Updates(map[string]interface{}{
			"status":            "wrap_up",
			"status_changed_at": time.Now(),
		})
		// Schedule agent back to available after wrap-up
		go func() {
			time.Sleep(30 * time.Second)
			db.Model(&models.Agent{}).Where("id = ? AND status = ?", call.AgentID, "wrap_up").
				Updates(map[string]interface{}{"status": "available", "status_changed_at": time.Now()})
		}()
	}

	// Publish events
	if natsConn != nil {
		go func() {
			natsPkg.PublishEvent(natsConn, natsPkg.SubjectCallEnded, tenantID, call)
			natsPkg.PublishEvent(natsConn, natsPkg.SubjectRecordingReady, tenantID, map[string]interface{}{
				"call_id": call.ID,
			})
			natsPkg.PublishWSMessage(natsConn, tenantID, &models.WSMessage{
				Type:    "call.ended",
				Payload: call,
			})
		}()
	}

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: call})
}

func holdCall(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	callID := c.Param("id")

	var call models.Call
	if err := db.Where("id = ? AND tenant_id = ?", callID, tenantID).First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Call not found"})
		return
	}

	call.Status = "on_hold"
	db.Save(&call)

	db.Create(&models.CallEvent{
		TenantID:  tenantID,
		CallID:    call.ID,
		EventType: "call.hold",
	})

	publishCallUpdate(tenantID, &call, "call.hold")
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: call})
}

func unholdCall(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	callID := c.Param("id")

	var call models.Call
	if err := db.Where("id = ? AND tenant_id = ?", callID, tenantID).First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Call not found"})
		return
	}

	call.Status = "connected"
	db.Save(&call)

	db.Create(&models.CallEvent{
		TenantID:  tenantID,
		CallID:    call.ID,
		EventType: "call.unhold",
	})

	publishCallUpdate(tenantID, &call, "call.unhold")
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: call})
}

func transferCall(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	callID := c.Param("id")

	var req models.CallActionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: err.Error()})
		return
	}

	var call models.Call
	if err := db.Where("id = ? AND tenant_id = ?", callID, tenantID).First(&call).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Call not found"})
		return
	}

	now := time.Now()
	call.Status = "transferring"
	call.TransferredTo = req.TransferTo
	call.TransferredAt = &now
	db.Save(&call)

	db.Create(&models.CallEvent{
		TenantID:  tenantID,
		CallID:    call.ID,
		EventType: "call.transfer",
		EventData: models.JSONB{"to": req.TransferTo, "reason": req.Reason},
	})

	publishCallUpdate(tenantID, &call, "call.transferred")
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: call})
}

func updateTags(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	callID := c.Param("id")

	var body struct {
		Tags []string `json:"tags"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: err.Error()})
		return
	}

	db.Model(&models.Call{}).Where("id = ? AND tenant_id = ?", callID, tenantID).
		Update("tags", body.Tags)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Tags updated"})
}

func updateNotes(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	callID := c.Param("id")

	var body struct {
		Notes string `json:"notes"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: err.Error()})
		return
	}

	db.Model(&models.Call{}).Where("id = ? AND tenant_id = ?", callID, tenantID).
		Update("notes", body.Notes)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Notes updated"})
}

func listAgents(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)

	var agents []models.Agent
	db.Where("tenant_id = ?", tenantID).
		Preload("User").
		Preload("SIPAccount").
		Find(&agents)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: agents})
}

func getAgent(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	agentID := c.Param("id")

	var agent models.Agent
	if err := db.Where("id = ? AND tenant_id = ?", agentID, tenantID).
		Preload("User").
		Preload("SIPAccount").
		First(&agent).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Agent not found"})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: agent})
}

func updateAgentStatus(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	agentID := c.Param("id")

	var body struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: err.Error()})
		return
	}

	validStatuses := map[string]bool{
		"available": true, "on_call": true, "break": true,
		"offline": true, "wrap_up": true, "do_not_disturb": true,
	}
	if !validStatuses[body.Status] {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid status"})
		return
	}

	db.Model(&models.Agent{}).Where("id = ? AND tenant_id = ?", agentID, tenantID).
		Updates(map[string]interface{}{"status": body.Status, "status_changed_at": time.Now()})

	// Publish agent status change
	if natsConn != nil {
		go func() {
			natsPkg.PublishEvent(natsConn, natsPkg.SubjectAgentStatusChanged, tenantID, map[string]interface{}{
				"agent_id": agentID,
				"status":   body.Status,
			})
			natsPkg.PublishWSMessage(natsConn, tenantID, &models.WSMessage{
				Type: "agent.status_changed",
				Payload: map[string]interface{}{
					"agent_id": agentID,
					"status":   body.Status,
				},
				Timestamp: time.Now(),
			})
		}()
	}

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Status updated"})
}

func getAgentPerformance(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	agentID := c.Param("id")

	days := 30
	since := time.Now().AddDate(0, 0, -days)

	var totalCalls int64
	var avgDuration float64
	var missedCalls int64
	var escalations int64

	db.Model(&models.Call{}).Where("agent_id = ? AND tenant_id = ? AND started_at > ?", agentID, tenantID, since).
		Count(&totalCalls)

	db.Model(&models.Call{}).Where("agent_id = ? AND tenant_id = ? AND started_at > ?", agentID, tenantID, since).
		Select("COALESCE(AVG(duration_seconds), 0)").Scan(&avgDuration)

	db.Model(&models.Call{}).Where("agent_id = ? AND tenant_id = ? AND status = 'missed' AND started_at > ?", agentID, tenantID, since).
		Count(&missedCalls)

	db.Model(&models.Call{}).Where("agent_id = ? AND tenant_id = ? AND is_escalated = true AND started_at > ?", agentID, tenantID, since).
		Count(&escalations)

	resolutionRate := 0.0
	if totalCalls > 0 {
		var resolved int64
		db.Model(&models.Call{}).Where("agent_id = ? AND tenant_id = ? AND status = 'completed' AND resolution != '' AND started_at > ?", agentID, tenantID, since).
			Count(&resolved)
		resolutionRate = float64(resolved) / float64(totalCalls) * 100
	}

	perf := models.AgentPerformance{
		AgentID:        uuid.MustParse(agentID),
		TotalCalls:     totalCalls,
		AvgHandleTime:  avgDuration,
		ResolutionRate: resolutionRate,
		MissedCalls:    missedCalls,
		Escalations:    escalations,
	}

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: perf})
}

func publishCallUpdate(tenantID uuid.UUID, call *models.Call, eventType string) {
	if natsConn == nil {
		return
	}
	go func() {
		natsPkg.PublishEvent(natsConn, natsPkg.SubjectCallUpdated, tenantID, call)
		natsPkg.PublishWSMessage(natsConn, tenantID, &models.WSMessage{
			Type:      eventType,
			TenantID:  tenantID.String(),
			Payload:   call,
			Timestamp: time.Now(),
		})
	}()
}
