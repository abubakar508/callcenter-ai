package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/auth"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/config"
	"github.com/abubakar508/callcenter-ai/packages/shared-go/pkg/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	natsio "github.com/nats-io/nats.go"
	"github.com/gorilla/websocket"
)

var (
	cfg      *config.Config
	natsConn *natsio.Conn
	hub      *WSHub
	slog2    = slog.Default()
)

type WSHub struct {
	clients    map[string]*WSClient
	broadcast  chan *models.WSMessage
	register   chan *WSClient
	unregister chan *WSClient
	mu         sync.RWMutex
}

type WSClient struct {
	ID       string
	UserID   uuid.UUID
	TenantID uuid.UUID
	Role     string
	Conn     *websocket.Conn
	Send     chan []byte
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool { return true },
}

func main() {
	cfg = config.Load()
	slog2 = slog.With("service", "websocket-service")

	var err error
	natsConn, err = natsio.Connect(cfg.NATS.URL)
	if err != nil {
		slog2.Warn("NATS unavailable", "error", err)
	} else {
		defer natsConn.Close()
	}

	hub = &WSHub{
		clients:    make(map[string]*WSClient),
		broadcast:  make(chan *models.WSMessage, 256),
		register:   make(chan *WSClient),
		unregister: make(chan *WSClient),
	}
	go hub.Run()

	if natsConn != nil {
		natsConn.Subscribe("ws.tenant.>", func(msg *natsio.Msg) {
			var wsMsg models.WSMessage
			if err := json.Unmarshal(msg.Data, &wsMsg); err == nil {
				hub.broadcast <- &wsMsg
			}
		})
	}

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "websocket-service"})
	})
	r.GET("/ws", handleWebSocket)

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	slog2.Info("WebSocket service starting", "addr", addr)
	if err := r.Run(addr); err != nil {
		slog2.Error("Failed to start", "error", err)
		os.Exit(1)
	}
}

func handleWebSocket(c *gin.Context) {
	tokenStr := c.Query("token")
	if tokenStr == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Token required"})
		return
	}

	// Use auth.Claims — NOT middleware.Claims
	claims, err := auth.ValidateToken(tokenStr, cfg.JWT.Secret)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		slog2.Error("WebSocket upgrade failed", "error", err)
		return
	}

	client := &WSClient{
		ID:       uuid.New().String(),
		UserID:   claims.UserID,
		TenantID: claims.TenantID,
		Role:     claims.Role,
		Conn:     conn,
		Send:     make(chan []byte, 256),
	}

	hub.register <- client
	go client.writePump()
	go client.readPump()
}

func (h *WSHub) Run() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case client := <-h.register:
			h.mu.Lock()
			h.clients[client.ID] = client
			h.mu.Unlock()
			slog2.Info("Client connected", "id", client.ID, "tenant", client.TenantID)

		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client.ID]; ok {
				delete(h.clients, client.ID)
				close(client.Send)
			}
			h.mu.Unlock()
			slog2.Info("Client disconnected", "id", client.ID)

		case msg := <-h.broadcast:
			h.mu.RLock()
			data, _ := json.Marshal(msg)
			for _, client := range h.clients {
				if msg.TenantID != "" && client.TenantID.String() != msg.TenantID {
					continue
				}
				select {
				case client.Send <- data:
				default:
					go func(cl *WSClient) { h.unregister <- cl }(client)
				}
			}
			h.mu.RUnlock()

		case <-ticker.C:
			h.mu.RLock()
			pingData, _ := json.Marshal(models.WSMessage{Type: "ping", Timestamp: time.Now()})
			for _, client := range h.clients {
				select {
				case client.Send <- pingData:
				default:
				}
			}
			h.mu.RUnlock()
		}
	}
}

func (c *WSClient) readPump() {
	defer func() {
		hub.unregister <- c
		c.Conn.Close()
	}()
	c.Conn.SetReadLimit(4096)
	c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.Conn.SetPongHandler(func(string) error {
		c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})
	for {
		_, message, err := c.Conn.ReadMessage()
		if err != nil {
			break
		}
		var msg map[string]interface{}
		if json.Unmarshal(message, &msg) == nil {
			switch msg["type"] {
			case "pong":
				// heartbeat
			case "subscribe":
				// channel sub
			}
		}
	}
}

func (c *WSClient) writePump() {
	ticker := time.NewTicker(30 * time.Second)
	defer func() {
		ticker.Stop()
		c.Conn.Close()
	}()
	for {
		select {
		case message, ok := <-c.Send:
			c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			w, err := c.Conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)
			w.Close()
		case <-ticker.C:
			c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
