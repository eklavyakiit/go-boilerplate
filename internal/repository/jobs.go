package repository

import (
	"context"
	"errors"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/jackc/pgx/v5"
)

const jobColumns = "id,task_id,owner_id,run_at,status,attempts"

func scanJob(row pgx.Row) (models.Job, error) {
	var job models.Job
	err := row.Scan(&job.ID, &job.TaskID, &job.OwnerID, &job.RunAt, &job.Status, &job.Attempts)
	job.RunAt = job.RunAt.UTC()
	return job, err
}
func (s *Store) Schedule(ctx context.Context, owner, task int64, at time.Time) (models.Job, error) {
	var job models.Job
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		var err error
		job, err = scanJob(tx.QueryRow(ctx, `INSERT INTO jobs(owner_id,task_id,run_at)
   SELECT owner_id,id,$3 FROM tasks WHERE owner_id=$1 AND id=$2 FOR KEY SHARE RETURNING `+jobColumns, owner, task, at))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO job_outbox(job_id,available_at) VALUES($1,$2)", job.ID, at)
		return err
	})
	return job, dbError("schedule reminder", err)
}
func (s *Store) Job(ctx context.Context, owner, id int64) (models.Job, error) {
	job, err := scanJob(s.pool.QueryRow(ctx, "SELECT "+jobColumns+" FROM jobs WHERE owner_id=$1 AND id=$2", owner, id))
	return job, dbError("get job", err)
}

// Republish until the SQL job reaches a terminal state. Redis loss can delay
// delivery, but it cannot erase a committed reminder.
func (s *Store) PublishDue(ctx context.Context, send func(context.Context, int64, int) error) (bool, error) {
	var found bool
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		var id int64
		var attempt int
		err := tx.QueryRow(ctx, `SELECT o.job_id,j.attempts FROM job_outbox o JOIN jobs j ON j.id=o.job_id
   WHERE o.available_at<=now() ORDER BY o.available_at,o.job_id LIMIT 1 FOR UPDATE OF o SKIP LOCKED`).Scan(&id, &attempt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		if err = send(ctx, id, attempt); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE job_outbox SET available_at=now()+interval '2 minutes' WHERE job_id=$1", id)
		return err
	})
	return found, err
}

// The producer includes the attempt number so duplicates from an earlier
// delivery cannot consume a scheduled retry.
func (s *Store) ExecuteJob(ctx context.Context, id int64, attempt int, deliver func(context.Context, models.Job) error) (models.Job, string, error) {
	var job models.Job
	outcome := "duplicate"
	err := s.transaction(ctx, func(tx pgx.Tx) error {
		var err error
		job, err = scanJob(tx.QueryRow(ctx, "SELECT "+jobColumns+" FROM jobs WHERE id=$1 FOR UPDATE", id))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if job.Status != "queued" || attempt != job.Attempts {
			return nil
		}
		job.Attempts++
		if deliver != nil {
			err = deliver(ctx, job)
		}
		if err == nil {
			outcome = "succeeded"
		} else if job.Attempts >= 5 {
			outcome = "dead"
		} else {
			outcome = "retry"
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if outcome == "retry" {
			backoff := time.Second * time.Duration(1<<job.Attempts)
			_, err = tx.Exec(ctx, "UPDATE job_outbox SET available_at=now()+$2::bigint*interval '1 millisecond' WHERE job_id=$1", id, backoff.Milliseconds())
		} else {
			job.Status = outcome
			_, err = tx.Exec(ctx, "DELETE FROM job_outbox WHERE job_id=$1", id)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE jobs SET attempts=$2,status=$3 WHERE id=$1", id, job.Attempts, job.Status)
		return err
	})
	return job, outcome, err
}
