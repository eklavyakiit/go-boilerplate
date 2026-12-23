package services

import (
	"context"
	"errors"
	"testing"

	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
)

type createRecorder struct {
	taskStore
	owner int64
	title string
	key   string
}

func (s *createRecorder) CreateTask(_ context.Context, owner int64, input models.CreateTaskRequest, key string, _ []byte) (models.Task, error) {
	s.owner, s.title, s.key = owner, input.Title, key
	return models.Task{ID: 3, Title: input.Title}, nil
}
func TestCreateValidatesBeforeWriting(t *testing.T) {
	store := new(createRecorder)
	tasks := NewTasks(store, nil)
	_, err := tasks.Create(context.Background(), 42, models.CreateTaskRequest{Title: "   "}, "fixed-key")
	var problem *utils.Problem
	if !errors.As(err, &problem) || problem.Fields["title"] == "" || store.owner != 0 {
		t.Fatalf("invalid request reached persistence: %v", err)
	}
	task, err := tasks.Create(context.Background(), 42, models.CreateTaskRequest{Title: "  learn Go  "}, "fixed-key")
	if err != nil || task.ID != 3 || store.owner != 42 || store.title != "learn Go" || store.key != "fixed-key" {
		t.Fatalf("wrong persisted task: %+v %+v %v", store, task, err)
	}
}
