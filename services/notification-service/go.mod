module github.com/abubakar508/callcenter-ai/services/notification-service

go 1.26.1

require (
	github.com/abubakar508/callcenter-ai/packages/shared-go v0.0.0
	github.com/gin-gonic/gin v1.10.0
	github.com/google/uuid v1.6.0
	github.com/nats-io/nats.go v1.37.0
	gorm.io/gorm v1.25.12
)

replace github.com/abubakar508/callcenter-ai/packages/shared-go => ../../packages/shared-go
