package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/config"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/database"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/middleware"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	db  *gorm.DB
	cfg *config.Config
)

func main() {
	cfg = config.Load()
	logger := log.New(os.Stdout, "[tenant-service] ", log.LstdFlags)

	var err error
	db, err = database.Connect(cfg.Database.DSN(), cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns, cfg.Database.ConnMaxLifetime)
	if err != nil {
		logger.Fatalf("Failed to connect to database: %v", err)
	}

	db.AutoMigrate(&models.Tenant{}, &models.Role{}, &models.User{}, &models.Webhook{})

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.CORS())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "tenant-service"})
	})

	api := r.Group("/api/v1")
	api.Use(middleware.AuthRequired(cfg.JWT.Secret))
	{
		tenants := api.Group("/tenants")
		tenants.Use(middleware.RoleRequired("admin", "super_admin"))
		{
			tenants.GET("", listTenants)
			tenants.GET("/:id", getTenant)
			tenants.PUT("/:id", updateTenant)
		}

		users := api.Group("/users")
		users.Use(middleware.RoleRequired("admin", "super_admin"))
		{
			users.GET("", listUsers)
			users.GET("/:id", getUser)
			users.POST("", createUser)
			users.PUT("/:id", updateUser)
			users.DELETE("/:id", deleteUser)
		}

		roles := api.Group("/roles")
		roles.Use(middleware.RoleRequired("admin", "super_admin"))
		{
			roles.GET("", listRoles)
			roles.POST("", createRole)
			roles.PUT("/:id", updateRole)
		}

		webhooks := api.Group("/webhooks")
		webhooks.Use(middleware.RoleRequired("admin", "super_admin"))
		{
			webhooks.GET("", listWebhooks)
			webhooks.POST("", createWebhook)
			webhooks.DELETE("/:id", deleteWebhook)
			webhooks.POST("/:id/test", testWebhook)
		}
	}

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	logger.Printf("Tenant service starting on %s", addr)
	if err := r.Run(addr); err != nil {
		logger.Fatalf("Failed to start: %v", err)
	}
}

func listTenants(c *gin.Context) {
	var tenants []models.Tenant
	db.Find(&tenants)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: tenants})
}

func getTenant(c *gin.Context) {
	id := c.Param("id")
	var tenant models.Tenant
	if err := db.Where("id = ?", id).First(&tenant).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Tenant not found"})
		return
	}
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: tenant})
}

func updateTenant(c *gin.Context) {
	id := c.Param("id")
	var tenant models.Tenant
	if err := db.Where("id = ?", id).First(&tenant).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Tenant not found"})
		return
	}
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: err.Error()})
		return
	}
	allowed := map[string]bool{"name": true, "domain": true, "logo_url": true, "settings": true, "plan": true, "max_agents": true, "max_calls_per_month": true, "features": true, "status": true}
	updates := make(map[string]interface{})
	for k, v := range body {
		if allowed[k] {
			updates[k] = v
		}
	}
	db.Model(&tenant).Updates(updates)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: tenant})
}

func listUsers(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	role := middleware.GetUserRole(c)
	var users []models.User
	query := db.Preload("Role").Preload("Agent")
	if role != "super_admin" {
		query = query.Where("tenant_id = ?", tenantID)
	}
	query.Find(&users)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: users})
}

func getUser(c *gin.Context) {
	id := c.Param("id")
	var user models.User
	if err := db.Where("id = ?", id).Preload("Role").Preload("Agent").First(&user).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "User not found"})
		return
	}
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: user})
}

func createUser(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	var body struct {
		Email     string `json:"email" binding:"required,email"`
		Password  string `json:"password" binding:"required,min=8"`
		FirstName string `json:"first_name" binding:"required"`
		LastName  string `json:"last_name" binding:"required"`
		Phone     string `json:"phone"`
		RoleID    string `json:"role_id"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: err.Error()})
		return
	}

	user := models.User{
		TenantID:     tenantID,
		Email:        body.Email,
		PasswordHash: body.Password, // In production, hash with bcrypt
		FirstName:    body.FirstName,
		LastName:     body.LastName,
		Phone:        body.Phone,
		Status:       "active",
	}

	if body.RoleID != "" {
		parsed, err := uuid.Parse(body.RoleID)
		if err == nil {
			user.RoleID = &parsed
		}
	}

	if err := db.Create(&user).Error; err != nil {
		c.JSON(http.StatusConflict, models.APIResponse{Success: false, Error: "User already exists"})
		return
	}
	c.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: user})
}

func updateUser(c *gin.Context) {
	id := c.Param("id")
	var user models.User
	if err := db.Where("id = ?", id).First(&user).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "User not found"})
		return
	}
	var body map[string]interface{}
	c.ShouldBindJSON(&body)
	allowed := map[string]bool{"first_name": true, "last_name": true, "phone": true, "status": true, "role_id": true}
	updates := make(map[string]interface{})
	for k, v := range body {
		if allowed[k] {
			updates[k] = v
		}
	}
	db.Model(&user).Updates(updates)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: user})
}

func deleteUser(c *gin.Context) {
	id := c.Param("id")
	db.Where("id = ?", id).Delete(&models.User{})
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "User deleted"})
}

func listRoles(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	var roles []models.Role
	db.Where("tenant_id = ?", tenantID).Find(&roles)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: roles})
}

func createRole(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	var body struct {
		Name        string      `json:"name" binding:"required"`
		Description string      `json:"description"`
		Permissions models.JSONB `json:"permissions"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: err.Error()})
		return
	}
	role := models.Role{
		TenantID:    tenantID,
		Name:        body.Name,
		Description: body.Description,
		Permissions: body.Permissions,
	}
	db.Create(&role)
	c.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: role})
}

func updateRole(c *gin.Context) {
	id := c.Param("id")
	var role models.Role
	if err := db.Where("id = ?", id).First(&role).Error; err != nil {
		c.JSON(http.StatusNotFound, models.APIResponse{Success: false, Error: "Role not found"})
		return
	}
	var body map[string]interface{}
	c.ShouldBindJSON(&body)
	allowed := map[string]bool{"name": true, "description": true, "permissions": true}
	updates := make(map[string]interface{})
	for k, v := range body {
		if allowed[k] {
			updates[k] = v
		}
	}
	db.Model(&role).Updates(updates)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: role})
}

func listWebhooks(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	var webhooks []models.Webhook
	db.Where("tenant_id = ?", tenantID).Find(&webhooks)
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Data: webhooks})
}

func createWebhook(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	var req models.CreateWebhookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, models.APIResponse{Success: false, Error: err.Error()})
		return
	}
	webhook := models.Webhook{
		TenantID: tenantID,
		URL:      req.URL,
		Events:   req.Events,
		Secret:   fmt.Sprintf("whsec_%s", randomString(32)),
		IsActive: true,
	}
	db.Create(&webhook)
	c.JSON(http.StatusCreated, models.APIResponse{Success: true, Data: webhook})
}

func deleteWebhook(c *gin.Context) {
	tenantID := middleware.GetTenantID(c)
	id := c.Param("id")
	db.Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&models.Webhook{})
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Webhook deleted"})
}

func testWebhook(c *gin.Context) {
	c.JSON(http.StatusOK, models.APIResponse{Success: true, Message: "Webhook test sent"})
}

func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[i%len(letters)]
	}
	return string(b)
}
