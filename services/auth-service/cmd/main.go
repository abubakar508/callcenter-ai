package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/auth"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/config"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/database"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/logger"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/middleware"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var (
	log *logger.Logger
	db  *gorm.DB
	cfg *config.Config
)

func main() {
	cfg = config.Load()
	log = logger.New("auth-service", cfg.App.Env, "json")

	var err error
	db, err = database.Connect(cfg.Database.DSN(), cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns, cfg.Database.ConnMaxLifetime)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	log.Info("Connected to database")

	db.AutoMigrate(&models.Tenant{}, &models.Role{}, &models.User{}, &models.Agent{}, &models.SIPAccount{})

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	r.GET("/health", healthCheck)

	api := r.Group("/api/v1")
	{
		authGroup := api.Group("/auth")
		{
			authGroup.POST("/login", login)
			authGroup.POST("/refresh", refreshToken)
			authGroup.POST("/logout", logout)
		}

		protected := api.Group("/")
		protected.Use(middleware.AuthRequired(cfg.JWT.Secret))
		{
			protected.GET("/auth/me", getMe)
		}
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	log.Infof("Auth service starting on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

func healthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "auth-service"})
}

func login(c *gin.Context) {
	var req models.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Invalid request: " + err.Error()})
		return
	}

	var user models.User
	if err := db.Where("email = ? AND status = ?", req.Email, "active").Preload("Role").First(&user).Error; err != nil {
		log.Warnf("Login failed for %s: user not found", req.Email)
		c.JSON(http.StatusUnauthorized, models.APIResponse{Success: false, Error: "Invalid email or password"})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		log.Warnf("Login failed for %s: invalid password", req.Email)
		c.JSON(http.StatusUnauthorized, models.APIResponse{Success: false, Error: "Invalid email or password"})
		return
	}

	roleName := "agent"
	if user.Role != nil {
		roleName = user.Role.Name
	}

	tokens, err := auth.GenerateTokenPair(user, roleName, cfg.JWT.Secret, cfg.JWT.Expiry, cfg.JWT.RefreshExpiry)
	if err != nil {
		log.Errorf("Failed to generate tokens: %v", err)
		c.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to generate tokens"})
		return
	}

	// Use time.Now() — NOT jwt.Now()
	now := time.Now()
	db.Model(&user).Update("last_login_at", &now)

	c.SetCookie("token", tokens.AccessToken, 86400, "/", "", false, true)
	c.SetSameSite(http.SameSiteLaxMode)

	log.Infof("User %s logged in successfully", req.Email)

	// Use time.RFC3339 — NOT jwt.RFC3339
	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data: models.LoginResponse{
			Token:        tokens.AccessToken,
			RefreshToken: tokens.RefreshToken,
			ExpiresAt:    tokens.ExpiresAt.Format(time.RFC3339),
			User:         user,
		},
	})
}

func refreshToken(c *gin.Context) {
	var body struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: "Refresh token required"})
		return
	}

	claims, err := auth.ValidateToken(body.RefreshToken, cfg.JWT.Secret)
	if err != nil {
		c.JSON(http.StatusUnauthorized, models.APIResponse{Success: false, Error: "Invalid refresh token"})
		return
	}

	var user models.User
	if err := db.Where("id = ? AND tenant_id = ?", claims.UserID, claims.TenantID).Preload("Role").First(&user).Error; err != nil {
		c.JSON(http.StatusUnauthorized, models.APIResponse{Success: false, Error: "User not found"})
		return
	}

	roleName := "agent"
	if user.Role != nil {
		roleName = user.Role.Name
	}

	tokens, err := auth.GenerateTokenPair(user, roleName, cfg.JWT.Secret, cfg.JWT.Expiry, cfg.JWT.RefreshExpiry)
	if err != nil {
		c.JSON(http.StatusInternalServerError, models.APIResponse{Success: false, Error: "Failed to generate tokens"})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{
		Success: true,
		Data: models.LoginResponse{
			Token:        tokens.AccessToken,
			RefreshToken: tokens.RefreshToken,
			ExpiresAt:    tokens.ExpiresAt.Format(time.RFC3339),
			User:         user,
		},
	})
}

func logout(c *gin.Context) {
	c.SetCookie("token", "", -1, "/", "", false, true)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Logged out successfully"})
}

func getMe(c *gin.Context) {
	userID := middleware.GetUserID(c)
	tenantID := middleware.GetTenantID(c)

	var user models.User
	if err := db.Where("id = ? AND tenant_id = ?", userID, tenantID).Preload("Role").Preload("Agent").First(&user).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "User not found"})
		return
	}

	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: user})
}

// Ensure the binary references uuid so the import is used
var _ = uuid.Nil
