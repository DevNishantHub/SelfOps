package chat

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/DevNishantHub/SelfOps/Backend/internal/database"
	"github.com/DevNishantHub/SelfOps/Backend/internal/habtrack"
	"github.com/DevNishantHub/SelfOps/Backend/internal/users/userstest"
	"github.com/DevNishantHub/SelfOps/Backend/migrations"
)

// TestAgentWithPostgres runs a scripted conversation against the real store, so
// the SQL, constraints and repeat rules are exercised too. It needs
// TEST_DATABASE_URL (a throw-away database: HabTrack tables are emptied).
func TestAgentWithPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL tests")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	if err := database.Migrate(ctx, db, migrations.Files); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `TRUNCATE habtrack_tasks, habtrack_categories RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	store := habtrack.NewPostgresStore(db)
	// This database is shared, so use a fresh user rather than a fixed address.
	ctx = userstest.Ctx(userstest.Create(t, db, fmt.Sprintf("chat-%d@test.dev", time.Now().UnixNano())))

	g := &fakeGemini{script: []string{
		callResponse("create_category", `{"name":"Study"}`, "1"),
		callResponse("create_task", `{"title":"Read 20 pages","type":"daily","category":"Study","repeat":true}`, "2"),
		callResponse("create_task", `{"title":"Thesis","type":"long_term","deadline":"2027-03-01T10:00:00Z","description":"Chapter 3"}`, "3"),
		callResponse("update_task", `{"task_id":1,"status":"started","clear_deadline":false}`, "4"),
		callResponse("list_tasks", `{"category":"study"}`, "5"),
		callResponse("get_summary", `{}`, "6"),
		textResponse("All set."),
	}}
	agent := newAgent(t, g, store)
	res, err := agent.Reply(ctx, userSays("set me up"), "Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	if res.Reply != "All set." || len(res.Actions) != 4 {
		t.Fatalf("reply=%q actions=%d", res.Reply, len(res.Actions))
	}

	tasks, total, err := store.ListTasks(ctx, habtrack.TaskFilter{Limit: 10, Now: clock})
	if err != nil || total != 2 {
		t.Fatalf("total=%d err=%v", total, err)
	}
	for _, task := range tasks {
		switch task.Title {
		case "Read 20 pages":
			if task.RepeatZone != "Asia/Kolkata" || task.Status != habtrack.StatusStarted || task.CategoryName == nil || *task.CategoryName != "Study" {
				t.Fatalf("repeating task = %+v", task)
			}
			if task.Deadline == nil { // a repeating task with no deadline gets the end of the user's day
				t.Fatal("repeating task needs a deadline")
			}
		case "Thesis":
			if task.Description != "Chapter 3" || task.Type != habtrack.TypeLongTerm {
				t.Fatalf("thesis = %+v", task)
			}
		default:
			t.Fatalf("unexpected task %q", task.Title)
		}
	}
}
