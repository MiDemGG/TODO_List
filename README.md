# go-todo-api

Минималистичный REST API для управления списком задач (To-Do List) на Go и PostgreSQL.

Проект написан с упором на **стандартную библиотеку Go**: роутинг, HTTP-сервер, работа с JSON, структурное логирование и слой `database/sql` реализованы без фреймворков. Из внешних зависимостей подключен только драйвер `pgx` для работы с PostgreSQL.

![Go Version](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white)
![License](https://img.shields.io/badge/License-MIT-green.svg)

---

## Возможности

- Полный **CRUD** для задач: создание, получение списка, просмотр одной задачи, частичное обновление (`PATCH`) и удаление.
- **Роутинг на стандартном `net/http`** (поддержка HTTP-методов и параметров пути `GET /tasks/{id}` из Go 1.22+).
- **Хранение данных в PostgreSQL** через стандартный интерфейс `database/sql` и драйвер `pgx/v5/stdlib`.
- **Автоматическая инициализация схемы**: таблица `tasks` создается при старте приложения (`CREATE TABLE IF NOT EXISTS`), без необходимости настраивать отдельные инструменты миграций.
- **Слоистая архитектура** (`handler` → `storage` → `PostgreSQL`) без смешивания HTTP-логики и SQL-запросов.
- **Структурное логирование** входящих запросов и ошибок через `log/slog`.
- **Graceful shutdown** по сигналам `SIGINT` / `SIGTERM` с корректным закрытием соединений с БД.

---

## Технологический стек

| Компонент | Решение |
| :--- | :--- |
| Язык | Go 1.22+ |
| HTTP-сервер и роутер | `net/http` (stdlib) |
| Сериализация JSON | `encoding/json` (stdlib) |
| Логирование | `log/slog` (stdlib) |
| База данных | PostgreSQL 16 |
| Работа с БД | `database/sql` (stdlib) + `github.com/jackc/pgx/v5/stdlib` |
| Локальное окружение | Docker Compose (для запуска PostgreSQL) |

---

## Архитектура и структура проекта

```mermaid
flowchart LR
    Client["Client (curl / Postman)"] --> Server["http.Server (:8080)"]
    Server --> MW["Logging Middleware (log/slog)"]
    MW --> Handler["Task Handler (internal/handler)"]
    Handler --> Storage["Postgres Storage (internal/storage)"]
    Storage -->|"database/sql + pgx"| DB[("PostgreSQL")]
```

```text
.
├── cmd/
│   └── api/
│       └── main.go            # точка входа, подключение к БД, запуск сервера и graceful shutdown
├── internal/
│   ├── model/
│   │   └── task.go            # структура Task и DTO для входящих запросов
│   ├── storage/
│   │   └── postgres.go        # инициализация таблицы и SQL-запросы (CRUD)
│   └── handler/
│       └── task.go            # HTTP-хендлеры, валидация, кодирование JSON, middleware
├── docker-compose.yml         # контейнер с PostgreSQL
├── .env.example               # пример переменных окружения
├── go.mod
└── README.md
```

---

## Схема базы данных

При первом запуске приложение автоматически создает таблицу `tasks`:

```sql
CREATE TABLE IF NOT EXISTS tasks (
    id          BIGSERIAL PRIMARY KEY,
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_done     BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

---

## Требования

- **Go 1.22** или выше
- **Docker** и **Docker Compose** (или локально установленный PostgreSQL)

---

## Быстрый старт

### 1. Клонируйте репозиторий

```bash
git clone [https://github.com/](https://github.com/)<your-username>/go-todo-api.git
cd go-todo-api
```

### 2. Поднимите PostgreSQL

```bash
docker compose up -d
```

### 3. Задайте переменные окружения

Скопируйте пример или экспортируйте переменные в терминале:

```bash
export HTTP_ADDR=":8080"
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/todo?sslmode=disable"
```

| Переменная | Описание | Значение по умолчанию |
| :--- | :--- | :--- |
| `HTTP_ADDR` | Адрес и порт HTTP-сервера | `:8080` |
| `DATABASE_URL` | Строка подключения к PostgreSQL (DSN) | `postgres://postgres:postgres@localhost:5432/todo?sslmode=disable` |

### 4. Запустите сервер

```bash
go run ./cmd/api
```

После запуска API будет доступно по адресу `http://localhost:8080`.

---

## Документация API

### Список эндпоинтов

| Метод | Путь | Описание | Успешный статус |
| :--- | :--- | :--- | :--- |
| `POST` | `/tasks` | Создать новую задачу | `201 Created` |
| `GET` | `/tasks` | Получить список всех задач | `200 OK` |
| `GET` | `/tasks/{id}` | Получить задачу по ID | `200 OK` |
| `PATCH` | `/tasks/{id}` | Частично обновить задачу (`title`, `description`, `is_done`) | `200 OK` |
| `DELETE` | `/tasks/{id}` | Удалить задачу по ID | `204 No Content` |

---

### Примеры запросов (`curl`)

#### Создать задачу

```bash
curl -X POST http://localhost:8080/tasks \
  -H "Content-Type: application/json" \
  -d '{
    "title": "Выложить проект на GitHub",
    "description": "Проверить README и запушить код"
  }'
```

Ответ (`201 Created`):

```json
{
  "id": 1,
  "title": "Выложить проект на GitHub",
  "description": "Проверить README и запушить код",
  "is_done": false,
  "created_at": "2026-12-30T15:00:00Z"
}
```

#### Получить все задачи

```bash
curl http://localhost:8080/tasks
```

Ответ (`200 OK`):

```json
[
  {
    "id": 1,
    "title": "Выложить проект на GitHub",
    "description": "Проверить README и запушить код",
    "is_done": false,
    "created_at": "2026-12-30T15:00:00Z"
  }
]
```

#### Получить задачу по ID

```bash
curl http://localhost:8080/tasks/1
```

#### Обновить задачу (например, отметить выполненной)

В `PATCH` можно передавать только те поля, которые нужно изменить:

```bash
curl -X PATCH http://localhost:8080/tasks/1 \
  -H "Content-Type: application/json" \
  -d '{
    "is_done": true
  }'
```

Ответ (`200 OK`):

```json
{
  "id": 1,
  "title": "Выложить проект на GitHub",
  "description": "Проверить README и запушить код",
  "is_done": true,
  "created_at": "2026-12-30T15:00:00Z"
}
```

#### Удалить задачу

```bash
curl -i -X DELETE http://localhost:8080/tasks/1
```

Ответ: `204 No Content`.

---

### Формат ошибок

Все ошибки возвращаются в едином JSON-формате с соответствующим HTTP-кодом (`400 Bad Request`, `404 Not Found`, `500 Internal Server Error`):

```json
{
  "error": "task not found"
}
```

---

## Планы по развитию (Roadmap)

- [ ] Фильтрация списка задач (`?is_done=true/false`) и пагинация (`?limit=&offset=`)
- [ ] Регистрация пользователей и аутентификация по JWT
- [ ] Миграции базы данных (`goose` / `golang-migrate`)
- [ ] Юнит- и интеграционные тесты (`httptest`, `testcontainers-go`)
- [ ] Документация OpenAPI / Swagger
- [ ] `Dockerfile` для сборки и запуска приложения в контейнере

---
