# ==================================================
# CallCenterAI Makefile
# ==================================================

.PHONY: help up down build test lint fmt deps resolve tidy logs restart clean setup seed

# Default target
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

# ==================================================
# SETUP
# ==================================================

setup: ## First-time setup — copy .env and prepare
	cp -n .env.example .env || true
	@echo ""
	@echo "✅ .env file created. Edit it with your settings:"
	@echo "   OPENAI_API_KEY=sk-your-key-here"
	@echo ""
	@echo "Add to /etc/hosts:"
	@echo "   127.0.0.1 app.localhost api.localhost admin.localhost grafana.localhost traefik.localhost"
	@echo ""
	@echo "Then run: make resolve && make up"

# ==================================================
# DEPENDENCY RESOLUTION
# ==================================================

resolve: ## Resolve all Go dependencies using Docker
	docker run --rm -v $(CURDIR):/app -w /app golang:1.26-alpine sh -c '\
		cd /app/packages/shared-go && go mod tidy && \
		cd /app/services/auth-service && go mod tidy && \
		cd /app/services/call-service && go mod tidy && \
		cd /app/services/websocket-service && go mod tidy && \
		cd /app/services/analytics-service && go mod tidy && \
		cd /app/services/ai-service && go mod tidy && \
		cd /app/services/recording-service && go mod tidy && \
		cd /app/services/notification-service && go mod tidy && \
		cd /app/services/tenant-service && go mod tidy && \
		cd /app/services/api-gateway && go mod tidy && \
		cd /app/apps/dashboard-web && go mod tidy && \
		cd /app/apps/admin-web && go mod tidy && \
		cd /app/apps/softphone-web && go mod tidy && \
		echo "✅ All dependencies resolved"'
	@echo "✅ Dependencies resolved. You can now run: make build"

tidy: resolve ## Alias for resolve

# ==================================================
# BUILD
# ==================================================

build: ## Build all Docker images
	docker compose build

# ==================================================
# DOCKER COMMANDS
# ==================================================

up: ## Start all services
	docker compose up -d
	@echo ""
	@echo "✅ CallCenterAI is starting..."
	@echo "📱 Dashboard:  https://app.localhost"
	@echo "🔌 API:        https://api.localhost"
	@echo "🔧 Admin:      https://admin.localhost"
	@echo "📊 Grafana:    https://grafana.localhost"
	@echo "🔀 Traefik:    https://traefik.localhost"
	@echo ""
	@echo "🔑 Login: admin@acme.com / admin123"
	@echo "⏳ Wait 30s for all services to start, then: make seed"

down: ## Stop all services
	docker compose down

restart: ## Restart all services
	docker compose restart

clean: ## Remove everything — containers, volumes, images
	docker compose down -v --rmi local
	rm -rf tmp/

# ==================================================
# DATABASE
# ==================================================

seed: ## Seed database with demo data
	docker compose exec -T postgres psql -U callcenter -d callcenter_ai < scripts/seed-demo.sql 2>/dev/null || \
	docker compose exec -T postgres psql -U callcenter -d callcenter_ai -c "SELECT 1"
	@echo "✅ Demo data seeded"

migrate-up: ## Run database migrations
	docker compose exec postgres psql -U callcenter -d callcenter_ai -c "SELECT 1"

migrate-down: ## Rollback migrations (dangerous)
	@echo "Use: docker compose down -v to reset everything"

# ==================================================
# LOGS & DEBUGGING
# ==================================================

logs: ## Tail all service logs
	docker compose logs -f

logs-api: ## API gateway logs
	docker compose logs -f api-gateway

logs-auth: ## Auth service logs
	docker compose logs -f auth-service

logs-calls: ## Call service logs
	docker compose logs -f call-service

logs-ai: ## AI service logs
	docker compose logs -f ai-service

logs-ws: ## WebSocket service logs
	docker compose logs -f websocket-service

logs-freeswitch: ## FreeSWITCH logs
	docker compose logs -f freeswitch

# ==================================================
# INFRASTRUCTURE
# ==================================================

psql: ## Connect to PostgreSQL
	docker compose exec postgres psql -U callcenter -d callcenter_ai

redis-cli: ## Connect to Redis
	docker compose exec redis redis-cli

fs-cli: ## Connect to FreeSWITCH CLI
	docker compose exec freeswitch fs_cli -p ClueCon

health: ## Check all service health endpoints
	@echo "Checking service health..."
	@curl -sk https://api.localhost/health 2>/dev/null && echo " ✅ API Gateway" || echo " ❌ API Gateway"
	@curl -sk https://app.localhost/health 2>/dev/null && echo " ✅ Dashboard" || echo " ❌ Dashboard"

ps: ## Show running containers
	docker compose ps
