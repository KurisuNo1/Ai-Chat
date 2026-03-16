# AI Chat Backend MVP

Minimal Go backend for a realtime chat system with:

- WebSocket based realtime messaging
- Text messages
- File upload support for images, PDFs, and common documents
- PostgreSQL-backed account/password login and persistence
- Group conversation support
- Conversation and message APIs

## Endpoints

- `GET /healthz`
- `POST /api/auth/register`
- `POST /api/auth/login`
- `GET /api/users?excludeUserId=<id>`
- `POST /api/conversations`
- `GET /api/conversations?userId=<id>`
- `GET /api/messages?conversationId=<id>`
- `POST /api/files/upload`
- `GET /ws?userId=<user-id>&conversationId=<conversation-id>`

## Run

```bash
go mod tidy
go run .
```

## PostgreSQL Setup

The backend now uses PostgreSQL by default. Set these values before starting:

```env
DB_DRIVER=postgres
DB_DSN=postgres://aichat_user:123456@localhost:5432/aichat?sslmode=disable
```

The server now loads the project root `.env` file automatically on startup.

Create a `.env` file in the repository root:

```env
SERVER_ADDR=:8080
UPLOAD_DIR=uploads
BASE_FILE_URL=/uploads
DB_DRIVER=postgres
DB_DSN=postgres://aichat_user:123456@localhost:5432/aichat?sslmode=disable
```

On startup the app will create these tables automatically if they do not exist:

- `users`
- `conversations`
- `conversation_members`
- `messages`
- `attachments`

Create the database once, for example:

```sql
create database aichat;
```

If you need to temporarily fall back to in-memory storage while debugging, set:

```bash
DB_DRIVER=memory
```

## React Frontend

The React client lives in [web/package.json](/abs/path/F:/Go_workplace/Ai-Chat/web/package.json) and includes:

- Account/password login and registration
- Direct chat and group chat creation
- Conversation list plus chat window layout
- Text and file messaging

Run it with:

```bash
cd web
npm install
npm run dev
```

Open `http://localhost:5173`, register real accounts from the login page, then sign in from two browser sessions to test chat.

## Example Flow

1. Register or login with a real account:

```bash
POST /api/auth/register
{"username":"your_name","displayName":"Your Name","password":"your_password"}
```

2. Create a conversation:

```bash
curl -X POST http://localhost:8080/api/conversations \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"Project Group\",\"kind\":\"group\",\"memberIds\":[\"<alice-id>\",\"<bob-id>\",\"<carol-id>\"]}"
```

3. Connect users to WebSocket:

```bash
ws://localhost:8080/ws?userId=<alice-id>&conversationId=<conversation-id>
```

4. Send a text message over WebSocket:

```json
{
  "event": "message.send",
  "data": {
    "conversationId": "<conversation-id>",
    "senderId": "<alice-id>",
    "type": "text",
    "text": "hello"
  }
}
```

5. Upload a file:

```bash
curl -X POST http://localhost:8080/api/files/upload \
  -F "uploaderId=<alice-id>" \
  -F "file=@./sample.pdf"
```

6. Send a file message over WebSocket:

```json
{
  "event": "message.send",
  "data": {
    "conversationId": "<conversation-id>",
    "senderId": "user-a",
    "type": "pdf",
    "text": "please review this file",
    "attachmentId": "<attachment-id>"
  }
}
```

## Next Steps

- Replace memory storage with PostgreSQL
- Move file storage to S3 or MinIO
- Add JWT authentication and conversation-level authorization
- Add delivery receipts, read receipts, and typing indicators
- Add pagination and message search
