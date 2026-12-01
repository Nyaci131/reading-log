# Журнал чтения книг (`reading-log`)

Мини-приложение для учёта книг, прогресса чтения (прочитанных страниц), статуса (`planned`, `reading`, `finished`) и заметок.

## Стек
- **Backend & UI**: Go 1.25 (`net/http`, `html/template`, `embed`)
- **База данных**: PostgreSQL + `github.com/jackc/pgx/v5/stdlib` (`database/sql`)
- **Миграции**: встроенные SQL-скрипты в `migrations/` (применяются автоматически при старте с `DATABASE_URL` или вручную флагом `-migrate-only`)
- **Тесты**: `testing` + `net/http/httptest`
- **Ограничение доступа**: встроенный опциональный HTTP Basic Auth (`BASIC_AUTH_USER`, `BASIC_AUTH_PASS`)

## Быстрый старт

### Вариант 1: локально без БД (in-memory)
```powershell
go run ./cmd/server
```
Приложение будет доступно по адресу `http://localhost:8080`.

### Вариант 2: локально с PostgreSQL
1. Скопируйте `.env.example` в `.env` (или задайте переменные окружения в текущей оболочке).
2. Примените миграции и запустите сервер:
```powershell
$env:DATABASE_URL="postgres://reading_app:REPLACE_PASSWORD@localhost:5432/reading_log?sslmode=disable"
go run ./cmd/server -migrate-only
go run ./cmd/server
```
В `GET /healthz` в ответе появится `"storage":"postgres"`.

## Запуск автотестов

### Юнит- и HTTP-тесты (UI, API, валидация, Basic Auth)
```powershell
go test -v ./...
```

### Интеграционный тест сохранения в PostgreSQL после перезапуска
```powershell
$env:TEST_DATABASE_URL="postgres://reading_app:REPLACE_PASSWORD@localhost:5432/reading_log?sslmode=disable"
go test -v ./internal/store -run TestPostgresPersistenceAcrossRestart
```

## Приёмочные HTTP-сценарии (curl)

1. **Создание записи**:
```powershell
curl.exe -i -X POST http://localhost:8080/api/books `
  -H "Content-Type: application/json" `
  -d '{"title":"Designing Data-Intensive Applications","author":"Martin Kleppmann","total_pages":616,"current_page":45,"status":"reading","note":"Глава 2"}'
```
2. **Просмотр списка и фильтрация**:
```powershell
curl.exe -s "http://localhost:8080/api/books?status=reading"
```
3. **Просмотр карточки по ID**:
```powershell
curl.exe -s http://localhost:8080/api/books/1
```
4. **Изменение записи**:
```powershell
curl.exe -s -X PATCH http://localhost:8080/api/books/1 `
  -H "Content-Type: application/json" `
  -d '{"current_page":120,"note":"Дочитал главу 3"}'
```
5. **Ошибка ввода (`current_page > total_pages` -> HTTP 400)**:
```powershell
curl.exe -i -X POST http://localhost:8080/api/books `
  -H "Content-Type: application/json" `
  -d '{"title":"Test","author":"Author","total_pages":100,"current_page":150}'
```

## Подключение Read-Only MCP в Cursor
Подробная инструкция по созданию read-only пользователя PostgreSQL (`reading_mcp_ro`), настройке `.cursor/mcp.json` и сверке записи по `id` вынесена в [`docs/MCP_SETUP.md`](docs/MCP_SETUP.md).

## Публикация в GitHub и деплой на хостинг
1. Перед `git push` проверьте отсутствие секретов в рабочем каталоге и истории:
   - `.env` и `.cursor/mcp.json` не отслеживаются Git (`.gitignore`).
   - В репозитории нет реальных паролей, токенов или DSN (только плейсхолдеры `CHANGE_ME` / `REPLACE_PASSWORD`).
2. Для деплоя на Render (пошаговая инструкция — [`docs/RENDER_DEPLOY.md`](docs/RENDER_DEPLOY.md)):
   - Используйте `Dockerfile` и `render.yaml` (Render Blueprint автоматически создаёт Web Service + бесплатную PostgreSQL БД).
   - Подключите управляемую учебную PostgreSQL БД через переменную `DATABASE_URL`.
   - Задайте `BASIC_AUTH_USER` и `BASIC_AUTH_PASS` (или ограничьте доступ средствами хостинга/IP allowlist), чтобы закрыть неавторизованный доступ к UI и `/api/*` (эндпоинт `/healthz` остаётся открытым для health-check).
   - Для проверки защищённого приложения используйте:
     `curl.exe -u "<USER>:<PASS>" https://<APP_HOST>/api/books`
