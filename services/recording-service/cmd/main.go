package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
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
	db            *gorm.DB
	cfg           *config.Config
	recordingsDir string
)

func main() {
	cfg = config.Load()
	logger := log.New(os.Stdout, "[recording-service] ", log.LstdFlags)

	var err error
	db, err = database.Connect(cfg.Database.DSN(), cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns, cfg.Database.ConnMaxLifetime)
	if err != nil {
		logger.Fatalf("Failed to connect to database: %v", err)
	}

	recordingsDir = os.Getenv("RECORDINGS_PATH")
	if recordingsDir == "" {
		recordingsDir = "/data/recordings"
	}
	os.MkdirAll(recordingsDir, 0755)

	db.AutoMigrate(&models.Recording{})

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "recording-service"})
	})

	api := r.Group("/api/v1")
	api.Use(middleware.AuthRequired(cfg.JWT.Secret))
	{
		api.GET("/recordings", listRecordings)
		api.GET("/recordings/:id", getRecording)
		api.GET("/recordings/:id/play", playRecording)
		api.DELETE("/recordings/:id", deleteRecording)
		api.GET("/recordings/search", searchRecordings)
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	logger.Printf("Recording service starting on %s", addr)
	if err := r.Run(addr); err != nil {
		logger.Fatalf("Failed to start: %v", err)
	}
}

func listRecordings(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	var pag models.PaginationRequest
	c.ShouldBindQuery(&pag)

	var recordings []models.Recording
	var total int64

	query := db.Where("tenant_id = ?", tenantID)
	if callID := c.Query("call_id"); callID != "" {
		query = query.Where("call_id = ?", callID)
	}
	if processed := c.Query("ai_processed"); processed != "" {
		query = query.Where("ai_processed = ?", processed == "true")
	}

	query.Model(&models.Recording{}).Count(&total)
	query.Order("created_at DESC").Offset(pag.Offset()).Limit(pag.Limit()).Find(&recordings)

	totalPages := int(total) / pag.Limit()
	if int(total)%pag.Limit() > 0 {
		totalPages++
	}

	c.JSON(http.StatusOK, models.PaginatedResponse{
		Data:       recordings,
		Total:      total,
		Page:       pag.Page,
		PageSize:   pag.Limit(),
		TotalPages: totalPages,
	})
}

func getRecording(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	id := c.Param("id")

	var recording models.Recording
	if err := db.Where("id = ? AND tenant_id = ?", id, tenantID).First(&recording).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Recording not found"})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: recording})
}

func playRecording(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	id := c.Param("id")

	var recording models.Recording
	if err := db.Where("id = ? AND tenant_id = ?", id, tenantID).First(&recording).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Recording not found"})
		return
	}

	filePath := recording.FilePath
	if !filepath.IsAbs(filePath) {
		filePath = filepath.Join(recordingsDir, filePath)
	}

	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "File not found"})
		return
	}

	c.Header("Content-Type", "audio/wav")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=\"%s.wav\"", recording.ID))
	c.File(filePath)
}

func deleteRecording(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	id := c.Param("id")

	var recording models.Recording
	if err := db.Where("id = ? AND tenant_id = ?", id, tenantID).First(&recording).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Recording not found"})
		return
	}

	// Delete file
	if err := os.Remove(recording.FilePath); err != nil && !os.IsNotExist(err) {
		c.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to delete file"})
		return
	}

	// Create demo recording if no file exists
	db.Delete(&recording)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Recording deleted"})
}

func searchRecordings(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	queryStr := c.Query("q")

	var recordings []models.Recording
	db.Joins("JOIN ai_transcripts ON ai_transcripts.recording_id = recordings.id").
		Where("recordings.tenant_id = ? AND to_tsvector('english', COALESCE(ai_transcripts.full_text, '')) @@ plainto_tsquery('english', ?)", tenantID, queryStr).
		Find(&recordings)

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: recordings})
}

// CreateDemoRecording creates a placeholder recording for demo calls.
func CreateDemoRecording(callID, tenantID uuid.UUID) {
	now := time.Now()
	rec := models.Recording{
		TenantID:        tenantID,
		CallID:          callID,
		FilePath:        filepath.Join(recordingsDir, callID.String()+".wav"),
		FileSizeBytes:   256000,
		DurationSeconds: 60,
		Format:          "wav",
		SampleRate:      8000,
		Channels:        1,
		StorageType:     "local",
		AIProcessed:     false,
	}
	db.Create(&rec)
}
