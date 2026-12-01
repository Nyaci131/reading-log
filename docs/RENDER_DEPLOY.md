# Деплой `reading-log` на Render

В репозитории уже подготовлены [`Dockerfile`](../Dockerfile), [`.dockerignore`](../.dockerignore) и Blueprint [`render.yaml`](../render.yaml).

## Шаг 1. Публикация репозитория на GitHub

Создайте пустой репозиторий на GitHub (без README/gitignore) и отправьте туда локальный репозиторий:

```powershell
cd C:\Users\User\.gemini\antigravity\scratch\reading-log
git remote add origin https://github.com/<ВАШ_ЛОГИН>/reading-log.git
git push -u origin main
```

## Шаг 2. Развёртывание через Render Blueprint (рекомендуется)

1. Откройте [Render Dashboard](https://dashboard.render.com/) -> **New +** -> **Blueprint**.
2. Подключите репозиторий `reading-log` и ветку `main`.
3. Render прочитает [`render.yaml`](../render.yaml) и создаст:
   - **PostgreSQL** `reading-log-db` (план `free`, база `reading_log`, пользователь `reading_app`);
   - **Web Service** `reading-log` (`runtime: docker`, `healthCheckPath: /healthz`, `PORT=10000`).
4. При запросе переменных окружения с `sync: false` обязательно заполните:
   - `BASIC_AUTH_USER` — логин для входа в приложение;
   - `BASIC_AUTH_PASS` — пароль для входа в приложение.
   *(Пока не заданы оба значения, доступ будет открытым; если задать только одно из двух, сервер завершится с ошибкой конфигурации).*
5. Нажмите **Apply** и дождитесь статуса **Live**. При первом старте приложение автоматически выполнит SQL-миграции (`migrations/001_init.sql`).

> **Важно про Free-план Render**: бесплатная БД PostgreSQL на Render действует 30 дней, а бесплатный Web Service «засыпает» при простое и просыпается за ~30–60 секунд при первом запросе.

## Шаг 3. Проверка развёрнутого приложения (приёмочные сценарии)

Подставьте ваш адрес (например, `https://reading-log.onrender.com`) и учётные данные Basic Auth:

1. **Проверка `/healthz` (без авторизации)**:
```powershell
curl.exe -s https://<ВАШ_СЕРВИС>.onrender.com/healthz
```
Ожидается: `{"status":"ok","storage":"postgres"}`.

2. **Проверка защиты от неавторизованного доступа (ожидается HTTP 401)**:
```powershell
curl.exe -i https://<ВАШ_СЕРВИС>.onrender.com/api/books
```

3. **Создание книги**:
```powershell
curl.exe -i -u "<USER>:<PASS>" -X POST https://<ВАШ_СЕРВИС>.onrender.com/api/books `
  -H "Content-Type: application/json" `
  -d '{"title":"DDIA","author":"Martin Kleppmann","total_pages":616,"current_page":45,"status":"reading","note":"Render check"}'
```

4. **Просмотр списка и карточки по ID**:
```powershell
curl.exe -s -u "<USER>:<PASS>" https://<ВАШ_СЕРВИС>.onrender.com/api/books
curl.exe -s -u "<USER>:<PASS>" https://<ВАШ_СЕРВИС>.onrender.com/api/books/1
```

5. **Изменение записи**:
```powershell
curl.exe -s -u "<USER>:<PASS>" -X PATCH https://<ВАШ_СЕРВИС>.onrender.com/api/books/1 `
  -H "Content-Type: application/json" `
  -d '{"current_page":120,"note":"Updated on Render"}'
```

6. **Проверка ошибки ввода (ожидается HTTP 400)**:
```powershell
curl.exe -i -u "<USER>:<PASS>" -X POST https://<ВАШ_СЕРВИС>.onrender.com/api/books `
  -H "Content-Type: application/json" `
  -d '{"title":"Invalid","author":"Test","total_pages":100,"current_page":200}'
```
