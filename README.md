# Журнал чтения книг (`reading-log`)

Мини-приложение для учёта книг, прогресса чтения (прочитанных страниц), обложек, оценок, жанров и заметок.

## Возможности
- **Карточки книг с обложками**: поддержка `http(s)`-ссылок, 4 встроенные SVG-обложки (`/covers/*.svg`) и автоматическая генерация монограммного фолбэка.
- **Полный CRUD**: создание, просмотр списка и карточки, редактирование и **удаление книги** (`POST /books/{id}/delete`, `DELETE /api/books/{id}`).
- **Демо-режим**: кнопка **«Загрузить демо-полку»** (`POST /demo/seed`, `POST /api/demo/seed`) или переменная окружения `DEMO_SEED=true` для автозаполнения пустой полки 5 книгами.
- **Полезные дополнения**:
  - панель статистики чтения (всего книг, в процессе, прочитано страниц, средняя оценка);
  - поиск по названию/автору/жанру/заметке (`?q=...`), фильтрация по статусу и сортировка (`?sort=updated|progress|rating|title`);
  - быстрые кнопки прогресса на карточке (`+10 стр.`, `+25 стр.`, `Завершить`);
  - оценка от 1 до 5 звёзд и жанр книги;
  - экспорт всей полки в JSON (`GET /api/books/export`).

## Стек
- **Backend & UI**: Go 1.25 (`net/http`, `html/template`, `embed`)
- **База данных**: PostgreSQL + `github.com/jackc/pgx/v5/stdlib` (`database/sql`)
- **Миграции**: встроенные SQL-скрипты в `migrations/` (`001_init.sql`, `002_add_book_details.sql`)
- **Тесты**: `testing` + `net/http/httptest`
- **Ограничение доступа**: встроенный опциональный HTTP Basic Auth (`BASIC_AUTH_USER`, `BASIC_AUTH_PASS`)

## Быстрый старт

### Вариант 1: локально без БД (in-memory)
```powershell
$env:DEMO_SEED="true"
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

### Юнит- и HTTP-тесты (UI, API, валидация, удаление, демо, Basic Auth)
```powershell
go test -v ./...
```

### Интеграционный тест сохранения в PostgreSQL после перезапуска
```powershell
$env:TEST_DATABASE_URL="postgres://reading_app:REPLACE_PASSWORD@localhost:5432/reading_log?sslmode=disable"
go test -v ./internal/store -run TestPostgresPersistenceAcrossRestart
```

## Основные HTTP-эндпоинты
- `GET /` — полка книг, статистика, фильтры, поиск (`?q=`), сортировка (`?sort=`)
- `POST /books` — создание книги
- `GET /books/{id}` — страница книги и форма редактирования
- `POST /books/{id}/update` — обновление книги
- `POST /books/{id}/progress` — быстрое обновление прогресса (`delta` / `action=finish`)
- `POST /books/{id}/delete` — удаление книги
- `POST /demo/seed` — загрузка 5 демо-книг
- `GET /healthz` — проверка состояния сервиса и хранилища
- `GET /api/books`, `POST /api/books`, `GET /api/books/{id}`, `PATCH /api/books/{id}`, `DELETE /api/books/{id}`
- `GET /api/books/export` — скачать библиотеку в формате JSON
- `POST /api/demo/seed` — загрузить демо-книги через API

## Подключение Read-Only MCP в Cursor
Инструкция по созданию read-only пользователя PostgreSQL (`reading_mcp_ro`), настройке `.cursor/mcp.json` и сверке записи по `id` вынесена в [`docs/MCP_SETUP.md`](docs/MCP_SETUP.md).

## Публикация в GitHub и деплой на Render
Пошаговая инструкция по публикации в GitHub и деплою через `render.yaml` / `Dockerfile` вынесена в [`docs/RENDER_DEPLOY.md`](docs/RENDER_DEPLOY.md).
