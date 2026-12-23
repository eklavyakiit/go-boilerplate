package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eklavyakiit/go-boilerplate/internal/auth"
	"github.com/eklavyakiit/go-boilerplate/internal/cache"
	"github.com/eklavyakiit/go-boilerplate/internal/config"
	"github.com/eklavyakiit/go-boilerplate/internal/database"
	"github.com/eklavyakiit/go-boilerplate/internal/handlers"
	"github.com/eklavyakiit/go-boilerplate/internal/jobs"
	"github.com/eklavyakiit/go-boilerplate/internal/models"
	"github.com/eklavyakiit/go-boilerplate/internal/repository"
	"github.com/eklavyakiit/go-boilerplate/internal/routes"
	"github.com/eklavyakiit/go-boilerplate/internal/services"
	"github.com/eklavyakiit/go-boilerplate/internal/utils"
	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
)

func TestIntegration(t *testing.T) {
	databaseURL, redisURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_REDIS_URL")
	if databaseURL == "" || redisURL == "" {
		t.Skip("set TEST_DATABASE_URL and TEST_REDIS_URL for integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	control, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close(context.Background())
	schema := pgx.Identifier{"boilerplate_test_" + strconv.FormatInt(time.Now().UnixNano(), 10)}.Sanitize()
	if _, err = control.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := control.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	scoped, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	query := scoped.Query()
	query.Set("search_path", strings.Trim(schema, `"`))
	scoped.RawQuery = query.Encode()
	if err = database.Migrate(scoped.String(), 0); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := database.Migrate(scoped.String(), -1); err != nil {
			t.Error(err)
		}
	}()
	pool, err := database.Open(ctx, scoped.String(), 0, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	client, err := cache.Open(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err = client.Ping(ctx).Err(); err != nil {
		t.Fatal(err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	registry := prometheus.NewRegistry()
	store := repository.New(pool)
	secret, err := auth.RandomToken()
	if err != nil {
		t.Fatal(err)
	}
	tokens := auth.NewTokens(secret, time.Minute)
	identity, err := services.NewAuth(store, tokens, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	tasks := services.NewTasks(store, cache.NewTasks(client, time.Minute, registry, log))
	cfg := config.Config{Environment: "test", RateLimit: 100, AuthRateLimit: 20, RateWindow: time.Minute, MaxBody: 16384, RequestTimeout: 5 * time.Second}
	handler := routes.New(routes.Dependencies{Config: cfg, Log: log, Redis: client, Registry: registry, Tokens: tokens,
		Auth: handlers.Auth{Service: identity, Log: log}, Tasks: handlers.Tasks{Service: tasks, Log: log}})
	request := func(method, path, body, bearer, idem string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		r.RemoteAddr = fmt.Sprintf("[fd00::%x:%x:%x:%x]:1234", uint16(len(schema)), uint16(timeSeed>>32), uint16(timeSeed>>16), uint16(timeSeed))
		r.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		if idem != "" {
			r.Header.Set("Idempotency-Key", idem)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	credentials := models.Credentials{Email: "learner@example.test", Password: "a long test password"}
	input, _ := json.Marshal(credentials)
	if w := request("POST", "/api/v1/auth/register", string(input), "", ""); w.Code != 201 {
		t.Fatalf("register: %d %s", w.Code, w.Body)
	}
	accessResponse := request("POST", "/api/v1/auth/login", string(input), "", "")
	if accessResponse.Code != 200 {
		t.Fatalf("login: %d %s", accessResponse.Code, accessResponse.Body)
	}
	var session services.Session
	if err = json.Unmarshal(accessResponse.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if w := request("GET", "/api/v1/tasks", "", "", ""); w.Code != 401 {
		t.Fatalf("missing token: %d", w.Code)
	}
	if w := request("POST", "/api/v1/tasks", `{"title":"first","unknown":true}`, session.AccessToken, ""); w.Code != 400 {
		t.Fatalf("unknown field: %d", w.Code)
	}

	var wg sync.WaitGroup
	responses := make(chan *httptest.ResponseRecorder, 8)
	for range 8 {
		wg.Go(func() {
			responses <- request("POST", "/api/v1/tasks", `{"title":"first"}`, session.AccessToken, "one-task")
		})
	}
	wg.Wait()
	close(responses)
	var task models.Task
	for w := range responses {
		var got models.Task
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.ID < 1 {
			t.Fatalf("create: %d %s", w.Code, w.Body)
		}
		if task.ID != 0 && got.ID != task.ID {
			t.Fatal("idempotency created duplicate tasks")
		}
		task = got
	}
	if w := request("POST", "/api/v1/tasks", `{"title":"different"}`, session.AccessToken, "one-task"); w.Code != 409 {
		t.Fatalf("idempotency conflict: %d", w.Code)
	}
	other, err := identity.Register(ctx, models.Credentials{Email: "other@example.test", Password: credentials.Password})
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := tokens.Issue(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/tasks/%d", task.ID)
	for range 2 {
		if w := request("GET", path, "", session.AccessToken, ""); w.Code != 200 {
			t.Fatalf("get: %d %s", w.Code, w.Body)
		}
	}
	if w := request("GET", path, "", otherToken, ""); w.Code != 404 {
		t.Fatalf("ownership: %d", w.Code)
	}
	if w := request("PUT", path, `{"title":"incomplete"}`, session.AccessToken, ""); w.Code != 400 {
		t.Fatalf("partial PUT: %d", w.Code)
	}
	if w := request("PATCH", path, `{"completed":true}`, session.AccessToken, ""); w.Code != 200 {
		t.Fatalf("complete: %d %s", w.Code, w.Body)
	}
	if w := request("GET", path, "", session.AccessToken, ""); !strings.Contains(w.Body.String(), `"completed":true`) {
		t.Fatalf("cached stale task: %s", w.Body)
	}
	if w := request("GET", "/api/v1/tasks?completed=true&search=first&sort=title&limit=1", "", session.AccessToken, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"title":"first"`) {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}

	reminder, _ := json.Marshal(models.ReminderRequest{RunAt: time.Now().Add(1500 * time.Millisecond)})
	w := request("POST", path+"/reminders", string(reminder), session.AccessToken, "")
	var job models.Job
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &job) != nil {
		t.Fatalf("schedule: %d %s", w.Code, w.Body)
	}
	jobPath := w.Header().Get("Location")
	if w = request("GET", jobPath, "", otherToken, ""); w.Code != 404 {
		t.Fatalf("job ownership: %d", w.Code)
	}
	var attempts atomic.Int32
	worker := jobs.New(store, client, log, prometheus.NewRegistry(), func(context.Context, models.Job) error {
		if attempts.Add(1) == 1 {
			return errors.New("simulated transient delivery failure")
		}
		return nil
	})
	workerCtx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- worker.Run(workerCtx, 3) }()
	stopWorker := sync.OnceFunc(func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	defer stopWorker()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		w = request("GET", jobPath, "", session.AccessToken, "")
		if w.Code == 200 && strings.Contains(w.Body.String(), `"status":"succeeded"`) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if !strings.Contains(w.Body.String(), `"status":"succeeded"`) || attempts.Load() != 2 {
		t.Fatalf("job did not retry and succeed: %d %s, attempts=%d", w.Code, w.Body, attempts.Load())
	}
	stopWorker()
	_, outcome, err := store.ExecuteJob(ctx, job.ID, 0, func(context.Context, models.Job) error {
		t.Error("duplicate job delivered")
		return nil
	})
	if err != nil || outcome != "duplicate" {
		t.Fatalf("duplicate: %s %v", outcome, err)
	}
	owner, err := tokens.Verify(session.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	deadJob, err := store.Schedule(ctx, owner, task.ID, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	// Drive the SQL attempt transitions directly so this test does not sleep through backoff.
	for attempt := range 5 {
		deadJob, outcome, err = store.ExecuteJob(ctx, deadJob.ID, attempt, func(context.Context, models.Job) error {
			return errors.New("permanent delivery failure")
		})
		if err != nil || deadJob.Attempts != attempt+1 {
			t.Fatalf("failure transition %d: %s %v", attempt, outcome, err)
		}
	}
	if outcome != "dead" || deadJob.Status != "dead" {
		t.Fatalf("dead-letter transition: %s %+v", outcome, deadJob)
	}
	var pending bool
	if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM job_outbox WHERE job_id=$1)", deadJob.ID).Scan(&pending); err != nil || pending {
		t.Fatalf("dead job retained its outbox: %t %v", pending, err)
	}

	next, err := identity.Refresh(ctx, session.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = identity.Refresh(ctx, session.RefreshToken); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("refresh reuse: %v", err)
	}
	if _, err = identity.Refresh(ctx, next.RefreshToken); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatalf("refresh family remained active: %v", err)
	}
	if w = request("DELETE", path, "", session.AccessToken, ""); w.Code != 204 || w.Body.Len() != 0 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w = request("GET", path, "", session.AccessToken, ""); w.Code != 404 {
		t.Fatalf("deleted cached task: %d", w.Code)
	}

	limited := cfg
	limited.RateLimit = 1
	handler = routes.New(routes.Dependencies{Config: limited, Log: log, Redis: client, Registry: prometheus.NewRegistry(), Tokens: tokens})
	w = request("GET", "/api/v1/tasks", "", "", "")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("rate limit: %d", w.Code)
	}
}

var timeSeed = time.Now().UnixNano()
