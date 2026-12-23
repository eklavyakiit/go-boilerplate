package services

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
)

type taskStore interface {
	CreateTask(context.Context, int64, models.CreateTaskRequest, string, []byte) (models.Task, error)
	Task(context.Context, int64, int64) (models.Task, error)
	Tasks(context.Context, int64, models.TaskQuery) ([]models.Task, error)
	UpdateTask(context.Context, int64, int64, models.UpdateTaskRequest) (models.Task, error)
	DeleteTask(context.Context, int64, int64) error
	Schedule(context.Context, int64, int64, time.Time) (models.Job, error)
	Job(context.Context, int64, int64) (models.Job, error)
}
type taskCache interface {
	Get(context.Context, int64, int64, func(context.Context) (models.Task, error)) (models.Task, error)
	Invalidate(context.Context, int64, int64)
}
type Tasks struct {
	store taskStore
	cache taskCache
}

func NewTasks(store taskStore, cache taskCache) *Tasks { return &Tasks{store, cache} }

func title(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || utf8.RuneCountInString(value) > 200 || strings.ContainsRune(value, 0) {
		return "", utils.Invalid("title", "use 1 to 200 characters without NUL")
	}
	return value, nil
}
func description(value string) error {
	if utf8.RuneCountInString(value) > 5000 || strings.ContainsRune(value, 0) {
		return utils.Invalid("description", "use at most 5000 characters without NUL")
	}
	return nil
}
func (s *Tasks) Create(ctx context.Context, owner int64, input models.CreateTaskRequest, key string) (models.Task, error) {
	var err error
	input.Title, err = title(input.Title)
	if err != nil {
		return models.Task{}, err
	}
	if err = description(input.Description); err != nil {
		return models.Task{}, err
	}
	if len(key) > 128 || strings.ContainsAny(key, " \t\r\n") {
		return models.Task{}, utils.Invalid("Idempotency-Key", "use up to 128 characters without whitespace")
	}
	body, err := json.Marshal(input)
	if err != nil {
		return models.Task{}, err
	}
	fingerprint := sha256.Sum256(body)
	return s.store.CreateTask(ctx, owner, input, key, fingerprint[:])
}
func (s *Tasks) List(ctx context.Context, owner int64, q models.TaskQuery) ([]models.Task, error) {
	if len(q.Search) > 200 || strings.ContainsRune(q.Search, 0) {
		return nil, utils.Invalid("search", "use at most 200 bytes without NUL")
	}
	return s.store.Tasks(ctx, owner, q)
}
func (s *Tasks) Get(ctx context.Context, owner, id int64) (models.Task, error) {
	if s.cache == nil {
		return s.store.Task(ctx, owner, id)
	}
	return s.cache.Get(ctx, owner, id, func(ctx context.Context) (models.Task, error) { return s.store.Task(ctx, owner, id) })
}
func (s *Tasks) Update(ctx context.Context, owner, id int64, input models.UpdateTaskRequest, replace bool) (models.Task, error) {
	if replace && (input.Title == nil || input.Description == nil || input.Completed == nil) {
		return models.Task{}, utils.Invalid("body", "PUT requires title, description and completed")
	}
	if input.Title == nil && input.Description == nil && input.Completed == nil {
		return models.Task{}, utils.Invalid("body", "provide at least one field")
	}
	if input.Title != nil {
		normalized, err := title(*input.Title)
		if err != nil {
			return models.Task{}, err
		}
		input.Title = &normalized
	}
	if input.Description != nil {
		if err := description(*input.Description); err != nil {
			return models.Task{}, err
		}
	}
	task, err := s.store.UpdateTask(ctx, owner, id, input)
	if err == nil && s.cache != nil {
		s.cache.Invalidate(ctx, owner, id)
	}
	return task, err
}
func (s *Tasks) Delete(ctx context.Context, owner, id int64) error {
	err := s.store.DeleteTask(ctx, owner, id)
	if err == nil && s.cache != nil {
		s.cache.Invalidate(ctx, owner, id)
	}
	return err
}
func (s *Tasks) Schedule(ctx context.Context, owner, id int64, at time.Time) (models.Job, error) {
	now := time.Now()
	if !at.After(now) || at.After(now.AddDate(1, 0, 0)) {
		return models.Job{}, utils.Invalid("run_at", "use a future timestamp within one year")
	}
	return s.store.Schedule(ctx, owner, id, at.UTC())
}
func (s *Tasks) Job(ctx context.Context, owner, id int64) (models.Job, error) {
	return s.store.Job(ctx, owner, id)
}
