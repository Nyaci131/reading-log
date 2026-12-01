# Журнал чтения книг (`reading-log`)

Мини-приложение для учёта книг, прогресса чтения (прочитанных страниц), статуса и заметок.

## Стек
- Go 1.24+ (`net/http`, `html/template`, `embed`)
- PostgreSQL (опционально через `DATABASE_URL`; без `DATABASE_URL` используется in-memory хранилище)
- Автотесты на стандартном `testing` + `net/http/httptest`

## Быстрый старт (без БД, in-memory)

```powershell
go run ./cmd/server
```

Приложение откроется на `http://localhost:8080`.

## Запуск автотестов

```powershell
go test -v ./...
```

## Основные HTTP-эндпоинты
- `GET /` — список книг, фильтр по статусу (`?status=planned|reading|finished`), форма добавления
- `GET /books/{id}` — страница книги и форма редактирования
- `GET /healthz` — проверка состояния сервиса и хранилища
- `GET /api/books` — JSON-список книг
- `POST /api/books` — создание книги (`title`, `author`, `total_pages`, `current_page`, `status`, `note`)
- `GET /api/books/{id}` — получение книги по ID
- `PATCH /api/books/{id}` — обновление записи
