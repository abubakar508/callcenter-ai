package models

import (
	"database/sql/driver"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// ==================================================
// BASE MODEL
// ==================================================

type BaseModel struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	CreatedAt time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

// ==================================================
// TENANT
// ==================================================

type Tenant struct {
	ID              uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Name            string          `gorm:"not null" json:"name"`
	Slug            string          `gorm:"uniqueIndex;not null" json:"slug"`
	Domain          string          `json:"domain"`
	LogoURL         string          `json:"logo_url"`
	Settings        JSONB           `gorm:"type:jsonb;default:'{}'" json:"settings"`
	Plan            string          `gorm:"default:'starter'" json:"plan"`
	MaxAgents       int             `gorm:"default:10" json:"max_agents"`
	MaxCallsPerMonth int            `gorm:"default:5000" json:"max_calls_per_month"`
	Features        JSONB           `gorm:"type:jsonb;default:'{\"ai_summaries\":true,\"sentiment\":true,\"recording\":true,\"analytics\":true}'" json:"features"`
	Status          string          `gorm:"default:'active'" json:"status"`
	CreatedAt       time.Time       `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time       `gorm:"autoUpdateTime" json:"updated_at"`
}

// ==================================================
// ROLE
// ==================================================

type Role struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID    uuid.UUID `gorm:"type:uuid;index" json:"tenant_id"`
	Name        string    `gorm:"not null" json:"name"`
	Description string    `json:"description"`
	Permissions JSONB     `gorm:"type:jsonb;default:'[]'" json:"permissions"`
	IsSystem    bool      `gorm:"default:false" json:"is_system"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

// ==================================================
// USER
// ==================================================

type User struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID     uuid.UUID  `gorm:"type:uuid;index" json:"tenant_id"`
	RoleID       *uuid.UUID `gorm:"type:uuid;index" json:"role_id"`
	Email        string     `gorm:"not null" json:"email"`
	PasswordHash string     `gorm:"not null" json:"-"`
	FirstName    string     `gorm:"not null" json:"first_name"`
	LastName     string     `gorm:"not null" json:"last_name"`
	Phone        string     `json:"phone"`
	AvatarURL    string     `json:"avatar_url"`
	Status       string     `gorm:"default:'active'" json:"status"`
	LastLoginAt  *time.Time `json:"last_login_at"`
	Settings     JSONB      `gorm:"type:jsonb;default:'{}'" json:"settings"`
	CreatedAt    time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"autoUpdateTime" json:"updated_at"`

	// Relations
	Role   *Role   `gorm:"foreignKey:RoleID" json:"role,omitempty"`
	Agent  *Agent  `gorm:"foreignKey:UserID" json:"agent,omitempty"`
}

func (u User) FullName() string {
	return u.FirstName + " " + u.LastName
}

// ==================================================
// AGENT
// ==================================================

type Agent struct {
	ID                  uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID            uuid.UUID `gorm:"type:uuid;index" json:"tenant_id"`
	UserID              uuid.UUID `gorm:"type:uuid;uniqueIndex" json:"user_id"`
	Extension           string    `gorm:"not null;uniqueIndex:idx_tenant_extension" json:"extension"`
	Status              string    `gorm:"default:'offline';index" json:"status"`
	StatusChangedAt     time.Time `gorm:"default:now()" json:"status_changed_at"`
	Skills              JSONB     `gorm:"type:jsonb;default:'[]'" json:"skills"`
	MaxConcurrentCalls  int       `gorm:"default:1" json:"max_concurrent_calls"`
	WrapUpTimeSeconds   int       `gorm:"default:30" json:"wrap_up_time_seconds"`
	Team                string    `gorm:"index" json:"team"`
	Location            string    `json:"location"`
	CreatedAt           time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt           time.Time `gorm:"autoUpdateTime" json:"updated_at"`

	// Relations
	User         *User         `gorm:"foreignKey:UserID" json:"user,omitempty"`
	SIPAccount   *SIPAccount   `gorm:"foreignKey:AgentID" json:"sip_account,omitempty"`
}

// ==================================================
// SIP ACCOUNT
// ==================================================

type SIPAccount struct {
	ID              uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID        uuid.UUID `gorm:"type:uuid;index" json:"tenant_id"`
	AgentID         uuid.UUID `gorm:"type:uuid;index" json:"agent_id"`
	Username        string    `gorm:"not null" json:"username"`
	PasswordHash    string    `gorm:"not null" json:"-"`
	Domain          string    `gorm:"default:'callcenter-ai.local'" json:"domain"`
	SIPServer       string    `gorm:"default:'freeswitch'" json:"sip_server"`
	SIPPort         int        `gorm:"default:5060" json:"sip_port"`
	WSPort          int        `gorm:"default:5066" json:"ws_port"`
	Transport       string    `gorm:"default:'ws'" json:"transport"`
	Registered      bool       `gorm:"default:false" json:"registered"`
	LastRegisteredAt *time.Time `json:"last_registered_at"`
	CreatedAt       time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

// ==================================================
// CALL
// ==================================================

type Call struct {
	ID               uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID         uuid.UUID  `gorm:"type:uuid;index" json:"tenant_id"`
	AgentID          *uuid.UUID `gorm:"type:uuid;index" json:"agent_id"`
	Direction        string     `gorm:"not null;check:direction IN ('inbound','outbound')" json:"direction"`
	Status           string     `gorm:"default:'ringing';index" json:"status"`
	FromNumber       string     `json:"from_number"`
	ToNumber         string     `json:"to_number"`
	FromName         string     `json:"from_name"`
	ToName           string     `json:"to_name"`
	QueueName        string     `json:"queue_name"`
	Tags             StringArray `gorm:"type:text[];default:'{}'" json:"tags"`
	Notes            string     `json:"notes"`
	DurationSeconds  int        `gorm:"default:0" json:"duration_seconds"`
	WaitTimeSeconds  int        `gorm:"default:0" json:"wait_time_seconds"`
	TalkTimeSeconds  int        `gorm:"default:0" json:"talk_time_seconds"`
	HoldTimeSeconds  int        `gorm:"default:0" json:"hold_time_seconds"`
	StartedAt        *time.Time `gorm:"index" json:"started_at"`
	AnsweredAt       *time.Time `json:"answered_at"`
	EndedAt          *time.Time `gorm:"index" json:"ended_at"`
	TransferredTo    string     `json:"transferred_to"`
	TransferredAt    *time.Time `json:"transferred_at"`
	SIPCallID        string     `gorm:"index" json:"sip_call_id"`
	FreeswitchUUID   string     `json:"freeswitch_uuid"`
	RecordingEnabled bool       `gorm:"default:true" json:"recording_enabled"`
	CustomerPhone    string     `json:"customer_phone"`
	CustomerName     string     `json:"customer_name"`
	Resolution       string     `json:"resolution"`
	IsEscalated      bool       `gorm:"default:false;index" json:"is_escalated"`
	CreatedAt        time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt        time.Time  `gorm:"autoUpdateTime" json:"updated_at"`

	// Relations
	Agent      *Agent           `gorm:"foreignKey:AgentID" json:"agent,omitempty"`
	Events     []CallEvent      `gorm:"foreignKey:CallID" json:"events,omitempty"`
	Recordings []Recording      `gorm:"foreignKey:CallID" json:"recordings,omitempty"`
	Summary    *AISummary       `gorm:"foreignKey:CallID" json:"summary,omitempty"`
	Transcript *AITranscript    `gorm:"foreignKey:CallID" json:"transcript,omitempty"`
	QoS        []QoSMetric      `gorm:"foreignKey:CallID" json:"qos,omitempty"`
}

// ==================================================
// CALL EVENT
// ==================================================

type CallEvent struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID  uuid.UUID `gorm:"type:uuid;index" json:"tenant_id"`
	CallID    uuid.UUID `gorm:"type:uuid;index" json:"call_id"`
	EventType string    `gorm:"not null;index" json:"event_type"`
	EventData JSONB     `gorm:"type:jsonb;default:'{}'" json:"event_data"`
	AgentID   *uuid.UUID `gorm:"type:uuid" json:"agent_id"`
	CreatedAt time.Time `gorm:"autoCreateTime;index" json:"created_at"`
}

// ==================================================
// RECORDING
// ==================================================

type Recording struct {
	ID             uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID       uuid.UUID `gorm:"type:uuid;index" json:"tenant_id"`
	CallID         uuid.UUID `gorm:"type:uuid;index" json:"call_id"`
	FilePath       string    `gorm:"not null" json:"file_path"`
	FileSizeBytes  int64     `gorm:"default:0" json:"file_size_bytes"`
	DurationSeconds int      `gorm:"default:0" json:"duration_seconds"`
	Format         string    `gorm:"default:'wav'" json:"format"`
	SampleRate     int       `gorm:"default:8000" json:"sample_rate"`
	Channels       int       `gorm:"default:1" json:"channels"`
	StorageType    string    `gorm:"default:'local'" json:"storage_type"`
	Metadata       JSONB     `gorm:"type:jsonb;default:'{}'" json:"metadata"`
	AIProcessed    bool      `gorm:"default:false" json:"ai_processed"`
	CreatedAt      time.Time `gorm:"autoCreateTime" json:"created_at"`
}

// ==================================================
// AI TRANSCRIPT
// ==================================================

type AITranscript struct {
	ID            uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID      uuid.UUID `gorm:"type:uuid;index" json:"tenant_id"`
	CallID        uuid.UUID `gorm:"type:uuid;index" json:"call_id"`
	RecordingID   *uuid.UUID `gorm:"type:uuid" json:"recording_id"`
	FullText      string     `json:"full_text"`
	Segments      JSONB      `gorm:"type:jsonb;default:'[]'" json:"segments"`
	Language      string     `gorm:"default:'en'" json:"language"`
	ConfidenceScore float64  `gorm:"default:0" json:"confidence_score"`
	WordCount     int        `gorm:"default:0" json:"word_count"`
	Model         string     `gorm:"default:'whisper-1'" json:"model"`
	CreatedAt     time.Time  `gorm:"autoCreateTime" json:"created_at"`
}

// ==================================================
// AI SUMMARY
// ==================================================

type AISummary struct {
	ID                       uuid.UUID   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID                 uuid.UUID   `gorm:"type:uuid;index" json:"tenant_id"`
	CallID                   uuid.UUID   `gorm:"type:uuid;index" json:"call_id"`
	TranscriptID             *uuid.UUID  `gorm:"type:uuid" json:"transcript_id"`
	Summary                  string      `gorm:"not null" json:"summary"`
	ActionItems              JSONB       `gorm:"type:jsonb;default:'[]'" json:"action_items"`
	Keywords                 StringArray `gorm:"type:text[];default:'{}'" json:"keywords"`
	Topics                   JSONB       `gorm:"type:jsonb;default:'[]'" json:"topics"`
	SentimentScore           float64     `gorm:"default:0;check:sentiment_score >= -1 AND sentiment_score <= 1" json:"sentiment_score"`
	SentimentLabel           string      `gorm:"default:'neutral'" json:"sentiment_label"`
	EscalationRisk           float64     `gorm:"default:0;check:escalation_risk >= 0 AND escalation_risk <= 1" json:"escalation_risk"`
	EscalationReasons        JSONB       `gorm:"type:jsonb;default:'[]'" json:"escalation_reasons"`
	ComplianceFlags          JSONB       `gorm:"type:jsonb;default:'[]'" json:"compliance_flags"`
	CustomerSatisfactionScore *float64    `json:"customer_satisfaction_score"`
	Model                    string      `gorm:"default:'gpt-4'" json:"model"`
	TokensUsed               int         `gorm:"default:0" json:"tokens_used"`
	CreatedAt                time.Time   `gorm:"autoCreateTime" json:"created_at"`
}

// ==================================================
// QOS METRIC
// ==================================================

type QoSMetric struct {
	ID               uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID         uuid.UUID `gorm:"type:uuid;index" json:"tenant_id"`
	CallID           uuid.UUID `gorm:"type:uuid;index" json:"call_id"`
	MOSScore         float64   `gorm:"default:0;check:mos_score >= 1 AND mos_score <= 5" json:"mos_score"`
	JitterMs         float64   `gorm:"default:0" json:"jitter_ms"`
	PacketLossPercent float64  `gorm:"default:0" json:"packet_loss_percent"`
	LatencyMs        float64   `gorm:"default:0" json:"latency_ms"`
	RTTMs            float64   `gorm:"default:0" json:"rtt_ms"`
	Codec            string    `json:"codec"`
	BitrateKbps      float64   `gorm:"default:0" json:"bitrate_kbps"`
	Metadata         JSONB     `gorm:"type:jsonb;default:'{}'" json:"metadata"`
	MeasuredAt       time.Time `gorm:"default:now();index" json:"measured_at"`
}

// ==================================================
// NOTIFICATION
// ==================================================

type Notification struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID  uuid.UUID  `gorm:"type:uuid;index" json:"tenant_id"`
	UserID    uuid.UUID  `gorm:"type:uuid;index" json:"user_id"`
	Type      string     `gorm:"not null" json:"type"`
	Title     string     `gorm:"not null" json:"title"`
	Message   string     `gorm:"not null" json:"message"`
	Priority  string     `gorm:"default:'info'" json:"priority"`
	IsRead    bool       `gorm:"default:false;index" json:"is_read"`
	ActionURL string     `json:"action_url"`
	Metadata  JSONB      `gorm:"type:jsonb;default:'{}'" json:"metadata"`
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedAt time.Time  `gorm:"autoCreateTime;index" json:"created_at"`
}

// ==================================================
// ESCALATION FLAG
// ==================================================

type EscalationFlag struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID     uuid.UUID  `gorm:"type:uuid;index" json:"tenant_id"`
	CallID       uuid.UUID  `gorm:"type:uuid;index" json:"call_id"`
	AgentID      *uuid.UUID `gorm:"type:uuid" json:"agent_id"`
	Severity     string     `gorm:"default:'medium';index" json:"severity"`
	Reason       string     `gorm:"not null" json:"reason"`
	AutoDetected bool       `gorm:"default:false" json:"auto_detected"`
	Status       string     `gorm:"default:'open';index" json:"status"`
	ResolvedBy   *uuid.UUID `gorm:"type:uuid" json:"resolved_by"`
	ResolvedAt   *time.Time `json:"resolved_at"`
	Metadata     JSONB      `gorm:"type:jsonb;default:'{}'" json:"metadata"`
	CreatedAt    time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

// ==================================================
// WEBHOOK
// ==================================================

type Webhook struct {
	ID              uuid.UUID  `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID        uuid.UUID  `gorm:"type:uuid;index" json:"tenant_id"`
	URL             string     `gorm:"not null" json:"url"`
	Events          StringArray `gorm:"type:text[];not null;default:'{}'" json:"events"`
	Secret          string     `json:"secret"`
	IsActive        bool       `gorm:"default:true;index" json:"is_active"`
	LastTriggeredAt *time.Time `json:"last_triggered_at"`
	FailureCount    int        `gorm:"default:0" json:"failure_count"`
	CreatedAt       time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

// ==================================================
// BILLING USAGE
// ==================================================

type BillingUsage struct {
	ID               uuid.UUID `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	TenantID         uuid.UUID `gorm:"type:uuid;index" json:"tenant_id"`
	PeriodStart      time.Time `gorm:"not null" json:"period_start"`
	PeriodEnd        time.Time `gorm:"not null" json:"period_end"`
	TotalCalls       int       `gorm:"default:0" json:"total_calls"`
	TotalMinutes     float64   `gorm:"default:0" json:"total_minutes"`
	AITranscriptions int       `gorm:"default:0" json:"ai_transcriptions"`
	AISummaries      int       `gorm:"default:0" json:"ai_summaries"`
	RecordingsStored int       `gorm:"default:0" json:"recordings_stored"`
	StorageUsedMB    float64   `gorm:"default:0" json:"storage_used_mb"`
	CreatedAt        time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt        time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

// ==================================================
// CUSTOM TYPES
// ==================================================

// JSONB is a custom type for JSONB columns.
type JSONB map[string]interface{}

func (j JSONB) Value() (driver.Value, error) {
	if j == nil {
		return "{}", nil
	}
	data, err := json.Marshal(j)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func (j *JSONB) Scan(value interface{}) error {
	if value == nil {
		*j = JSONB{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return nil
	}
	return json.Unmarshal(bytes, j)
}

// StringArray is a custom type for text[] columns.
type StringArray []string

func (s StringArray) Value() (driver.Value, error) {
	if s == nil {
		return "{}", nil
	}
	data, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return string(data), nil
}

func (s *StringArray) Scan(value interface{}) error {
	if value == nil {
		*s = StringArray{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		return nil
	}
	return json.Unmarshal(bytes, s)
}

// ==================================================
// API REQUEST/RESPONSE TYPES
// ==================================================

type PaginationRequest struct {
	Page     int `form:"page" json:"page"`
	PageSize int `form:"page_size" json:"page_size"`
}

func (p *PaginationRequest) Offset() int {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 {
		p.PageSize = 20
	}
	if p.PageSize > 100 {
		p.PageSize = 100
	}
	return (p.Page - 1) * p.PageSize
}

func (p *PaginationRequest) Limit() int {
	if p.PageSize < 1 {
		p.PageSize = 20
	}
	if p.PageSize > 100 {
		p.PageSize = 100
	}
	return p.PageSize
}

type PaginatedResponse struct {
	Data       interface{} `json:"data"`
	Total      int64       `json:"total"`
	Page       int         `json:"page"`
	PageSize   int         `json:"page_size"`
	TotalPages int         `json:"total_pages"`
}

type APIResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   string      `json:"error,omitempty"`
	Message string      `json:"message,omitempty"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type LoginResponse struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresAt    string `json:"expires_at"`
	User         User   `json:"user"`
}

type DialRequest struct {
	To         string `json:"to" binding:"required"`
	AgentID    string `json:"agent_id"`
	CustomerName string `json:"customer_name"`
	CustomerPhone string `json:"customer_phone"`
	QueueName  string `json:"queue_name"`
	Tags       []string `json:"tags"`
}

type CallActionRequest struct {
	TransferTo string `json:"transfer_to"`
	Reason     string `json:"reason"`
}

type CreateWebhookRequest struct {
	URL    string   `json:"url" binding:"required,url"`
	Events []string `json:"events" binding:"required,min=1"`
}

// DashboardStats holds aggregated dashboard metrics.
type DashboardStats struct {
	ActiveCalls    int64   `json:"active_calls"`
	TotalCallsToday int64  `json:"total_calls_today"`
	MissedCalls    int64   `json:"missed_calls"`
	AvgDuration    float64 `json:"avg_duration"`
	AvgWaitTime    float64 `json:"avg_wait_time"`
	AvailableAgents int64  `json:"available_agents"`
	TotalAgents    int64   `json:"total_agents"`
	Escalations    int64   `json:"escalations"`
	AvgSentiment   float64 `json:"avg_sentiment"`
	CallsInQueue   int64   `json:"calls_in_queue"`
}

// AgentPerformance holds agent performance metrics.
type AgentPerformance struct {
	AgentID        uuid.UUID `json:"agent_id"`
	AgentName      string    `json:"agent_name"`
	TotalCalls     int64     `json:"total_calls"`
	AvgHandleTime  float64   `json:"avg_handle_time"`
	ResolutionRate float64   `json:"resolution_rate"`
	CSATScore      float64   `json:"csat_score"`
	ActiveTimeMins int64     `json:"active_time_mins"`
	MissedCalls    int64     `json:"missed_calls"`
	Escalations    int64     `json:"escalations"`
}

// LiveCall represents an active call for real-time dashboards.
type LiveCall struct {
	CallID         uuid.UUID `json:"call_id"`
	AgentID        uuid.UUID `json:"agent_id"`
	AgentName      string    `json:"agent_name"`
	Direction      string    `json:"direction"`
	FromNumber     string    `json:"from_number"`
	ToNumber       string    `json:"to_number"`
	CustomerName   string    `json:"customer_name"`
	Duration       int       `json:"duration"`
	Status         string    `json:"status"`
	QueueName      string    `json:"queue_name"`
}

// WSMessage is the WebSocket message envelope.
type WSMessage struct {
	Type      string      `json:"type"`
	TenantID  string      `json:"tenant_id,omitempty"`
	Payload   interface{} `json:"payload"`
	Timestamp time.Time   `json:"timestamp"`
}
