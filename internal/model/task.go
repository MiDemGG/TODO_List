package model

import "time"

// Task — задача списка дел, хранящаяся в базе данных.
type Task struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	IsDone      bool      `json:"is_done"`
	CreatedAt   time.Time `json:"created_at"`
}

// CreateTask — тело запроса на создание задачи.
type CreateTask struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// UpdateTask — тело запроса на частичное обновление задачи.
// Поля, оставленные nil, не изменяются.
type UpdateTask struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
	IsDone      *bool   `json:"is_done"`
}
