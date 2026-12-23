package handlers

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/eklavyakiit/go-boilerplate/internal/middleware"
	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/eklavyakiit/go-boilerplate/internal/services"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
)

type Tasks struct {
	Service *services.Tasks
	Log     *slog.Logger
}

func (h Tasks) fail(w http.ResponseWriter, r *http.Request, err error) {
	utils.WriteError(w, r, h.Log, err)
}
func id(r *http.Request) (int64, error) {
	value, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || value < 1 {
		return 0, utils.Invalid("id", "use a positive integer")
	}
	return value, nil
}
func (h Tasks) CreateTask(w http.ResponseWriter, r *http.Request) {
	var input models.CreateTaskRequest
	if err := utils.DecodeJSON(r, &input); err != nil {
		h.fail(w, r, err)
		return
	}
	task, err := h.Service.Create(r.Context(), middleware.UserID(r.Context()), input, r.Header.Get("Idempotency-Key"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/api/v1/tasks/%d", task.ID))
	_ = utils.WriteJSON(w, 201, task)
}
func (h Tasks) GetTask(w http.ResponseWriter, r *http.Request) {
	taskID, err := id(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	task, err := h.Service.Get(r.Context(), middleware.UserID(r.Context()), taskID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	_ = utils.WriteJSON(w, 200, task)
}
func (h Tasks) GetTasks(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	q := models.TaskQuery{Search: query.Get("search"), Sort: query.Get("sort"), Limit: 20}
	if q.Sort == "" {
		q.Sort = "newest"
	}
	if raw := query.Get("completed"); raw != "" {
		if raw != "true" && raw != "false" {
			h.fail(w, r, utils.Invalid("completed", "use true or false"))
			return
		}
		value := raw == "true"
		q.Completed = &value
	}
	for _, item := range []struct {
		name     string
		target   *int
		min, max int
	}{{"limit", &q.Limit, 1, 100}, {"offset", &q.Offset, 0, 100000}} {
		if raw := query.Get(item.name); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil || parsed < item.min || parsed > item.max {
				h.fail(w, r, utils.Invalid(item.name, fmt.Sprintf("use an integer from %d to %d", item.min, item.max)))
				return
			}
			*item.target = parsed
		}
	}
	tasks, err := h.Service.List(r.Context(), middleware.UserID(r.Context()), q)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	_ = utils.WriteJSON(w, 200, struct {
		Items  []models.Task `json:"items"`
		Limit  int           `json:"limit"`
		Offset int           `json:"offset"`
	}{tasks, q.Limit, q.Offset})
}
func (h Tasks) Update(w http.ResponseWriter, r *http.Request) {
	taskID, err := id(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var input models.UpdateTaskRequest
	if err := utils.DecodeJSON(r, &input); err != nil {
		h.fail(w, r, err)
		return
	}
	task, err := h.Service.Update(r.Context(), middleware.UserID(r.Context()), taskID, input, r.Method == http.MethodPut)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	_ = utils.WriteJSON(w, 200, task)
}
func (h Tasks) Delete(w http.ResponseWriter, r *http.Request) {
	taskID, err := id(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if err = h.Service.Delete(r.Context(), middleware.UserID(r.Context()), taskID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(204)
}
func (h Tasks) Schedule(w http.ResponseWriter, r *http.Request) {
	taskID, err := id(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var input models.ReminderRequest
	if err = utils.DecodeJSON(r, &input); err != nil {
		h.fail(w, r, err)
		return
	}
	job, err := h.Service.Schedule(r.Context(), middleware.UserID(r.Context()), taskID, input.RunAt)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/api/v1/jobs/%d", job.ID))
	_ = utils.WriteJSON(w, 202, job)
}
func (h Tasks) Job(w http.ResponseWriter, r *http.Request) {
	jobID, err := id(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	job, err := h.Service.Job(r.Context(), middleware.UserID(r.Context()), jobID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	_ = utils.WriteJSON(w, 200, job)
}
