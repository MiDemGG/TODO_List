package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go-todo-api/internal/model"
)

// ErrNotFound возвращается, когда задача с указанным ID не существует.
var ErrNotFound = errors.New("task not found")

// schema создаёт таблицу tasks при первом запуске приложения.
const schema = `
CREATE TABLE IF NOT EXISTS tasks (
    id          BIGSERIAL PRIMARY KEY,
    title       TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_done     BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);`

// Postgres — хранилище задач поверх database/sql и PostgreSQL.
type Postgres struct {
	db *sql.DB
}

// NewPostgres создаёт хранилище, использующее переданное подключение к БД.
func NewPostgres(db *sql.DB) *Postgres {
	return &Postgres{db: db}
}

// Init создаёт таблицу tasks, если она ещё не существует.
func (p *Postgres) Init(ctx context.Context) error {
	if _, err := p.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("init schema: %w", err)
	}
	return nil
}

// Create добавляет новую задачу и возвращает её в сохранённом виде.
func (p *Postgres) Create(ctx context.Context, in model.CreateTask) (model.Task, error) {
	const query = `
INSERT INTO tasks (title, description)
VALUES ($1, $2)
RETURNING id, title, description, is_done, created_at`

	var t model.Task
	if err := p.db.QueryRowContext(ctx, query, in.Title, in.Description).
		Scan(&t.ID, &t.Title, &t.Description, &t.IsDone, &t.CreatedAt); err != nil {
		return model.Task{}, fmt.Errorf("create task: %w", err)
	}
	t.CreatedAt = t.CreatedAt.UTC()
	return t, nil
}

// List возвращает все задачи, упорядоченные по ID.
func (p *Postgres) List(ctx context.Context) ([]model.Task, error) {
	const query = `SELECT id, title, description, is_done, created_at FROM tasks ORDER BY id`

	rows, err := p.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()

	tasks := make([]model.Task, 0)
	for rows.Next() {
		var t model.Task
		if err := rows.Scan(&t.ID, &t.Title, &t.Description, &t.IsDone, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		t.CreatedAt = t.CreatedAt.UTC()
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	return tasks, nil
}

// Get возвращает задачу по ID или ErrNotFound.
func (p *Postgres) Get(ctx context.Context, id int64) (model.Task, error) {
	const query = `SELECT id, title, description, is_done, created_at FROM tasks WHERE id = $1`

	var t model.Task
	err := p.db.QueryRowContext(ctx, query, id).
		Scan(&t.ID, &t.Title, &t.Description, &t.IsDone, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Task{}, ErrNotFound
	}
	if err != nil {
		return model.Task{}, fmt.Errorf("get task: %w", err)
	}
	t.CreatedAt = t.CreatedAt.UTC()
	return t, nil
}

// Update частично обновляет задачу: изменяются только переданные поля.
// Если задача не найдена, возвращается ErrNotFound.
func (p *Postgres) Update(ctx context.Context, id int64, in model.UpdateTask) (model.Task, error) {
	const query = `
UPDATE tasks
SET title       = COALESCE($2, title),
    description = COALESCE($3, description),
    is_done     = COALESCE($4, is_done)
WHERE id = $1
RETURNING id, title, description, is_done, created_at`

	var title, description, isDone any
	if in.Title != nil {
		title = *in.Title
	}
	if in.Description != nil {
		description = *in.Description
	}
	if in.IsDone != nil {
		isDone = *in.IsDone
	}

	var t model.Task
	err := p.db.QueryRowContext(ctx, query, id, title, description, isDone).
		Scan(&t.ID, &t.Title, &t.Description, &t.IsDone, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Task{}, ErrNotFound
	}
	if err != nil {
		return model.Task{}, fmt.Errorf("update task: %w", err)
	}
	t.CreatedAt = t.CreatedAt.UTC()
	return t, nil
}

// Delete удаляет задачу по ID или возвращает ErrNotFound.
func (p *Postgres) Delete(ctx context.Context, id int64) error {
	res, err := p.db.ExecContext(ctx, `DELETE FROM tasks WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
