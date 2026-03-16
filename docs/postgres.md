# PostgreSQL Notes

The application bootstraps its schema automatically on startup using the configured `DB_DSN`.

Default connection example:

```env
DB_DRIVER=postgres
DB_DSN=postgres://postgres:postgres@localhost:5432/aichat?sslmode=disable
```

Local setup:

1. Install PostgreSQL and ensure the server is running.
2. Create the database:

```sql
create database aichat;
```

3. Start the backend. Tables and indexes are created automatically.

Current persistence coverage:

- users
- conversations
- conversation members
- messages
- attachment metadata

Files themselves are still stored on local disk under `uploads/`.
