# Настройка Read-Only PostgreSQL MCP в Cursor и сверка записи

## 1. Создание учебной БД и read-only пользователя для MCP

Выполните в `psql` от администратора PostgreSQL (замените пароли на свои):

```sql
CREATE DATABASE reading_log;

-- Пользователь для приложения (права на миграции и чтение/запись таблицы books)
CREATE USER reading_app WITH PASSWORD 'REPLACE_APP_PASSWORD';
GRANT ALL PRIVILEGES ON DATABASE reading_log TO reading_app;

\c reading_log

GRANT ALL ON SCHEMA public TO reading_app;

-- Отдельный пользователь только на чтение для Cursor MCP-сервера
CREATE USER reading_mcp_ro WITH PASSWORD 'REPLACE_RO_PASSWORD';
GRANT CONNECT ON DATABASE reading_log TO reading_mcp_ro;
GRANT USAGE ON SCHEMA public TO reading_mcp_ro;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO reading_mcp_ro;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO reading_mcp_ro;
```

После применения миграций (`go run ./cmd/server -migrate-only`) при необходимости повторите `GRANT SELECT ON TABLE books, schema_migrations TO reading_mcp_ro;`.

## 2. Подключение MCP-сервера к Cursor

Создайте локально `.cursor/mcp.json` (файл добавлен в `.gitignore`, не коммитьте реальные пароли):

```json
{
  "mcpServers": {
    "reading-log-postgres-ro": {
      "command": "npx",
      "args": [
        "-y",
        "@modelcontextprotocol/server-postgres",
        "postgresql://reading_mcp_ro:REPLACE_RO_PASSWORD@localhost:5432/reading_log"
      ]
    }
  }
}
```

## 3. Проверка сохранности после перезапуска и сверка по ID

1. Запустите приложение с `DATABASE_URL`:
   ```powershell
   $env:DATABASE_URL="postgres://reading_app:REPLACE_APP_PASSWORD@localhost:5432/reading_log?sslmode=disable"
   go run ./cmd/server
   ```
2. Создайте запись через UI (`http://localhost:8080`) или API:
   ```powershell
   curl.exe -s -X POST http://localhost:8080/api/books `
     -H "Content-Type: application/json" `
     -d '{"title":"DDIA","author":"Martin Kleppmann","total_pages":616,"current_page":42,"status":"reading","note":"MCP check"}'
   ```
   Запомните возвращённый `id` (например, `1`).
3. Перезапустите приложение (`Ctrl+C`, затем снова `go run ./cmd/server`) и проверьте чтение из API:
   ```powershell
   curl.exe -s http://localhost:8080/api/books/1
   ```
4. В Cursor через подключённый read-only MCP-сервер выполните запрос по тому же `id`:
   ```sql
   SELECT id, title, author, total_pages, current_page, status, note, updated_at
   FROM books
   WHERE id = 1;
   ```
5. Убедитесь, что `title`, `author`, `current_page`, `status`, `note` и `updated_at` в ответе приложения и в результате MCP совпадают. В итоговый отчёт не вставляйте строку подключения с паролем.
