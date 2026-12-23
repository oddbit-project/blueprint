// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

// Command dbx-sqlite is a runnable sample for the dbx package: it opens a
// SQLite database (no external service required), creates a users table,
// inserts two users through a dbx.Repository, counts them, fetches one by
// name with GetBy, and runs a Contains search.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/oddbit-project/blueprint/dbx"
	"github.com/oddbit-project/blueprint/provider/sqlite"
	"github.com/oddbit-project/gohan"
)

// User is the record type for the sample's users table.
type User struct {
	ID   int64  `db:"id,auto"`
	Name string `db:"name"`
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dir, err := os.MkdirTemp("", "blueprint-dbx-sample-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	dbPath := filepath.Join(dir, "sample.db")

	cfg := sqlite.NewClientConfig()
	cfg.DSN = dbPath

	client, err := sqlite.NewClient(cfg)
	if err != nil {
		return err
	}
	if err := client.Connect(); err != nil {
		return err
	}
	defer client.Disconnect()

	ctx := context.Background()

	const createUsers = `CREATE TABLE users (
		id   INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL
	)`
	if _, err := client.Db().ExecContext(ctx, createUsers); err != nil {
		return err
	}

	q, err := dbx.FromClient(client)
	if err != nil {
		return err
	}

	repo, err := dbx.NewRepository[User](q, "users")
	if err != nil {
		return err
	}

	if err := repo.Insert(ctx, &User{Name: "alice"}); err != nil {
		return err
	}
	if err := repo.Insert(ctx, &User{Name: "bob"}); err != nil {
		return err
	}

	count, err := repo.Count(ctx, nil)
	if err != nil {
		return err
	}
	fmt.Printf("count=%d\n", count)

	alice, err := repo.GetBy(ctx, map[string]any{"name": "alice"})
	if err != nil {
		return err
	}
	fmt.Printf("name=%s\n", alice.Name)

	found, err := repo.List(ctx, repo.Select().Where(gohan.Col("name").Contains("ali")))
	if err != nil {
		return err
	}
	fmt.Printf("found=%d\n", len(found))
	return nil
}
