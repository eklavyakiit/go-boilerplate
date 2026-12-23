package models

import "time"

type Task struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Completed   bool      `json:"completed"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type User struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	PasswordHash string `json:"-"`
}

type Job struct {
	ID       int64     `json:"id"`
	TaskID   int64     `json:"task_id"`
	OwnerID  int64     `json:"-"`
	RunAt    time.Time `json:"run_at"`
	Status   string    `json:"status"`
	Attempts int       `json:"attempts"`
}
