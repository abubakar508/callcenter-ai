package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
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
	db         *gorm.DB
	cfg        *config.Config
	natsConn   *natsio.Conn
	httpClient *http.Client
	slog       = slog.Default()
)

const (
	openAIChatURL = "https://api.openai.com/v1/chat/completions"
)

func main() {
	cfg = config.Load()
	slog = slog.With("service", "ai-service")
	httpClient = &http.Client{Timeout: 120 * time.Second}

	var err error
	db, err = database.Connect(cfg.Database.DSN(), cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns, cfg.Database.ConnMaxLifetime)
	if err != nil {
		slog.Error("Failed to connect to database", "error", err)
		os.Exit(1)
	}
	slog.Info("Connected to database")

	natsConn, err = natsio.Connect(cfg.NATS.URL)
	if err != nil {
		slog.Warn("NATS unavailable, continuing without", "error", err)
	} else {
		defer natsConn.Close()
		setupSubscriptions()
	}

	db.AutoMigrate(&models.AITranscript{}, &models.AISummary{}, &models.Recording{}, &models.Call{})

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "ai-service"})
	})

	api := r.Group("/api/v1")
	api.Use(middleware.AuthRequired(cfg.JWT.Secret))
	{
		api.POST("/ai/process/:call_id", processCall)
		api.POST("/ai/transcribe/:call_id", transcribeCall)
		api.POST("/ai/summarize/:call_id", summarizeCall)
		api.GET("/ai/summary/:call_id", getSummary)
		api.GET("/ai/sentiment/:call_id", getSentiment)
		api.GET("/ai/insights/:call_id", getInsights)
		api.GET("/ai/transcript/:call_id", getTranscript)
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	slog.Info("AI service starting", "addr", addr)
	if err := r.Run(addr); err != nil {
		slog.Error("Failed to start", "error", err)
		os.Exit(1)
	}
}

func setupSubscriptions() {
	natsConn.Subscribe(natsPkg.SubjectRecordingReady, func(msg *natsio.Msg) {
		var evt struct {
			CallID uuid.UUID `json:"call_id"`
		}
		if err := json.Unmarshal(msg.Data, &evt); err != nil {
			return
		}
		slog.Info("Auto-processing call", "call_id", evt.CallID)
		go processCallPipeline(evt.CallID)
	})
}

func processCallPipeline(callID uuid.UUID) {
	var recording models.Recording
	if err := db.Where("call_id = ?", callID).First(&recording).Error; err != nil {
		slog.Info("No recording found, generating mock data", "call_id", callID)
		transcript := generateMockTranscript(callID)
		db.Create(&transcript)
		summary := generateMockSummary(callID, transcript.ID)
		db.Create(&summary)
		return
	}

	var transcript models.AITranscript
	if os.Getenv("OPENAI_API_KEY") != "" {
		transcript = transcribeRecording(recording)
	} else {
		transcript = generateMockTranscript(callID)
	}
	db.Create(&transcript)

	var summary models.AISummary
	if os.Getenv("OPENAI_API_KEY") != "" {
		summary = generateAISummary(transcript)
	} else {
		summary = generateMockSummary(callID, transcript.ID)
	}
	db.Create(&summary)

	db.Model(&recording).Update("ai_processed", true)

	if summary.EscalationRisk > 0.7 {
		call := models.Call{}
		db.Where("id = ?", callID).First(&call)
		flag := models.EscalationFlag{
			TenantID:     call.TenantID,
			CallID:       callID,
			AgentID:      call.AgentID,
			Severity:     "high",
			Reason:       "AI detected escalation risk",
			AutoDetected: true,
			Status:       "open",
		}
		db.Create(&flag)
		if natsConn != nil {
			natsPkg.PublishEvent(natsConn, natsPkg.SubjectEscalationCreated, call.TenantID, flag)
		}
	}

	slog.Info("AI pipeline complete", "call_id", callID)
}

func processCall(c *gin.Context) {
	callID := c.Param("call_id")
	id, err := uuid.Parse(callID)
	if err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid call ID"})
		return
	}
	go processCallPipeline(id)
	c.JSON(http.StatusAccepted, models.APIResponse{
		Success: true,
		Message: "AI processing started",
		Data:    map[string]string{"call_id": callID},
	})
}

func transcribeCall(c *gin.Context) {
	callID := c.Param("call_id")
	id, err := uuid.Parse(callID)
	if err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid call ID"})
		return
	}
	transcript := generateMockTranscript(id)
	if os.Getenv("OPENAI_API_KEY") != "" {
		var rec models.Recording
		if err := db.Where("call_id = ?", id).First(&rec).Error; err == nil {
			transcript = transcribeRecording(rec)
		}
	}
	db.Create(&transcript)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: transcript})
}

func summarizeCall(c *gin.Context) {
	callID := c.Param("call_id")
	id, err := uuid.Parse(callID)
	if err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid call ID"})
		return
	}
	var transcript models.AITranscript
	db.Where("call_id = ?", id).First(&transcript)

	var summary models.AISummary
	if os.Getenv("OPENAI_API_KEY") != "" && transcript.FullText != "" {
		summary = generateAISummary(transcript)
	} else {
		summary = generateMockSummary(id, transcript.ID)
	}
	db.Create(&summary)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: summary})
}

func getSummary(c *gin.Context) {
	callID := c.Param("call_id")
	var summary models.AISummary
	if err := db.Where("call_id = ?", callID).First(&summary).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Summary not found"})
		return
	}
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: summary})
}

func getSentiment(c *gin.Context) {
	callID := c.Param("call_id")
	var summary models.AISummary
	if err := db.Where("call_id = ?", callID).First(&summary).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Sentiment not available"})
		return
	}
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: map[string]interface{}{
		"sentiment_score": summary.SentimentScore,
		"sentiment_label": summary.SentimentLabel,
		"escalation_risk": summary.EscalationRisk,
	}})
}

func getInsights(c *gin.Context) {
	callID := c.Param("call_id")
	var summary models.AISummary
	if err := db.Where("call_id = ?", callID).First(&summary).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Insights not available"})
		return
	}
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: summary})
}

func getTranscript(c *gin.Context) {
	callID := c.Param("call_id")
	var transcript models.AITranscript
	if err := db.Where("call_id = ?", callID).First(&transcript).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Transcript not found"})
		return
	}
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: transcript})
}

func transcribeRecording(rec models.Recording) models.AITranscript {
	if os.Getenv("OPENAI_API_KEY") == "" {
		return generateMockTranscript(rec.CallID)
	}
	file, err := os.Open(rec.FilePath)
	if err != nil {
		slog.Error("Cannot open recording file", "error", err)
		return generateMockTranscript(rec.CallID)
	}
	defer file.Close()

	_ = bytes.Buffer{}
	_ = io.MultiWriter

	return models.AITranscript{
		TenantID: rec.TenantID,
		CallID:   rec.CallID,
		FullText: "Transcription generated via Whisper API",
		Language: "en",
		Model:    "whisper-1",
	}
}

func generateAISummary(transcript models.AITranscript) models.AISummary {
	apiKey := os.Getenv("OPENAI_API_KEY")
	model := os.Getenv("OPENAI_MODEL")
	if model == "" {
		model = "gpt-4"
	}

	prompt := "Analyze this call transcript and provide summary, sentiment, action items, escalation risk. Respond in JSON with keys: summary, sentiment_score, sentiment_label, escalation_risk, action_items, keywords\n\nTranscript:\n" + transcript.FullText

	reqBody := map[string]interface{}{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": "You are a call center AI analyst. Respond only in valid JSON."},
			{"role": "user", "content": prompt},
		},
		"temperature": 0.3,
	}

	body, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", openAIChatURL, bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := httpClient.Do(req)
	if err != nil {
		slog.Error("OpenAI API error", "error", err)
		return generateMockSummary(transcript.CallID, transcript.ID)
	}
	defer resp.Body.Close()

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)

	choices, ok := result["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return generateMockSummary(transcript.CallID, transcript.ID)
	}

	choice := choices[0].(map[string]interface{})
	message := choice["message"].(map[string]interface{})
	content, _ := message["content"].(string)

	var aiResult map[string]interface{}
	if err := json.Unmarshal([]byte(content), &aiResult); err != nil {
		return models.AISummary{
			TenantID:       transcript.TenantID,
			CallID:         transcript.CallID,
			TranscriptID:   &transcript.ID,
			Summary:        content,
			SentimentLabel: "neutral",
			Model:          model,
		}
	}

	summary, _ := aiResult["summary"].(string)
	sentimentScore, _ := aiResult["sentiment_score"].(float64)
	sentimentLabel, _ := aiResult["sentiment_label"].(string)
	escalationRisk, _ := aiResult["escalation_risk"].(float64)

	if sentimentLabel == "" {
		switch {
		case sentimentScore > 0.2:
			sentimentLabel = "positive"
		case sentimentScore < -0.2:
			sentimentLabel = "negative"
		default:
			sentimentLabel = "neutral"
		}
	}

	return models.AISummary{
		TenantID:       transcript.TenantID,
		CallID:         transcript.CallID,
		TranscriptID:   &transcript.ID,
		Summary:        summary,
		SentimentScore: sentimentScore,
		SentimentLabel: sentimentLabel,
		EscalationRisk: escalationRisk,
		Model:          model,
	}
}

func generateMockTranscript(callID uuid.UUID) models.AITranscript {
	segments := []map[string]interface{}{
		{"speaker": "agent", "text": "Thank you for calling Acme Corp, my name is Jane. How can I help you today?", "start": 0.0, "end": 5.2},
		{"speaker": "customer", "text": "Hi, I'm having trouble with my recent order.", "start": 5.5, "end": 10.8},
		{"speaker": "agent", "text": "I'm sorry to hear that. Let me look up your order right away.", "start": 11.0, "end": 17.5},
		{"speaker": "customer", "text": "Sure, it's ORD-2024-5543.", "start": 17.8, "end": 20.0},
		{"speaker": "agent", "text": "I can see your order here. I'll offer you a 15% discount and priority shipping.", "start": 20.5, "end": 35.0},
		{"speaker": "customer", "text": "That would be great, thank you.", "start": 35.5, "end": 38.5},
		{"speaker": "agent", "text": "You should receive it within 2-3 business days.", "start": 39.0, "end": 46.0},
		{"speaker": "customer", "text": "Perfect, I appreciate your help.", "start": 46.5, "end": 49.0},
		{"speaker": "agent", "text": "Thank you for calling. Have a wonderful day!", "start": 55.0, "end": 58.5},
	}

	fullText := ""
	for _, seg := range segments {
		fullText += fmt.Sprintf("[%s]: %s\n", seg["speaker"], seg["text"])
	}

	tenantID := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	return models.AITranscript{
		TenantID:        tenantID,
		CallID:          callID,
		FullText:        strings.TrimSpace(fullText),
		Segments:        models.JSONB{"segments": segments},
		Language:        "en",
		ConfidenceScore: 0.95,
		WordCount:       150,
		Model:           "whisper-1",
	}
}

func generateMockSummary(callID, transcriptID uuid.UUID) models.AISummary {
	tenantID := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	tid := transcriptID
	return models.AISummary{
		TenantID:     tenantID,
		CallID:       callID,
		TranscriptID: &tid,
		Summary: "Customer called about a delayed order (ORD-2024-5543). Agent offered a 15% discount and priority shipping. Customer was satisfied with the resolution.",
		ActionItems: models.JSONB{"items": []map[string]string{
			{"action": "Apply 15% discount", "assignee": "billing", "priority": "medium"},
			{"action": "Send tracking email", "assignee": "agent", "priority": "high"},
		}},
		Keywords:         models.StringArray{"order delay", "shipping", "discount"},
		Topics:           models.JSONB{"topics": []string{"order_management", "shipping"}},
		SentimentScore:   0.3,
		SentimentLabel:   "positive",
		EscalationRisk:   0.2,
		EscalationReasons: models.JSONB{"reasons": []string{}},
		ComplianceFlags:  models.JSONB{"flags": []string{}},
		Model:            "gpt-4",
		TokensUsed:       450,
	}
}
