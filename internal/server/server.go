package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ai-chat/backend/internal/chat"
	"ai-chat/backend/internal/config"
	"ai-chat/backend/internal/models"
	"ai-chat/backend/internal/store"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

type Server struct {
	cfg      config.Config
	router   *gin.Engine
	store    store.Store
	hub      *chat.Hub
	upgrader websocket.Upgrader
}

func New() (*Server, error) {
	cfg := config.Load()
	if err := cfg.EnsureUploadDir(); err != nil {
		return nil, err
	}

	s := &Server{
		cfg:    cfg,
		router: gin.Default(),
		hub:    chat.NewHub(),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}

	if cfg.DBDriver == "postgres" {
		pgStore, err := store.NewPostgresStore(context.Background(), cfg.DBDSN)
		if err != nil {
			return nil, err
		}
		s.store = pgStore
	} else {
		s.store = store.NewMemoryStore()
	}

	s.routes()
	return s, nil
}

func (s *Server) Run() error {
	return s.router.Run(s.cfg.Addr)
}

func (s *Server) routes() {
	s.router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	s.router.Static(s.cfg.BaseFileURL, s.cfg.UploadDir)

	api := s.router.Group("/api")
	{
		api.POST("/auth/register", s.register)
		api.POST("/auth/login", s.login)
		api.GET("/users", s.listUsers)
		api.POST("/conversations", s.createConversation)
		api.GET("/conversations", s.listConversations)
		api.GET("/messages", s.listMessages)
		api.POST("/files/upload", s.uploadFile)
	}

	s.router.GET("/ws", s.handleWebSocket)
}

type createConversationRequest struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	MemberIDs []string `json:"memberIds"`
}

type authRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

func (s *Server) register(c *gin.Context) {
	var req authRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Username == "" || req.Password == "" || req.DisplayName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username, displayName and password are required"})
		return
	}

	user, err := s.store.RegisterUser(req.Username, req.DisplayName, req.Password)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrUserExists) {
			status = http.StatusConflict
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"user": user})
}

func (s *Server) login(c *gin.Context) {
	var req authRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Username == "" || req.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username and password are required"})
		return
	}

	user, err := s.store.LoginUser(req.Username, req.Password)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrInvalidCredentials) {
			status = http.StatusUnauthorized
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (s *Server) listUsers(c *gin.Context) {
	currentUserID := c.Query("excludeUserId")
	users, err := s.store.ListUsers()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	items := make([]models.User, 0, len(users))
	for _, user := range users {
		if user.ID == currentUserID {
			continue
		}
		items = append(items, user)
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) createConversation(c *gin.Context) {
	var req createConversationRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.MemberIDs) < 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "memberIds must contain at least 2 users"})
		return
	}

	conversation, err := s.store.CreateConversation(req.Name, req.Kind, req.MemberIDs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	log.Printf("conversation created id=%s kind=%s members=%v", conversation.ID, conversation.Kind, conversation.MemberIDs)
	s.hub.BroadcastToUsers(conversation.MemberIDs, chat.Event{
		Event: "conversation.created",
		Data:  conversation,
	})
	c.JSON(http.StatusCreated, conversation)
}

func (s *Server) listConversations(c *gin.Context) {
	items, err := s.store.ListConversations(c.Query("userId"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) listMessages(c *gin.Context) {
	conversationID := c.Query("conversationId")
	if conversationID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "conversationId is required"})
		return
	}

	messages, err := s.store.ListMessages(conversationID)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrConversationNotFound) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"items": messages})
}

func (s *Server) uploadFile(c *gin.Context) {
	uploaderID := c.PostForm("uploaderId")
	if uploaderID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "uploaderId is required"})
		return
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "file is required"})
		return
	}

	attachment, err := s.persistUpload(uploaderID, fileHeader)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := s.store.SaveAttachment(attachment); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, attachment)
}

func (s *Server) persistUpload(uploaderID string, fileHeader *multipart.FileHeader) (models.Attachment, error) {
	mimeType := fileHeader.Header.Get("Content-Type")
	if !isAllowedMimeType(mimeType) {
		return models.Attachment{}, fmt.Errorf("unsupported content type: %s", mimeType)
	}

	id := uuid.NewString()
	ext := filepath.Ext(fileHeader.Filename)
	storedName := id + ext
	targetPath := filepath.Join(s.cfg.UploadDir, storedName)

	if err := saveUploadedFile(fileHeader, targetPath); err != nil {
		return models.Attachment{}, err
	}

	return models.Attachment{
		ID:           id,
		UploaderID:   uploaderID,
		OriginalName: fileHeader.Filename,
		StoredName:   storedName,
		MimeType:     mimeType,
		SizeBytes:    fileHeader.Size,
		URL:          fmt.Sprintf("%s/%s", strings.TrimRight(s.cfg.BaseFileURL, "/"), storedName),
		CreatedAt:    time.Now().UTC(),
	}, nil
}

func saveUploadedFile(fileHeader *multipart.FileHeader, targetPath string) error {
	src, err := fileHeader.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	dst, err := os.Create(filepath.Clean(targetPath))
	if err != nil {
		return err
	}
	defer dst.Close()

	_, err = dst.ReadFrom(src)
	return err
}

func isAllowedMimeType(mimeType string) bool {
	allowedPrefixes := []string{
		"image/",
		"application/pdf",
		"text/plain",
		"application/msword",
		"application/vnd.openxmlformats-officedocument",
	}

	for _, prefix := range allowedPrefixes {
		if strings.HasPrefix(mimeType, prefix) {
			return true
		}
	}
	return false
}

func (s *Server) handleWebSocket(c *gin.Context) {
	userID := c.Query("userId")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "userId is required"})
		return
	}

	conn, err := s.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		log.Printf("ws upgrade failed user=%s err=%v", userID, err)
		return
	}
	log.Printf("ws connected user=%s", userID)

	client := &chat.Client{
		UserID: userID,
		Conn:   conn,
		Send:   make(chan []byte, 32),
		Hub:    s.hub,
	}
	s.hub.Register(client)

	go client.WritePump()
	go client.ReadPump(func(incoming chat.IncomingMessage) {
		s.onIncomingMessage(incoming, "")
	}, func() {
		s.hub.Unregister(client)
	})
}

func (s *Server) onIncomingMessage(incoming chat.IncomingMessage, wsConversationID string) {
	conversationID := incoming.ConversationID
	if conversationID == "" {
		conversationID = wsConversationID
	}

	message := models.Message{
		ID:             uuid.NewString(),
		ConversationID: conversationID,
		SenderID:       incoming.SenderID,
		Type:           incoming.Type,
		Text:           incoming.Text,
		AttachmentID:   incoming.AttachmentID,
		CreatedAt:      time.Now().UTC(),
	}

	if message.Type == "" {
		message.Type = models.MessageTypeText
	}

	if message.AttachmentID != "" {
		if attachment, ok, err := s.store.GetAttachment(message.AttachmentID); err == nil && ok {
			message.Attachment = &attachment
		}
	}

	if err := s.store.SaveMessage(message); err != nil {
		log.Printf("message save failed conversation=%s sender=%s err=%v", conversationID, incoming.SenderID, err)
		return
	}
	log.Printf("message saved id=%s conversation=%s sender=%s type=%s", message.ID, conversationID, incoming.SenderID, incoming.Type)

	conversations, err := s.store.ListConversations("")
	if err != nil {
		log.Printf("conversation list failed for broadcast conversation=%s err=%v", conversationID, err)
		return
	}
	for _, conversation := range conversations {
		if conversation.ID != conversationID {
			continue
		}

		log.Printf("message broadcast id=%s conversation=%s members=%v", message.ID, conversationID, conversation.MemberIDs)
		s.hub.BroadcastToUsers(conversation.MemberIDs, chat.Event{
			Event: "message.receive",
			Data:  message,
		})
		return
	}

	log.Printf("message broadcast skipped conversation=%s not-found", conversationID)
}
