# CallCenterAI

<div align="center">

# 📞 CallCenterAI

### AI-Powered Customer Call Operations Platform

*A production-grade SaaS platform for managing customer support calls, analyzing agent performance,
monitoring call quality, and generating AI-powered insights.*

[![Go](https://img.shields.io/badge/Go-1.24-00ADD8?style=flat&logo=go)](https://go.dev/)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat&logo=docker)](https://www.docker.com/)

</div>

---

## 🚀 Quick Start (One Command)

### Prerequisites

| Requirement | Version |
|-------------|---------|
| **Docker** | 20.10+ |
| **Docker Compose** | v2+ |
| **RAM** | 8GB minimum |
| **Disk** | 5GB free |

### Step-by-Step Setup

```bash
# 1. Clone the repository
git clone https://github.com/abubakar508/callcenter-ai.git
cd callcenter-ai

# 2. Create environment file
cp .env.example .env

# 3. Edit .env — set your OpenAI API key (optional for demo mode)
# OPENAI_API_KEY=sk-your-key-here

# 4. Add hosts entries (macOS/Linux)
echo "127.0.0.1 app.localhost api.localhost admin.localhost grafana.localhost traefik.localhost" | sudo tee -a /etc/hosts

# 5. Resolve Go dependencies (uses Docker — no Go install needed)
make resolve

# 6. Build and start everything
make build
make up

# 7. Wait 30 seconds for services to start, then seed demo data
make seed

# 8. Open in browser
open https://app.localhost
```

### Access the Platform

| Service | URL | Purpose |
|---------|-----|---------|
| **Dashboard** | https://app.localhost | Main user interface |
| **API Gateway** | https://api.localhost | REST API endpoints |
| **Admin Panel** | https://admin.localhost | Platform administration |
| **Grafana** | https://grafana.localhost | Monitoring dashboards |
| **Traefik** | https://traefik.localhost | Reverse proxy dashboard |

### Default Login Credentials

| Role | Email | Password |
|------|-------|----------|
| **Tenant Admin** | admin@acme.com | admin123 |
| **Agent** | agent@acme.com | agent123 |
| **Supervisor** | supervisor@acme.com | admin123 |
| **Super Admin** | admin@callcenter-ai.local | admin123 |

---

## 🏗 Architecture

```
┌─────────────────────────────────────────────────────────┐
│                     Traefik (Reverse Proxy)              │
│  app.localhost │ api.localhost │ admin.localhost │ ws    │
└──────┬───────────────┬──────────────────┬───────────────┘
       │               │                  │
┌──────▼──────┐ ┌──────▼──────┐  ┌───────▼───────┐
│ Dashboard   │ │ API Gateway │  │ Softphone UI  │
│ (HTMX/Go)   │ │ (Go/Gin)    │  │ (SIP.js/WS)   │
└─────────────┘ └──────┬──────┘  └───────────────┘
                       │
        ┌──────────┬───┼────────┬──────────────┐
        │          │   │        │              │
   ┌────▼───┐ ┌───▼──┐ ┌▼────┐ ┌▼────────┐ ┌──▼──────┐
   │  Auth  │ │ Call │ │ WS  │ │   AI    │ │Analytics│
   │  Svc   │ │ Svc  │ │ Svc │ │  Svc    │ │  Svc    │
   └────────┘ └──────┘ └─────┘ └─────────┘ └─────────┘
        │          │       │        │            │
   ┌────▼──────────▼───────▼────────▼────────────▼───┐
   │  PostgreSQL  │  Redis  │  NATS  │  FreeSWITCH   │
   └──────────────┴─────────┴────────┴───────────────┘
```

---

## 📂 Project Structure

```
callcenter-ai/
├── apps/                        # Frontend applications (Go + HTMX)
│   ├── dashboard-web/           # Main dashboard UI
│   │   ├── cmd/main.go          # Go server with embedded templates
│   │   ├── templates/           # HTML templates (Go templates + HTMX + Alpine.js)
│   │   └── Dockerfile
│   ├── admin-web/               # Admin panel
│   └── softphone-web/           # Browser softphone (SIP.js)
│
├── services/                    # Backend microservices (Go)
│   ├── api-gateway/             # API routing & reverse proxy
│   ├── auth-service/            # JWT auth, RBAC, users
│   ├── call-service/            # Call operations, FreeSWITCH integration
│   ├── websocket-service/       # Real-time WebSocket hub
│   ├── analytics-service/       # Metrics & analytics engine
│   ├── ai-service/              # OpenAI integration (summaries, sentiment)
│   ├── recording-service/       # Call recording management
│   ├── notification-service/    # Notifications & escalation alerts
│   └── tenant-service/          # Multi-tenant management
│
├── packages/
│   └── shared-go/               # Shared Go library
│       └── pkg/
│           ├── auth/            # JWT token generation & validation
│           ├── config/          # Configuration loading
│           ├── database/        # PostgreSQL connection
│           ├── errors/          # Error types
│           ├── logger/          # Structured logging (Zap)
│           ├── middleware/       # Gin middleware (auth, CORS, RBAC)
│           ├── models/          # All data models & API types
│           └── nats/            # NATS event publishing helpers
│
├── infrastructure/              # Configuration files
│   ├── postgres/migrations/     # Database schema & seed data
│   ├── prometheus/              # Metrics collection config
│   ├── grafana/                 # Dashboards & datasources
│   ├── freeswitch/              # FreeSWITCH SIP profile
│   └── traefik/                 # Reverse proxy config
│
├── scripts/                     # Utility scripts
├── docker-compose.yml           # Full stack orchestration
├── Makefile                     # Build & run commands
└── go.work                      # Go workspace file
```

---

## 🔧 All Makefile Commands

```bash
make help          # Show all available commands
make setup         # First-time setup (copy .env)
make resolve       # Resolve all Go dependencies (uses Docker)
make build         # Build all Docker images
make up            # Start all services
make down          # Stop all services
make seed          # Seed demo data into database
make logs          # Tail all logs
make health        # Check service health
make ps            # Show running containers
make psql          # Connect to PostgreSQL
make redis-cli     # Connect to Redis
make clean         # Remove everything
```

---

## 🐛 Troubleshooting

### Services won't start
```bash
make down
make build
make up
make logs           # Check for errors
```

### Database not ready
```bash
docker compose exec postgres pg_isready -U callcenter
# If not ready, restart:
docker compose restart postgres
```

### Dependency errors
```bash
make resolve        # Re-resolve all Go dependencies
make build          # Rebuild all images
```

### Port conflicts
```bash
# Check what's using a port
lsof -i :80
lsof -i :5432

# Change ports in .env file
```

### FreeSWITCH not connecting
```bash
docker compose logs freeswitch
docker compose exec freeswitch fs_cli -p ClueCon -x "sofia status"
```

---

## 📊 Monitoring

### Grafana Dashboards

1. Open https://grafana.localhost
2. Login: **admin** / **admin**
3. Pre-configured dashboards:
   - Call Center Operations
   - System Health

### Prometheus Metrics

All services expose health and metrics endpoints:

```bash
curl https://api.localhost/health
curl https://api.localhost/metrics
```

---

## 🤖 AI Features

The platform works in **demo mode** without an OpenAI API key. With a key set in `.env`:

- **Call Transcription** — Whisper API speech-to-text
- **AI Summaries** — GPT-4 generated call summaries
- **Sentiment Analysis** — Customer sentiment scoring
- **Escalation Detection** — Automatic escalation flagging
- **Action Items** — Extracted follow-up tasks
- **Compliance Flagging** — Regulatory compliance checks

### AI API Endpoints

```bash
# Trigger AI processing for a call
curl -X POST https://api.localhost/api/v1/ai/process/{call_id} \
  -H "Authorization: Bearer $TOKEN"

# Get AI summary
curl https://api.localhost/api/v1/ai/summary/{call_id} \
  -H "Authorization: Bearer $TOKEN"
```

---

## 📞 Softphone & SIP Testing

### Browser Softphone

1. Open https://app.localhost/softphone
2. Enter SIP credentials (e.g., username: 1001, password: any)
3. Click **Connect**
4. Dial a number or extension
5. Use mute, hold, and transfer controls

### SIP.js Integration

The softphone connects to FreeSWITCH via WebSocket:

```javascript
const ua = new SIP.Web.SimpleUser({
    uri: 'sip:1001@callcenter-ai.local',
    transportOptions: {
        wsServers: ['ws://localhost:5066']
    },
    authorizationUsername: '1001',
    authorizationPassword: 'password'
});
```

---

## 🔌 API Reference

### Authentication
```
POST   /api/v1/auth/login       # Login with email/password
POST   /api/v1/auth/refresh     # Refresh access token
POST   /api/v1/auth/logout      # Logout
GET    /api/v1/auth/me           # Get current user
```

### Calls
```
GET    /api/v1/calls             # List calls (paginated)
GET    /api/v1/calls/active      # Get active live calls
GET    /api/v1/calls/:id         # Get call details
POST   /api/v1/calls/dial        # Initiate an outbound call
POST   /api/v1/calls/:id/end     # End a call
POST   /api/v1/calls/:id/hold    # Put call on hold
POST   /api/v1/calls/:id/unhold  # Resume call from hold
POST   /api/v1/calls/:id/transfer # Transfer call
```

### Agents
```
GET    /api/v1/agents            # List agents
GET    /api/v1/agents/:id        # Get agent details
PUT    /api/v1/agents/:id/status # Update agent status
GET    /api/v1/agents/:id/performance # Agent performance metrics
```

### AI
```
POST   /api/v1/ai/process/:call_id   # Run full AI pipeline
POST   /api/v1/ai/transcribe/:call_id # Transcribe recording
POST   /api/v1/ai/summarize/:call_id  # Generate summary
GET    /api/v1/ai/summary/:call_id    # Get existing summary
GET    /api/v1/ai/sentiment/:call_id  # Get sentiment score
GET    /api/v1/ai/transcript/:call_id # Get transcript
```

### Analytics
```
GET    /api/v1/analytics/dashboard   # Dashboard KPIs
GET    /api/v1/analytics/team        # Team performance
GET    /api/v1/analytics/agent/:id   # Agent analytics
GET    /api/v1/analytics/qos         # Quality of Service metrics
GET    /api/v1/analytics/escalations # Escalation analytics
```

### Recordings
```
GET    /api/v1/recordings        # List recordings
GET    /api/v1/recordings/:id    # Get recording metadata
GET    /api/v1/recordings/:id/play # Stream recording audio
DELETE /api/v1/recordings/:id    # Delete recording
```

---

## 🏭 Production Deployment

### Recommended Infrastructure

- **Kubernetes** with Helm charts
- **AWS RDS** for PostgreSQL
- **AWS ElastiCache** for Redis
- **NATS** managed cluster
- **S3** for recording storage
- **CloudFront** for CDN

### Security Checklist

- [ ] Change all default passwords
- [ ] Set strong JWT_SECRET (64+ chars)
- [ ] Enable TLS/SSL certificates
- [ ] Configure firewall rules
- [ ] Enable audit logging
- [ ] Set up rate limiting
- [ ] Configure CSP headers
- [ ] Enable database encryption at rest

---

<div align="center">
Built with ❤️ using Go, HTMX, Alpine.js, FreeSWITCH, and OpenAI
</div>
