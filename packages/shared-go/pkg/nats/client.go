package nats

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/models"
	"github.com/google/uuid"

	natsio "github.com/nats-io/nats.go"
)

const (
	SubjectCallCreated   = "calls.created"
	SubjectCallUpdated   = "calls.updated"
	SubjectCallEnded     = "calls.ended"
	SubjectCallMissed    = "calls.missed"
	SubjectCallEscalated = "calls.escalated"

	SubjectAgentStatusChanged = "agents.status_changed"
	SubjectAgentCallAssigned  = "agents.call_assigned"

	SubjectRecordingReady     = "recordings.ready"
	SubjectRecordingProcessed = "recordings.processed"

	SubjectAITranscriptionRequest = "ai.transcription.request"
	SubjectAITranscriptionDone    = "ai.transcription.done"
	SubjectAISummaryRequest       = "ai.summary.request"
	SubjectAISummaryDone          = "ai.summary.done"

	SubjectNotificationSend = "notifications.send"
	SubjectWebhookFire      = "webhooks.fire"

	SubjectEscalationCreated = "escalations.created"
	SubjectEscalationUpdated = "escalations.updated"

	SubjectQoSReport = "qos.report"
)

// Event represents a NATS event message.
type Event struct {
	ID        string          `json:"id"`
	Subject   string          `json:"subject"`
	TenantID  uuid.UUID       `json:"tenant_id"`
	Timestamp time.Time       `json:"timestamp"`
	Payload   json.RawMessage `json:"payload"`
}

// NewEvent creates a new NATS event.
func NewEvent(subject string, tenantID uuid.UUID, payload interface{}) (*Event, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal event payload: %w", err)
	}
	return &Event{
		ID:        uuid.New().String(),
		Subject:   subject,
		TenantID:  tenantID,
		Timestamp: time.Now(),
		Payload:   data,
	}, nil
}

// PublishEvent publishes an event to NATS using the proper alias type.
func PublishEvent(nc *natsio.Conn, subject string, tenantID uuid.UUID, payload interface{}) error {
	evt, err := NewEvent(subject, tenantID, payload)
	if err != nil {
		return err
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}
	return nc.Publish(subject, data)
}

// PublishWSMessage publishes a message for websocket delivery via NATS.
func PublishWSMessage(nc *natsio.Conn, tenantID uuid.UUID, msg *models.WSMessage) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal WS message: %w", err)
	}
	subject := fmt.Sprintf("ws.tenant.%s", tenantID)
	return nc.Publish(subject, data)
}
