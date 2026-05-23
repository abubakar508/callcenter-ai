module github.com/abubakar508/callcenter-ai/services/websocket-service

go 1.26.1

require (
	github.com/abubakar508/callcenter-ai/packages/shared-go v0.0.0
	github.com/gin-gonic/gin v1.10.0
	github.com/google/uuid v1.6.0
	github.com/gorilla/websocket v1.5.3
	github.com/nats-io/nats.go v1.37.0
)

replace github.com/abubakar508/callcenter-ai/packages/shared-go => ../../packages/shared-go
