package chat

import (
	"encoding/json"
	"log"
	"sync"
	"time"

	"ai-chat/backend/internal/models"

	"github.com/gorilla/websocket"
)

type Event struct {
	Event string      `json:"event"`
	Data  interface{} `json:"data"`
}

type IncomingMessage struct {
	ConversationID string             `json:"conversationId"`
	SenderID       string             `json:"senderId"`
	Type           models.MessageType `json:"type"`
	Text           string             `json:"text"`
	AttachmentID   string             `json:"attachmentId"`
}

type Client struct {
	UserID string
	Conn   *websocket.Conn
	Send   chan []byte
	Hub    *Hub
}

type Hub struct {
	mu      sync.RWMutex
	clients map[string]map[*Client]struct{}
}

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = (pongWait * 9) / 10
)

func NewHub() *Hub {
	return &Hub{
		clients: make(map[string]map[*Client]struct{}),
	}
}

func (h *Hub) Register(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.clients[client.UserID]; !ok {
		h.clients[client.UserID] = make(map[*Client]struct{})
	}
	h.clients[client.UserID][client] = struct{}{}
	log.Printf("ws register user=%s connections=%d", client.UserID, len(h.clients[client.UserID]))
}

func (h *Hub) Unregister(client *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	userClients, ok := h.clients[client.UserID]
	if !ok {
		return
	}

	delete(userClients, client)
	close(client.Send)
	if len(userClients) == 0 {
		delete(h.clients, client.UserID)
		log.Printf("ws unregister user=%s connections=0", client.UserID)
		return
	}

	log.Printf("ws unregister user=%s connections=%d", client.UserID, len(userClients))
}

func (h *Hub) BroadcastToUsers(userIDs []string, event Event) {
	payload, err := json.Marshal(event)
	if err != nil {
		log.Printf("marshal ws event: %v", err)
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for _, userID := range userIDs {
		for client := range h.clients[userID] {
			select {
			case client.Send <- payload:
			default:
				log.Printf("dropping ws event for user %s due to slow consumer", userID)
			}
		}
	}
}

func (c *Client) ReadPump(onMessage func(IncomingMessage), onClose func()) {
	defer func() {
		onClose()
		_ = c.Conn.Close()
	}()

	_ = c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	c.Conn.SetPongHandler(func(string) error {
		return c.Conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		var envelope struct {
			Event string          `json:"event"`
			Data  json.RawMessage `json:"data"`
		}

		if err := c.Conn.ReadJSON(&envelope); err != nil {
			log.Printf("ws read error user=%s err=%v", c.UserID, err)
			return
		}

		if envelope.Event != "message.send" {
			continue
		}

		var incoming IncomingMessage
		if err := json.Unmarshal(envelope.Data, &incoming); err != nil {
			log.Printf("ws unmarshal error user=%s err=%v", c.UserID, err)
			continue
		}

		log.Printf("ws incoming user=%s conversation=%s type=%s", c.UserID, incoming.ConversationID, incoming.Type)
		onMessage(incoming)
	}
}

func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	defer func() {
		_ = c.Conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.Send:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				log.Printf("ws write error user=%s err=%v", c.UserID, err)
				return
			}
		case <-ticker.C:
			_ = c.Conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				log.Printf("ws ping error user=%s err=%v", c.UserID, err)
				return
			}
		}
	}
}
