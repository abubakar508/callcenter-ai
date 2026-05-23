package middleware

import (
	"net/http"
	"strings"

	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/auth"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	// Context keys
	ContextKeyUserID   = "user_id"
	ContextKeyTenantID = "tenant_id"
	ContextKeyRole     = "role"
	ContextKeyRoleID   = "role_id"
	ContextKeyEmail    = "email"
	ContextKeyClaims   = "claims"
)

// AuthRequired is middleware that validates JWT tokens.
func AuthRequired(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			// Also check cookie
			if cookie, err := c.Cookie("token"); err == nil && cookie != "" {
				authHeader = "Bearer " + cookie
			}
		}

		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, models.APIResponse{
				Success: false,
				Error:   "Authorization header required",
			})
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, models.APIResponse{
				Success: false,
				Error:   "Invalid authorization format",
			})
			return
		}

		claims, err := auth.ValidateToken(parts[1], jwtSecret)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, models.APIResponse{
				Success: false,
				Error:   "Invalid or expired token",
			})
			return
		}

		// Set context values
		c.Set(ContextKeyUserID, claims.UserID)
		c.Set(ContextKeyTenantID, claims.TenantID)
		c.Set(ContextKeyRole, claims.Role)
		c.Set(ContextKeyEmail, claims.Email)
		c.Set(ContextKeyClaims, claims)

		c.Next()
	}
}

// TenantRequired ensures the user belongs to a tenant.
func TenantRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, exists := c.Get(ContextKeyTenantID)
		if !exists {
			c.AbortWithStatusJSON(http.StatusForbidden, models.APIResponse{
				Success: false,
				Error:   "Tenant context required",
			})
			return
		}

		tenantUUID, ok := tenantID.(uuid.UUID)
		if !ok || tenantUUID.String() == "00000000-0000-0000-0000-000000000001" {
			// Platform admin can access all tenants
			c.Next()
			return
		}

		c.Next()
	}
}

// RoleRequired checks for specific role.
func RoleRequired(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRole, exists := c.Get(ContextKeyRole)
		if !exists {
			c.AbortWithStatusJSON(http.StatusForbidden, models.APIResponse{
				Success: false,
				Error:   "Role not found in context",
			})
			return
		}

		roleStr, ok := userRole.(string)
		if !ok {
			c.AbortWithStatusJSON(http.StatusForbidden, models.APIResponse{
				Success: false,
				Error:   "Invalid role type",
			})
			return
		}

		for _, r := range roles {
			if roleStr == r || roleStr == "super_admin" {
				c.Next()
				return
			}
		}

		c.AbortWithStatusJSON(http.StatusForbidden, models.APIResponse{
			Success: false,
			Error:   "Insufficient permissions",
		})
	}
}

// CORS middleware.
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin == "" {
			origin = "*"
		}

		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization, X-Requested-With, X-Tenant-ID")
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

// GetUserID extracts user ID from context.
func GetUserID(c *gin.Context) uuid.UUID {
	id, _ := c.Get(ContextKeyUserID)
	if uid, ok := id.(uuid.UUID); ok {
		return uid
	}
	return uuid.Nil
}

// GetTenantID extracts tenant ID from context.
func GetTenantID(c *gin.Context) uuid.UUID {
	id, _ := c.Get(ContextKeyTenantID)
	if uid, ok := id.(uuid.UUID); ok {
		return uid
	}
	return uuid.Nil
}

// GetUserRole extracts user role from context.
func GetUserRole(c *gin.Context) string {
	role, _ := c.Get(ContextKeyRole)
	if r, ok := role.(string); ok {
		return r
	}
	return ""
}
