package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
	"github.com/jackc/pgx/v5"
)

const taskColumns = "id,title,description,completed,created_at,updated_at"

func scanTask(row pgx.Row) (models.Task, error) {
	var t models.Task
	err := row.Scan(&t.ID, &t.Title, &t.Description, &t.Completed, &t.CreatedAt, &t.UpdatedAt)
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	return t, dbError("read task", err)
}

func (s *Store) CreateTask(ctx context.Context, owner int64, input models.CreateTaskRequest, key string, fingerprint []byte) (models.Task, error) {
	var result models.Task
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		if key != "" {
			// The unique key serializes concurrent requests before either can create a task.
			_, err := tx.Exec(ctx, `INSERT INTO idempotency_keys(owner_id,operation,key,fingerprint)
    VALUES($1,'create_task',$2,$3) ON CONFLICT DO NOTHING`, owner, key, fingerprint)
			if err != nil {
				return err
			}
			var existing, body []byte
			err = tx.QueryRow(ctx, `SELECT fingerprint,response FROM idempotency_keys
    WHERE owner_id=$1 AND operation='create_task' AND key=$2 FOR UPDATE`, owner, key).Scan(&existing, &body)
			if err != nil {
				return err
			}
			if !bytes.Equal(existing, fingerprint) {
				return utils.ErrConflict
			}
			if body != nil {
				return json.Unmarshal(body, &result)
			}
		}
		created, err := scanTask(tx.QueryRow(ctx, "INSERT INTO tasks(owner_id,title,description) VALUES($1,$2,$3) RETURNING "+taskColumns, owner, input.Title, input.Description))
		if err != nil {
			return err
		}
		result = created
		if key == "" {
			return nil
		}
		body, err := json.Marshal(result)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE idempotency_keys SET response=$3 WHERE owner_id=$1 AND operation='create_task' AND key=$2`, owner, key, body)
		return err
	})
	return result, dbError("create task transaction", err)
}

func (s *Store) Task(ctx context.Context, owner, id int64) (models.Task, error) {
	return scanTask(s.pool.QueryRow(ctx, "SELECT "+taskColumns+" FROM tasks WHERE owner_id=$1 AND id=$2", owner, id))
}

func (s *Store) Tasks(ctx context.Context, owner int64, q models.TaskQuery) ([]models.Task, error) {
	order, ok := map[string]string{"newest": "created_at DESC,id DESC", "oldest": "created_at,id", "title": "title,id"}[q.Sort]
	if !ok {
		return nil, utils.Invalid("sort", "use newest, oldest or title")
	}
	sql := fmt.Sprintf(`SELECT %s FROM tasks WHERE owner_id=$1 AND ($2::boolean IS NULL OR completed=$2)
 AND ($3='' OR strpos(lower(title),lower($3))>0 OR strpos(lower(description),lower($3))>0)
 ORDER BY %s LIMIT $4 OFFSET $5`, taskColumns, order)
	rows, err := s.pool.Query(ctx, sql, owner, q.Completed, q.Search, q.Limit, q.Offset)
	if err != nil {
		return nil, dbError("list tasks", err)
	}
	defer rows.Close()
	tasks := make([]models.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, dbError("iterate tasks", rows.Err())
}

func (s *Store) UpdateTask(ctx context.Context, owner, id int64, input models.UpdateTaskRequest) (models.Task, error) {
	return scanTask(s.pool.QueryRow(ctx, `UPDATE tasks SET title=COALESCE($3,title),description=COALESCE($4,description),
  completed=COALESCE($5,completed),updated_at=now() WHERE owner_id=$1 AND id=$2 RETURNING `+taskColumns,
		owner, id, input.Title, input.Description, input.Completed))
}
func (s *Store) DeleteTask(ctx context.Context, owner, id int64) error {
	tag, err := s.pool.Exec(ctx, "DELETE FROM tasks WHERE owner_id=$1 AND id=$2", owner, id)
	if err != nil {
		return dbError("delete task", err)
	}
	if tag.RowsAffected() == 0 {
		return utils.ErrNotFound
	}
	return nil
}
