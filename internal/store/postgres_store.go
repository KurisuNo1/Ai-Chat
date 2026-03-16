package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"ai-chat/backend/internal/models"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(ctx context.Context, dsn string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}

	store := &PostgresStore{pool: pool}
	if err := store.ensureSchema(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return store, nil
}

func (s *PostgresStore) RegisterUser(username, displayName, password string) (models.User, error) {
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

	_, err = s.pool.Exec(context.Background(), `
		insert into users (id, username, display_name, password_hash, created_at)
		values ($1, $2, $3, $4, $5)
	`, user.ID, user.Username, user.DisplayName, user.Password, user.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return models.User{}, ErrUserExists
		}
		return models.User{}, err
	}

	return sanitizeUser(user), nil
}

func (s *PostgresStore) LoginUser(username, password string) (models.User, error) {
	var user models.User
	err := s.pool.QueryRow(context.Background(), `
		select id, username, display_name, password_hash, created_at
		from users
		where username = $1
	`, username).Scan(&user.ID, &user.Username, &user.DisplayName, &user.Password, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.User{}, ErrInvalidCredentials
		}
		return models.User{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)); err != nil {
		return models.User{}, ErrInvalidCredentials
	}

	return sanitizeUser(user), nil
}

func (s *PostgresStore) ListUsers() ([]models.User, error) {
	rows, err := s.pool.Query(context.Background(), `
		select id, username, display_name, created_at
		from users
		order by display_name asc, created_at asc
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []models.User
	for rows.Next() {
		var user models.User
		if err := rows.Scan(&user.ID, &user.Username, &user.DisplayName, &user.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, user)
	}
	return items, rows.Err()
}

func (s *PostgresStore) GetUser(userID string) (models.User, error) {
	var user models.User
	err := s.pool.QueryRow(context.Background(), `
		select id, username, display_name, created_at
		from users
		where id = $1
	`, userID).Scan(&user.ID, &user.Username, &user.DisplayName, &user.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.User{}, ErrUserNotFound
		}
		return models.User{}, err
	}
	return user, nil
}

func (s *PostgresStore) CreateConversation(name, kind string, memberIDs []string) (models.Conversation, error) {
	if kind == "" {
		kind = "direct"
	}

	if kind == "direct" {
		if conversation, ok, err := s.findExistingDirectConversation(memberIDs); err != nil {
			return models.Conversation{}, err
		} else if ok {
			return conversation, nil
		}
	}

	tx, err := s.pool.Begin(context.Background())
	if err != nil {
		return models.Conversation{}, err
	}
	defer tx.Rollback(context.Background())

	conversation := models.Conversation{
		ID:        uuid.NewString(),
		Name:      name,
		Kind:      kind,
		MemberIDs: slices.Clone(memberIDs),
		CreatedAt: time.Now().UTC(),
	}

	_, err = tx.Exec(context.Background(), `
		insert into conversations (id, name, kind, created_at)
		values ($1, $2, $3, $4)
	`, conversation.ID, conversation.Name, conversation.Kind, conversation.CreatedAt)
	if err != nil {
		return models.Conversation{}, err
	}

	for _, memberID := range memberIDs {
		_, err = tx.Exec(context.Background(), `
			insert into conversation_members (conversation_id, user_id)
			values ($1, $2)
		`, conversation.ID, memberID)
		if err != nil {
			return models.Conversation{}, err
		}
	}

	if err := tx.Commit(context.Background()); err != nil {
		return models.Conversation{}, err
	}
	return conversation, nil
}

func (s *PostgresStore) ListConversations(userID string) ([]models.Conversation, error) {
	rows, err := s.pool.Query(context.Background(), `
		select c.id, c.name, c.kind, c.created_at, cm.user_id
		from conversations c
		join conversation_members cm on cm.conversation_id = c.id
		where (
			$1 = '' or exists (
				select 1
				from conversation_members cm2
				where cm2.conversation_id = c.id and cm2.user_id = $1
			)
		)
		order by c.created_at desc, cm.user_id asc
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := map[string]models.Conversation{}
	order := []string{}
	for rows.Next() {
		var (
			id        string
			name      string
			kind      string
			createdAt time.Time
			memberID  string
		)
		if err := rows.Scan(&id, &name, &kind, &createdAt, &memberID); err != nil {
			return nil, err
		}

		conversation, ok := result[id]
		if !ok {
			conversation = models.Conversation{
				ID:        id,
				Name:      name,
				Kind:      kind,
				MemberIDs: []string{},
				CreatedAt: createdAt,
			}
			order = append(order, id)
		}
		conversation.MemberIDs = append(conversation.MemberIDs, memberID)
		result[id] = conversation
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	items := make([]models.Conversation, 0, len(order))
	for _, id := range order {
		items = append(items, result[id])
	}
	return items, nil
}

func (s *PostgresStore) SaveAttachment(attachment models.Attachment) error {
	_, err := s.pool.Exec(context.Background(), `
		insert into attachments (id, uploader_id, original_name, stored_name, mime_type, size_bytes, url, created_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8)
	`, attachment.ID, attachment.UploaderID, attachment.OriginalName, attachment.StoredName, attachment.MimeType, attachment.SizeBytes, attachment.URL, attachment.CreatedAt)
	return err
}

func (s *PostgresStore) GetAttachment(id string) (models.Attachment, bool, error) {
	var attachment models.Attachment
	err := s.pool.QueryRow(context.Background(), `
		select id, uploader_id, original_name, stored_name, mime_type, size_bytes, url, created_at
		from attachments
		where id = $1
	`, id).Scan(
		&attachment.ID,
		&attachment.UploaderID,
		&attachment.OriginalName,
		&attachment.StoredName,
		&attachment.MimeType,
		&attachment.SizeBytes,
		&attachment.URL,
		&attachment.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.Attachment{}, false, nil
		}
		return models.Attachment{}, false, err
	}
	return attachment, true, nil
}

func (s *PostgresStore) SaveMessage(msg models.Message) error {
	_, err := s.pool.Exec(context.Background(), `
		insert into messages (id, conversation_id, sender_id, type, text, attachment_id, created_at)
		values ($1, $2, $3, $4, $5, $6, $7)
	`, msg.ID, msg.ConversationID, msg.SenderID, string(msg.Type), msg.Text, nullableString(msg.AttachmentID), msg.CreatedAt)
	if err != nil {
		return err
	}

	if msg.AttachmentID != "" {
		attachment, ok, err := s.GetAttachment(msg.AttachmentID)
		if err != nil {
			return err
		}
		if ok {
			msg.Attachment = &attachment
		}
	}
	return nil
}

func (s *PostgresStore) ListMessages(conversationID string) ([]models.Message, error) {
	rows, err := s.pool.Query(context.Background(), `
		select
			m.id,
			m.conversation_id,
			m.sender_id,
			m.type,
			m.text,
			coalesce(m.attachment_id, ''),
			m.created_at,
			a.id,
			a.uploader_id,
			a.original_name,
			a.stored_name,
			a.mime_type,
			a.size_bytes,
			a.url,
			a.created_at
		from messages m
		left join attachments a on a.id = m.attachment_id
		where m.conversation_id = $1
		order by m.created_at asc
	`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []models.Message
	for rows.Next() {
		var (
			message    models.Message
			messageTyp string
			attachID   *string
			attachment models.Attachment
			uploaderID *string
			origName   *string
			storedName *string
			mimeType   *string
			sizeBytes  *int64
			url        *string
			attachAt   *time.Time
		)
		if err := rows.Scan(
			&message.ID,
			&message.ConversationID,
			&message.SenderID,
			&messageTyp,
			&message.Text,
			&message.AttachmentID,
			&message.CreatedAt,
			&attachID,
			&uploaderID,
			&origName,
			&storedName,
			&mimeType,
			&sizeBytes,
			&url,
			&attachAt,
		); err != nil {
			return nil, err
		}

		message.Type = models.MessageType(messageTyp)
		if attachID != nil {
			attachment.ID = *attachID
			if uploaderID != nil {
				attachment.UploaderID = *uploaderID
			}
			if origName != nil {
				attachment.OriginalName = *origName
			}
			if storedName != nil {
				attachment.StoredName = *storedName
			}
			if mimeType != nil {
				attachment.MimeType = *mimeType
			}
			if sizeBytes != nil {
				attachment.SizeBytes = *sizeBytes
			}
			if url != nil {
				attachment.URL = *url
			}
			if attachAt != nil {
				attachment.CreatedAt = *attachAt
			}
			message.Attachment = &attachment
			message.AttachmentID = attachment.ID
		}
		items = append(items, message)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		exists, err := s.conversationExists(conversationID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, ErrConversationNotFound
		}
	}
	return items, nil
}

func (s *PostgresStore) ensureSchema(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		create table if not exists users (
			id text primary key,
			username varchar(64) not null unique,
			display_name varchar(64) not null,
			password_hash text not null,
			created_at timestamptz not null
		);

		create table if not exists conversations (
			id text primary key,
			name varchar(128) not null default '',
			kind varchar(16) not null,
			created_at timestamptz not null
		);

		create table if not exists conversation_members (
			conversation_id text not null references conversations(id) on delete cascade,
			user_id text not null references users(id) on delete cascade,
			primary key (conversation_id, user_id)
		);

		create table if not exists attachments (
			id text primary key,
			uploader_id text not null references users(id),
			original_name text not null,
			stored_name text not null,
			mime_type text not null,
			size_bytes bigint not null,
			url text not null,
			created_at timestamptz not null
		);

		create table if not exists messages (
			id text primary key,
			conversation_id text not null references conversations(id) on delete cascade,
			sender_id text not null references users(id),
			type varchar(16) not null,
			text text not null default '',
			attachment_id text references attachments(id),
			created_at timestamptz not null
		);

		create index if not exists idx_conversation_members_user_id on conversation_members(user_id);
		create index if not exists idx_messages_conversation_id_created_at on messages(conversation_id, created_at);
	`)
	return err
}

func (s *PostgresStore) findExistingDirectConversation(memberIDs []string) (models.Conversation, bool, error) {
	normalized := slices.Clone(memberIDs)
	slices.Sort(normalized)
	if len(normalized) != 2 {
		return models.Conversation{}, false, nil
	}

	var conversation models.Conversation
	err := s.pool.QueryRow(context.Background(), `
		select c.id, c.name, c.kind, c.created_at
		from conversations c
		join conversation_members cm on cm.conversation_id = c.id
		where c.kind = 'direct'
		group by c.id, c.name, c.kind, c.created_at
		having count(*) = 2
		   and array_agg(cm.user_id order by cm.user_id) = array[$1, $2]
		limit 1
	`, normalized[0], normalized[1]).Scan(&conversation.ID, &conversation.Name, &conversation.Kind, &conversation.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return models.Conversation{}, false, nil
		}
		return models.Conversation{}, false, err
	}

	conversation.MemberIDs = normalized
	return conversation, true, nil
}

func (s *PostgresStore) conversationExists(conversationID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(context.Background(), `
		select exists(select 1 from conversations where id = $1)
	`, conversationID).Scan(&exists)
	return exists, err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
