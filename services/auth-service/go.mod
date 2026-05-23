module github.com/abubakar508/callcenter-ai/services/auth-service

go 1.26.1

require (
	github.com/abubakar508/callcenter-ai/packages/shared-go v0.0.0
	github.com/gin-gonic/gin v1.10.0
	github.com/google/uuid v1.6.0
	golang.org/x/crypto v0.31.0
	gorm.io/gorm v1.25.12
)

replace github.com/abubakar508/callcenter-ai/packages/shared-go => ../../packages/shared-go
