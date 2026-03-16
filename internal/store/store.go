package store

import (
	"errors"
	"slices"
	"sync"
	"time"

	"ai-chat/backend/internal/models"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var ErrConversationNotFound = errors.New("conversation not found")
var ErrUserExists = errors.New("user already exists")
var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrUserNotFound = errors.New("user not found")

type Store interface {
	RegisterUser(username, displayName, password string) (models.User, error)
	LoginUser(username, password string) (models.User, error)
	ListUsers() ([]models.User, error)
	GetUser(userID string) (models.User, error)
	CreateConversation(name, kind string, memberIDs []string) (models.Conversation, error)
	ListConversations(userID string) ([]models.Conversation, error)
	SaveAttachment(attachment models.Attachment) error
	GetAttachment(id string) (models.Attachment, bool, error)
	SaveMessage(msg models.Message) error
	ListMessages(conversationID string) ([]models.Message, error)
}

type MemoryStore struct {
	mu            sync.RWMutex
	users         map[string]models.User
	usersByName   map[string]string
	conversations map[string]models.Conversation
	messages      map[string][]models.Message
	attachments   map[string]models.Attachment
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		users:         make(map[string]models.User),
		usersByName:   make(map[string]string),
		conversations: make(map[string]models.Conversation),
		messages:      make(map[string][]models.Message),
		attachments:   make(map[string]models.Attachment),
	}
}

func (s *MemoryStore) RegisterUser(username, displayName, password string) (models.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.usersByName[username]; exists {
		return models.User{}, ErrUserExists
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return models.User{}, err
	}

	user := models.User{
		ID:          uuid.NewString(),
		Username:    username,
		DisplayName: displayName,
		Password:    string(passwordHash),
		CreatedAt:   time.Now().UTC(),
	}
	s.users[user.ID] = user
	s.usersByName[username] = user.ID
	return sanitizeUser(user), nil
}

func (s *MemoryStore) LoginUser(username, password string) (models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	userID, ok := s.usersByName[username]
	if !ok {
		return models.User{}, ErrInvalidCredentials
	}

	user := s.users[userID]
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return models.User{}, ErrInvalidCredentials
	}
	return sanitizeUser(user), nil
}

func (s *MemoryStore) ListUsers() ([]models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	users := make([]models.User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, sanitizeUser(user))
	}
	return users, nil
}

func (s *MemoryStore) GetUser(userID string) (models.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, ok := s.users[userID]
	if !ok {
		return models.User{}, ErrUserNotFound
	}
	return sanitizeUser(user), nil
}

func (s *MemoryStore) CreateConversation(name, kind string, memberIDs []string) (models.Conversation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if kind == "" {
		kind = "direct"
	}

	if kind == "direct" {
		normalized := slices.Clone(memberIDs)
		slices.Sort(normalized)

		for _, conversation := range s.conversations {
			if conversation.Kind != "direct" {
				continue
			}

			existing := slices.Clone(conversation.MemberIDs)
			slices.Sort(existing)
			if slices.Equal(existing, normalized) {
				return conversation, nil
			}
		}
	}

	conversation := models.Conversation{
		ID:        uuid.NewString(),
		Name:      name,
		Kind:      kind,
		MemberIDs: slices.Clone(memberIDs),
		CreatedAt: time.Now().UTC(),
	}
	s.conversations[conversation.ID] = conversation
	return conversation, nil
}

func (s *MemoryStore) ListConversations(userID string) ([]models.Conversation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]models.Conversation, 0, len(s.conversations))
	for _, conversation := range s.conversations {
		if userID != "" && !slices.Contains(conversation.MemberIDs, userID) {
			continue
		}
		result = append(result, conversation)
	}
	return result, nil
}

func (s *MemoryStore) SaveAttachment(attachment models.Attachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attachments[attachment.ID] = attachment
	return nil
}

func (s *MemoryStore) GetAttachment(id string) (models.Attachment, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	attachment, ok := s.attachments[id]
	return attachment, ok, nil
}

func (s *MemoryStore) SaveMessage(msg models.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.conversations[msg.ConversationID]; !ok {
		return ErrConversationNotFound
	}
	s.messages[msg.ConversationID] = append(s.messages[msg.ConversationID], msg)
	return nil
}

func (s *MemoryStore) ListMessages(conversationID string) ([]models.Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.conversations[conversationID]; !ok {
		return nil, ErrConversationNotFound
	}
	return slices.Clone(s.messages[conversationID]), nil
}

func sanitizeUser(user models.User) models.User {
	user.Password = ""
	return user
}
