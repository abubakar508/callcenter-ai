#!/bin/bash
# CallCenterAI Startup Script
set -e

echo "🚀 CallCenterAI - Starting Platform..."
echo ""

# Check Docker
if ! command -v docker &> /dev/null; then
    echo "❌ Docker is not installed"
    exit 1
fi

if ! docker compose version &> /dev/null; then
    echo "❌ Docker Compose v2 is required"
    exit 1
fi

# Create .env if not exists
if [ ! -f .env ]; then
    echo "📝 Creating .env from .env.example..."
    cp .env.example .env
    echo "⚠️  Edit .env with your OpenAI API key: OPENAI_API_KEY=sk-..."
fi

# Add hosts entries (macOS/Linux)
echo ""
echo "📋 Ensure these entries are in /etc/hosts:"
echo "   127.0.0.1 app.localhost api.localhost admin.localhost grafana.localhost traefik.localhost"
echo ""

# Start infrastructure first
echo "📦 Starting infrastructure..."
docker compose up -d postgres redis nats
echo "⏳ Waiting for infrastructure to be ready..."
sleep 10

# Start all services
echo "🔧 Starting all services..."
docker compose up -d

echo ""
echo "⏳ Waiting for services to start..."
sleep 15

echo ""
echo "✅ CallCenterAI is running!"
echo ""
echo "📱 Dashboard:   https://app.localhost"
echo "🔌 API Gateway: https://api.localhost"
echo "🔧 Admin Panel: https://admin.localhost"
echo "📊 Grafana:     https://grafana.localhost"
echo "🔀 Traefik:     https://traefik.localhost"
echo ""
echo "🔑 Default Login: admin@acme.com / admin123"
echo ""
echo "📖 Run 'make logs' to tail all service logs"
