package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-todo-api/internal/handler"
	"go-todo-api/internal/model"
	"go-todo-api/internal/storage"
)

var fixedTime = time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)

// fakeStore — in-memory реализация handler.TaskStore для тестов.
type fakeStore struct {
	tasks  map[int64]model.Task
	nextID int64
	err    error
}

func newFakeStore() *fakeStore {
	return &fakeStore{tasks: make(map[int64]model.Task), nextID: 1}
}

func (f *fakeStore) Create(_ context.Context, in model.CreateTask) (model.Task, error) {
	if f.err != nil {
		return model.Task{}, f.err
	}
	t := model.Task{
		ID:          f.nextID,
		Title:       in.Title,
		Description: in.Description,
		CreatedAt:   fixedTime,
	}
	f.nextID++
	f.tasks[t.ID] = t
	return t, nil
}

func (f *fakeStore) List(_ context.Context) ([]model.Task, error) {
	if f.err != nil {
		return nil, f.err
	}
	if len(f.tasks) == 0 {
		return nil, nil
	}
	tasks := make([]model.Task, 0, len(f.tasks))
	for id := int64(1); id < f.nextID; id++ {
		if t, ok := f.tasks[id]; ok {
			tasks = append(tasks, t)
		}
	}
	return tasks, nil
}

func (f *fakeStore) Get(_ context.Context, id int64) (model.Task, error) {
	if f.err != nil {
		return model.Task{}, f.err
	}
	t, ok := f.tasks[id]
	if !ok {
		return model.Task{}, storage.ErrNotFound
	}
	return t, nil
}

func (f *fakeStore) Update(_ context.Context, id int64, in model.UpdateTask) (model.Task, error) {
	if f.err != nil {
		return model.Task{}, f.err
	}
	t, ok := f.tasks[id]
	if !ok {
		return model.Task{}, storage.ErrNotFound
	}
	if in.Title != nil {
		t.Title = *in.Title
	}
	if in.Description != nil {
		t.Description = *in.Description
	}
	if in.IsDone != nil {
		t.IsDone = *in.IsDone
	}
	f.tasks[id] = t
	return t, nil
}

func (f *fakeStore) Delete(_ context.Context, id int64) error {
	if f.err != nil {
		return f.err
	}
	if _, ok := f.tasks[id]; !ok {
		return storage.ErrNotFound
	}
	delete(f.tasks, id)
	return nil
}

func newTestServer(store handler.TaskStore) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return handler.LoggingMiddleware(logger, handler.NewTaskHandler(store, logger).Routes())
}

func doRequest(t *testing.T, srv http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return v
}

func TestCreateTask(t *testing.T) {
	store := newFakeStore()
	srv := newTestServer(store)

	rec := doRequest(t, srv, http.MethodPost, "/tasks",
		`{"title":"  Выложить проект на GitHub  ","description":"Проверить README"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}

	got := decodeJSON[model.Task](t, rec)
	if got.ID != 1 || got.Title != "Выложить проект на GitHub" || got.Description != "Проверить README" {
		t.Errorf("unexpected task: %+v", got)
	}
	if got.IsDone {
		t.Error("new task must not be done")
	}
	if !got.CreatedAt.Equal(fixedTime) {
		t.Errorf("created_at = %v, want %v", got.CreatedAt, fixedTime)
	}
}

func TestCreateTaskValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty body", body: ""},
		{name: "malformed json", body: `{"title":`},
		{name: "missing title", body: `{"description":"no title"}`},
		{name: "blank title", body: `{"title":"   "}`},
		{name: "unknown field", body: `{"title":"ok","priority":1}`},
		{name: "trailing data", body: `{"title":"ok"}{"title":"second"}`},
		{name: "wrong type", body: `{"title":123}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newFakeStore()
			srv := newTestServer(store)

			rec := doRequest(t, srv, http.MethodPost, "/tasks", tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			got := decodeJSON[map[string]string](t, rec)
			if got["error"] == "" {
				t.Errorf("expected non-empty error, got %q", rec.Body.String())
			}
			if len(store.tasks) != 0 {
				t.Errorf("store must stay empty, got %d tasks", len(store.tasks))
			}
		})
	}
}

func TestListTasksEmpty(t *testing.T) {
	srv := newTestServer(newFakeStore())

	rec := doRequest(t, srv, http.MethodGet, "/tasks", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Errorf("body = %q, want []", body)
	}
}

func TestListAndGetTask(t *testing.T) {
	store := newFakeStore()
	srv := newTestServer(store)

	rec := doRequest(t, srv, http.MethodPost, "/tasks", `{"title":"Первая","description":"Описание"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d", rec.Code)
	}

	rec = doRequest(t, srv, http.MethodGet, "/tasks", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d", rec.Code)
	}
	tasks := decodeJSON[[]model.Task](t, rec)
	if len(tasks) != 1 || tasks[0].Title != "Первая" {
		t.Fatalf("unexpected list: %+v", tasks)
	}

	rec = doRequest(t, srv, http.MethodGet, "/tasks/1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d", rec.Code)
	}
	task := decodeJSON[model.Task](t, rec)
	if task.ID != 1 || task.Title != "Первая" || task.Description != "Описание" {
		t.Errorf("unexpected task: %+v", task)
	}
}

func TestGetTaskErrors(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantError  string
	}{
		{name: "not found", path: "/tasks/999", wantStatus: http.StatusNotFound, wantError: "task not found"},
		{name: "non-numeric id", path: "/tasks/abc", wantStatus: http.StatusBadRequest, wantError: "invalid task id"},
		{name: "zero id", path: "/tasks/0", wantStatus: http.StatusBadRequest, wantError: "invalid task id"},
		{name: "negative id", path: "/tasks/-1", wantStatus: http.StatusBadRequest, wantError: "invalid task id"},
		{name: "plus sign", path: "/tasks/+1", wantStatus: http.StatusBadRequest, wantError: "invalid task id"},
		{name: "leading zero", path: "/tasks/01", wantStatus: http.StatusBadRequest, wantError: "invalid task id"},
		{name: "overflow id", path: "/tasks/99999999999999999999999", wantStatus: http.StatusBadRequest, wantError: "invalid task id"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newTestServer(newFakeStore())

			rec := doRequest(t, srv, http.MethodGet, tt.path, "")

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			got := decodeJSON[map[string]string](t, rec)
			if got["error"] != tt.wantError {
				t.Errorf("error = %q, want %q", got["error"], tt.wantError)
			}
		})
	}
}

func TestPatchTask(t *testing.T) {
	store := newFakeStore()
	srv := newTestServer(store)

	rec := doRequest(t, srv, http.MethodPost, "/tasks", `{"title":"Задача","description":"Старое описание"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d", rec.Code)
	}

	tests := []struct {
		name       string
		body       string
		wantTitle  string
		wantDesc   string
		wantIsDone bool
	}{
		{
			name:       "mark done only",
			body:       `{"is_done":true}`,
			wantTitle:  "Задача",
			wantDesc:   "Старое описание",
			wantIsDone: true,
		},
		{
			name:       "update title and description",
			body:       `{"title":" Новая задача ","description":""}`,
			wantTitle:  "Новая задача",
			wantDesc:   "",
			wantIsDone: true,
		},
		{
			name:       "unmark done",
			body:       `{"is_done":false}`,
			wantTitle:  "Новая задача",
			wantDesc:   "",
			wantIsDone: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(t, srv, http.MethodPatch, "/tasks/1", tt.body)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
			}
			got := decodeJSON[model.Task](t, rec)
			if got.Title != tt.wantTitle || got.Description != tt.wantDesc || got.IsDone != tt.wantIsDone {
				t.Errorf("unexpected task: %+v", got)
			}
		})
	}
}

func TestPatchTaskValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "empty object", body: `{}`},
		{name: "only nulls", body: `{"title":null,"description":null,"is_done":null}`},
		{name: "empty title", body: `{"title":""}`},
		{name: "blank title", body: `{"title":"   "}`},
		{name: "unknown field", body: `{"is_done":true,"foo":"bar"}`},
		{name: "malformed json", body: `{`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newFakeStore()
			srv := newTestServer(store)
			doRequest(t, srv, http.MethodPost, "/tasks", `{"title":"Задача"}`)

			rec := doRequest(t, srv, http.MethodPatch, "/tasks/1", tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if store.tasks[1].Title != "Задача" {
				t.Errorf("task must not change on invalid patch: %+v", store.tasks[1])
			}
		})
	}
}

func TestPatchNotFound(t *testing.T) {
	srv := newTestServer(newFakeStore())

	rec := doRequest(t, srv, http.MethodPatch, "/tasks/42", `{"is_done":true}`)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if got := decodeJSON[map[string]string](t, rec); got["error"] != "task not found" {
		t.Errorf("error = %q", got["error"])
	}
}

func TestDeleteTask(t *testing.T) {
	store := newFakeStore()
	srv := newTestServer(store)
	doRequest(t, srv, http.MethodPost, "/tasks", `{"title":"Удалить"}`)

	rec := doRequest(t, srv, http.MethodDelete, "/tasks/1", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}

	rec = doRequest(t, srv, http.MethodDelete, "/tasks/1", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("second delete status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if got := decodeJSON[map[string]string](t, rec); got["error"] != "task not found" {
		t.Errorf("error = %q", got["error"])
	}
}

func TestUnknownRoutesAndMethodsReturnJSON(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantAllow  string
		wantError  string
	}{
		{name: "unknown path", method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound, wantError: "not found"},
		{name: "unknown nested path", method: http.MethodGet, path: "/tasks/1/extra", wantStatus: http.StatusNotFound, wantError: "not found"},
		{name: "trailing slash", method: http.MethodGet, path: "/tasks/", wantStatus: http.StatusNotFound, wantError: "not found"},
		{name: "method not allowed on collection", method: http.MethodPut, path: "/tasks", wantStatus: http.StatusMethodNotAllowed, wantAllow: "GET, HEAD, POST", wantError: "method not allowed"},
		{name: "patch collection", method: http.MethodPatch, path: "/tasks", wantStatus: http.StatusMethodNotAllowed, wantAllow: "GET, HEAD, POST", wantError: "method not allowed"},
		{name: "post item", method: http.MethodPost, path: "/tasks/1", wantStatus: http.StatusMethodNotAllowed, wantAllow: "GET, HEAD, PATCH, DELETE", wantError: "method not allowed"},
		{name: "put item", method: http.MethodPut, path: "/tasks/1", wantStatus: http.StatusMethodNotAllowed, wantAllow: "GET, HEAD, PATCH, DELETE", wantError: "method not allowed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newTestServer(newFakeStore())

			rec := doRequest(t, srv, tt.method, tt.path, "")

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}
			if tt.wantAllow != "" && rec.Header().Get("Allow") != tt.wantAllow {
				t.Errorf("Allow = %q, want %q", rec.Header().Get("Allow"), tt.wantAllow)
			}
			if got := decodeJSON[map[string]string](t, rec); got["error"] != tt.wantError {
				t.Errorf("error = %q, want %q", got["error"], tt.wantError)
			}
		})
	}
}

func TestStoreErrorsReturn500(t *testing.T) {
	store := newFakeStore()
	store.err = errors.New("connection lost")
	srv := newTestServer(store)

	tests := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodPost, path: "/tasks", body: `{"title":"Задача"}`},
		{method: http.MethodGet, path: "/tasks", body: ""},
		{method: http.MethodGet, path: "/tasks/1", body: ""},
		{method: http.MethodPatch, path: "/tasks/1", body: `{"is_done":true}`},
		{method: http.MethodDelete, path: "/tasks/1", body: ""},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rec := doRequest(t, srv, tt.method, tt.path, tt.body)

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusInternalServerError, rec.Body.String())
			}
			got := decodeJSON[map[string]string](t, rec)
			if got["error"] != "internal server error" {
				t.Errorf("error = %q, want %q", got["error"], "internal server error")
			}
		})
	}
}
