//go:build integration

package testutil

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// StartPostgres starts a disposable database and applies the project migrations with Flyway.
func StartPostgres(t *testing.T, migrations string) *gorm.DB {
	t.Helper()
	migrations, err := filepath.Abs(migrations)
	if err != nil {
		t.Fatal(err)
	}
	const password = "windsong-test"
	container := docker(t, "run", "--detach", "--rm", "--publish", "127.0.0.1::5432",
		"--env", "POSTGRES_PASSWORD="+password, "postgres:16-alpine")
	t.Cleanup(func() {
		docker(t, "stop", "--time", "2", container)
	})
	address := docker(t, "port", container, "5432/tcp")
	dsn := fmt.Sprintf("postgres://postgres:%s@%s/postgres?sslmode=disable", password, address)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		if err = sqlDB.PingContext(ctx); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("temporary PostgreSQL did not start: %v", err)
		case <-time.After(200 * time.Millisecond):
		}
	}
	output := docker(t, "run", "--rm", "--network", "container:"+container,
		"--mount", "type=bind,source="+migrations+",target=/flyway/sql,readonly",
		"flyway/flyway:10", "-url=jdbc:postgresql://127.0.0.1:5432/postgres",
		"-user=postgres", "-password="+password, "migrate")
	t.Log(output)
	return db
}

func docker(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s\n%s", args[0], err, output, stderr.String())
	}
	return strings.TrimSpace(string(output))
}
