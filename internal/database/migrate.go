package database

import (
	"errors"
	"fmt"

	"github.com/eklavyakiit/go-boilerplate/migrations"
	"github.com/golang-migrate/migrate/v4"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func Migrate(url string, steps int) (err error) {
	parsed, err := pgx.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("invalid DATABASE_URL")
	}
	db := stdlib.OpenDB(*parsed)
	// The migration driver owns its connection. Close also covers setup failures.
	defer db.Close()
	driver, err := migratepgx.WithInstance(db, &migratepgx.Config{})
	if err != nil {
		return err
	}
	source, err := iofs.New(migrations.Files, ".")
	if err != nil {
		_ = driver.Close()
		return err
	}
	runner, err := migrate.NewWithInstance("iofs", source, "pgx", driver)
	if err != nil {
		_ = source.Close()
		_ = driver.Close()
		return err
	}
	defer func() { a, b := runner.Close(); err = errors.Join(err, a, b) }()
	if steps == 0 {
		err = runner.Up()
	} else {
		err = runner.Steps(steps)
	}
	if errors.Is(err, migrate.ErrNoChange) {
		return nil
	}
	return err
}
