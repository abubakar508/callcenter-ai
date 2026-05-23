-- CallCenterAI Database Schema
-- Migration 001: Initial Schema

BEGIN;

-- ==================================================
-- TENANTS
-- ==================================================
CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(100) NOT NULL UNIQUE,
    domain VARCHAR(255),
    logo_url TEXT,
    settings JSONB DEFAULT '{}',
    plan VARCHAR(50) DEFAULT 'starter',
    max_agents INTEGER DEFAULT 10,
    max_calls_per_month INTEGER DEFAULT 5000,
    features JSONB DEFAULT '{"ai_summaries": true, "sentiment": true, "recording": true, "analytics": true}',
    status VARCHAR(20) DEFAULT 'active',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_tenants_slug ON tenants(slug);
CREATE INDEX idx_tenants_status ON tenants(status);

-- ==================================================
-- ROLES
-- ==================================================
CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    description TEXT,
    permissions JSONB DEFAULT '[]',
    is_system BOOLEAN DEFAULT false,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    UNIQUE(tenant_id, name)
);

-- ==================================================
-- USERS
-- ==================================================
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    role_id UUID REFERENCES roles(id) ON DELETE SET NULL,
    email VARCHAR(255) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,
    phone VARCHAR(50),
    avatar_url TEXT,
    status VARCHAR(20) DEFAULT 'active',
    last_login_at TIMESTAMP WITH TIME ZONE,
    settings JSONB DEFAULT '{}',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    UNIQUE(tenant_id, email)
);

CREATE INDEX idx_users_tenant ON users(tenant_id);
CREATE INDEX idx_users_email ON users(email);
CREATE INDEX idx_users_status ON users(status);
CREATE INDEX idx_users_role ON users(role_id);

-- ==================================================
-- AGENTS
-- ==================================================
CREATE TABLE agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    user_id UUID REFERENCES users(id) ON DELETE CASCADE UNIQUE,
    extension VARCHAR(20) NOT NULL,
    status VARCHAR(20) DEFAULT 'offline',
    status_changed_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    skills JSONB DEFAULT '[]',
    max_concurrent_calls INTEGER DEFAULT 1,
    wrap_up_time_seconds INTEGER DEFAULT 30,
    team VARCHAR(100),
    location VARCHAR(100),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    UNIQUE(tenant_id, extension)
);

CREATE INDEX idx_agents_tenant ON agents(tenant_id);
CREATE INDEX idx_agents_status ON agents(status);
CREATE INDEX idx_agents_team ON agents(team);

-- ==================================================
-- SIP ACCOUNTS
-- ==================================================
CREATE TABLE sip_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    agent_id UUID REFERENCES agents(id) ON DELETE CASCADE,
    username VARCHAR(100) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    domain VARCHAR(255) DEFAULT 'callcenter-ai.local',
    sip_server VARCHAR(255) DEFAULT 'freeswitch',
    sip_port INTEGER DEFAULT 5060,
    ws_port INTEGER DEFAULT 5066,
    transport VARCHAR(10) DEFAULT 'ws',
    registered BOOLEAN DEFAULT false,
    last_registered_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    UNIQUE(tenant_id, username)
);

CREATE INDEX idx_sip_tenant ON sip_accounts(tenant_id);
CREATE INDEX idx_sip_agent ON sip_accounts(agent_id);

-- ==================================================
-- CALLS
-- ==================================================
CREATE TABLE calls (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    agent_id UUID REFERENCES agents(id) ON DELETE SET NULL,
    direction VARCHAR(10) NOT NULL CHECK (direction IN ('inbound', 'outbound')),
    status VARCHAR(20) DEFAULT 'ringing',
    from_number VARCHAR(50),
    to_number VARCHAR(50),
    from_name VARCHAR(255),
    to_name VARCHAR(255),
    queue_name VARCHAR(100),
    tags TEXT[] DEFAULT '{}',
    notes TEXT,
    duration_seconds INTEGER DEFAULT 0,
    wait_time_seconds INTEGER DEFAULT 0,
    talk_time_seconds INTEGER DEFAULT 0,
    hold_time_seconds INTEGER DEFAULT 0,
    started_at TIMESTAMP WITH TIME ZONE,
    answered_at TIMESTAMP WITH TIME ZONE,
    ended_at TIMESTAMP WITH TIME ZONE,
    transferred_to VARCHAR(50),
    transferred_at TIMESTAMP WITH TIME ZONE,
    sip_call_id VARCHAR(255),
    freeswitch_uuid VARCHAR(255),
    recording_enabled BOOLEAN DEFAULT true,
    customer_phone VARCHAR(50),
    customer_name VARCHAR(255),
    resolution VARCHAR(50),
    is_escalated BOOLEAN DEFAULT false,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_calls_tenant ON calls(tenant_id);
CREATE INDEX idx_calls_agent ON calls(agent_id);
CREATE INDEX idx_calls_status ON calls(status);
CREATE INDEX idx_calls_direction ON calls(direction);
CREATE INDEX idx_calls_started ON calls(started_at);
CREATE INDEX idx_calls_ended ON calls(ended_at);
CREATE INDEX idx_calls_tags ON calls USING GIN(tags);
CREATE INDEX idx_calls_sip_call_id ON calls(sip_call_id);
CREATE INDEX idx_calls_is_escalated ON calls(is_escalated) WHERE is_escalated = true;

-- ==================================================
-- CALL EVENTS
-- ==================================================
CREATE TABLE call_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    call_id UUID REFERENCES calls(id) ON DELETE CASCADE,
    event_type VARCHAR(50) NOT NULL,
    event_data JSONB DEFAULT '{}',
    agent_id UUID REFERENCES agents(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_call_events_call ON call_events(call_id);
CREATE INDEX idx_call_events_type ON call_events(event_type);
CREATE INDEX idx_call_events_created ON call_events(created_at);

-- ==================================================
-- RECORDINGS
-- ==================================================
CREATE TABLE recordings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    call_id UUID REFERENCES calls(id) ON DELETE CASCADE,
    file_path TEXT NOT NULL,
    file_size_bytes BIGINT DEFAULT 0,
    duration_seconds INTEGER DEFAULT 0,
    format VARCHAR(10) DEFAULT 'wav',
    sample_rate INTEGER DEFAULT 8000,
    channels INTEGER DEFAULT 1,
    storage_type VARCHAR(20) DEFAULT 'local',
    metadata JSONB DEFAULT '{}',
    ai_processed BOOLEAN DEFAULT false,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_recordings_tenant ON recordings(tenant_id);
CREATE INDEX idx_recordings_call ON recordings(call_id);
CREATE INDEX idx_recordings_processed ON recordings(ai_processed) WHERE ai_processed = false;

-- ==================================================
-- AI TRANSCRIPTS
-- ==================================================
CREATE TABLE ai_transcripts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    call_id UUID REFERENCES calls(id) ON DELETE CASCADE,
    recording_id UUID REFERENCES recordings(id) ON DELETE SET NULL,
    full_text TEXT,
    segments JSONB DEFAULT '[]',
    language VARCHAR(10) DEFAULT 'en',
    confidence_score FLOAT DEFAULT 0,
    word_count INTEGER DEFAULT 0,
    model VARCHAR(50) DEFAULT 'whisper-1',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_transcripts_tenant ON ai_transcripts(tenant_id);
CREATE INDEX idx_transcripts_call ON ai_transcripts(call_id);

-- Full-text search index
CREATE INDEX idx_transcripts_search ON ai_transcripts USING GIN(to_tsvector('english', COALESCE(full_text, '')));

-- ==================================================
-- AI SUMMARIES
-- ==================================================
CREATE TABLE ai_summaries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    call_id UUID REFERENCES calls(id) ON DELETE CASCADE,
    transcript_id UUID REFERENCES ai_transcripts(id) ON DELETE SET NULL,
    summary TEXT NOT NULL,
    action_items JSONB DEFAULT '[]',
    keywords TEXT[] DEFAULT '{}',
    topics JSONB DEFAULT '[]',
    sentiment_score FLOAT DEFAULT 0 CHECK (sentiment_score >= -1 AND sentiment_score <= 1),
    sentiment_label VARCHAR(20) DEFAULT 'neutral',
    escalation_risk FLOAT DEFAULT 0 CHECK (escalation_risk >= 0 AND escalation_risk <= 1),
    escalation_reasons JSONB DEFAULT '[]',
    compliance_flags JSONB DEFAULT '[]',
    customer_satisfaction_score FLOAT,
    model VARCHAR(50) DEFAULT 'gpt-4',
    tokens_used INTEGER DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_summaries_tenant ON ai_summaries(tenant_id);
CREATE INDEX idx_summaries_call ON ai_summaries(call_id);
CREATE INDEX idx_summaries_sentiment ON ai_summaries(sentiment_label);
CREATE INDEX idx_summaries_escalation ON ai_summaries(escalation_risk) WHERE escalation_risk > 0.7;

-- ==================================================
-- QOS METRICS
-- ==================================================
CREATE TABLE qos_metrics (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    call_id UUID REFERENCES calls(id) ON DELETE CASCADE,
    mos_score FLOAT DEFAULT 0 CHECK (mos_score >= 1 AND mos_score <= 5),
    jitter_ms FLOAT DEFAULT 0,
    packet_loss_percent FLOAT DEFAULT 0 CHECK (packet_loss_percent >= 0 AND packet_loss_percent <= 100),
    latency_ms FLOAT DEFAULT 0,
    rtt_ms FLOAT DEFAULT 0,
    codec VARCHAR(50),
    bitrate_kbps FLOAT DEFAULT 0,
    metadata JSONB DEFAULT '{}',
    measured_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_qos_tenant ON qos_metrics(tenant_id);
CREATE INDEX idx_qos_call ON qos_metrics(call_id);
CREATE INDEX idx_qos_measured ON qos_metrics(measured_at);

-- ==================================================
-- NOTIFICATIONS
-- ==================================================
CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    type VARCHAR(50) NOT NULL,
    title VARCHAR(255) NOT NULL,
    message TEXT NOT NULL,
    priority VARCHAR(20) DEFAULT 'info',
    is_read BOOLEAN DEFAULT false,
    action_url TEXT,
    metadata JSONB DEFAULT '{}',
    expires_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_notifications_user ON notifications(user_id);
CREATE INDEX idx_notifications_tenant ON notifications(tenant_id);
CREATE INDEX idx_notifications_read ON notifications(is_read) WHERE is_read = false;
CREATE INDEX idx_notifications_created ON notifications(created_at);

-- ==================================================
-- ESCALATION FLAGS
-- ==================================================
CREATE TABLE escalation_flags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    call_id UUID REFERENCES calls(id) ON DELETE CASCADE,
    agent_id UUID REFERENCES agents(id) ON DELETE SET NULL,
    severity VARCHAR(20) DEFAULT 'medium',
    reason TEXT NOT NULL,
    auto_detected BOOLEAN DEFAULT false,
    status VARCHAR(20) DEFAULT 'open',
    resolved_by UUID REFERENCES users(id) ON DELETE SET NULL,
    resolved_at TIMESTAMP WITH TIME ZONE,
    metadata JSONB DEFAULT '{}',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_escalations_tenant ON escalation_flags(tenant_id);
CREATE INDEX idx_escalations_call ON escalation_flags(call_id);
CREATE INDEX idx_escalations_status ON escalation_flags(status);
CREATE INDEX idx_escalations_severity ON escalation_flags(severity);

-- ==================================================
-- WEBSOCKET SESSIONS
-- ==================================================
CREATE TABLE websocket_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    connection_id VARCHAR(255) NOT NULL,
    channels TEXT[] DEFAULT '{}',
    ip_address VARCHAR(50),
    user_agent TEXT,
    connected_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    disconnected_at TIMESTAMP WITH TIME ZONE,
    UNIQUE(connection_id)
);

CREATE INDEX idx_ws_sessions_user ON websocket_sessions(user_id);
CREATE INDEX idx_ws_sessions_tenant ON websocket_sessions(tenant_id);

-- ==================================================
-- WEBHOOKS
-- ==================================================
CREATE TABLE webhooks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    url TEXT NOT NULL,
    events TEXT[] NOT NULL DEFAULT '{}',
    secret VARCHAR(255),
    is_active BOOLEAN DEFAULT true,
    last_triggered_at TIMESTAMP WITH TIME ZONE,
    failure_count INTEGER DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE INDEX idx_webhooks_tenant ON webhooks(tenant_id);
CREATE INDEX idx_webhooks_active ON webhooks(is_active) WHERE is_active = true;

-- ==================================================
-- BILLING (foundations)
-- ==================================================
CREATE TABLE billing_usage (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    period_start DATE NOT NULL,
    period_end DATE NOT NULL,
    total_calls INTEGER DEFAULT 0,
    total_minutes FLOAT DEFAULT 0,
    ai_transcriptions INTEGER DEFAULT 0,
    ai_summaries INTEGER DEFAULT 0,
    recordings_stored INTEGER DEFAULT 0,
    storage_used_mb FLOAT DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    UNIQUE(tenant_id, period_start)
);

CREATE INDEX idx_billing_tenant ON billing_usage(tenant_id);

-- ==================================================
-- SEED DATA
-- ==================================================

-- Default tenant: Acme Corp
INSERT INTO tenants (id, name, slug, domain, plan, max_agents, max_calls_per_month) VALUES
    ('00000000-0000-0000-0000-000000000001', 'CallCenterAI Platform', 'platform', 'platform.callcenter-ai.local', 'enterprise', 1000, 1000000),
    ('00000000-0000-0000-0000-000000000002', 'Acme Corp', 'acme', 'acme.callcenter-ai.local', 'professional', 50, 50000);

-- System roles
INSERT INTO roles (id, tenant_id, name, description, permissions, is_system) VALUES
    ('00000000-0000-0000-0000-000000000010', '00000000-0000-0000-0000-000000000001', 'super_admin', 'Platform Super Admin', '["*"]', true),
    ('00000000-0000-0000-0000-000000000011', '00000000-0000-0000-0000-000000000002', 'admin', 'Tenant Administrator', '["calls:*","agents:*","analytics:read","recordings:*","settings:*","users:*","webhooks:*"]', true),
    ('00000000-0000-0000-0000-000000000012', '00000000-0000-0000-0000-000000000002', 'supervisor', 'Call Center Supervisor', '["calls:*","agents:read","analytics:read","recordings:read"]', true),
    ('00000000-0000-0000-0000-000000000013', '00000000-0000-0000-0000-000000000002', 'agent', 'Call Center Agent', '["calls:own","recordings:own","analytics:own"]', true);

-- Default users (passwords are bcrypt hashed "admin123", "tenant123", "agent123")
-- Using pre-generated bcrypt hashes
INSERT INTO users (id, tenant_id, role_id, email, password_hash, first_name, last_name, phone, status) VALUES
    ('00000000-0000-0000-0000-000000000020', '00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000010', 'admin@callcenter-ai.local', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', 'System', 'Admin', '+1234567890', 'active'),
    ('00000000-0000-0000-0000-000000000021', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000011', 'tenant@acme.com', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', 'John', 'Smith', '+1234567891', 'active'),
    ('00000000-0000-0000-0000-000000000022', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000013', 'agent@acme.com', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', 'Jane', 'Doe', '+1234567892', 'active'),
    ('00000000-0000-0000-0000-000000000023', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000013', 'agent2@acme.com', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', 'Bob', 'Wilson', '+1234567893', 'active'),
    ('00000000-0000-0000-0000-000000000024', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000012', 'supervisor@acme.com', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', 'Sarah', 'Johnson', '+1234567894', 'active');

-- Default agents
INSERT INTO agents (id, tenant_id, user_id, extension, status, skills, team, location) VALUES
    ('00000000-0000-0000-0000-000000000030', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000022', '1001', 'available', '["sales","support"]', 'Team Alpha', 'Remote'),
    ('00000000-0000-0000-0000-000000000031', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000023', '1002', 'offline', '["billing","support"]', 'Team Alpha', 'NYC'),
    ('00000000-0000-0000-0000-000000000032', '00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000024', '1003', 'available', '["technical","escalation"]', 'Team Beta', 'Remote');

-- SIP accounts for agents
INSERT INTO sip_accounts (tenant_id, agent_id, username, password_hash, domain) VALUES
    ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000030', '1001', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', 'callcenter-ai.local'),
    ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000031', '1002', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', 'callcenter-ai.local'),
    ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000032', '1003', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', 'callcenter-ai.local');

COMMIT;
