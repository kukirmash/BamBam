package testutil

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// ------------------------------------------------------------------------------
// Postgres создаёт временную схему и проверяет миграции справочников.
func Postgres(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL for PostgreSQL")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	root := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { root.Close() })
	schema := "point_test_" + strings.ReplaceAll(uuid.New().String(), "-", "")
	if _, err = root.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := root.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg = cfg.Copy()
	cfg.RuntimeParams["search_path"] = schema
	pool := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { pool.Close() })
	migrate := func(name, direction string) {
		sql, err := os.ReadFile("../../migrations/" + name + "." + direction + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"000001_auth", "000002_points"} {
		migrate(name, "up")
		t.Cleanup(func() { migrate(name, "down") })
	}
	// Проверяем переход на UUID с уже существующей записью истории.
	oldPoint := uuid.New()
	var oldID int64
	if err := pool.QueryRow("INSERT INTO point_history(point_id,operation,previous) VALUES ($1,'DELETE','{}') RETURNING id", oldPoint).Scan(&oldID); err != nil {
		t.Fatal(err)
	}
	migrate("000003_point_history_uuid", "up")
	t.Cleanup(func() {
		migrate("000003_point_history_uuid", "down")
		var restored int64
		if err := pool.QueryRow("SELECT id FROM point_history WHERE point_id=$1", oldPoint).Scan(&restored); err != nil || restored != oldID {
			t.Error("history rollback", err)
		}
	})
	var historyID uuid.UUID
	if err := pool.QueryRow("SELECT id FROM point_history WHERE point_id=$1 AND revision=$2", oldPoint, oldID).Scan(&historyID); err != nil || historyID == uuid.Nil {
		t.Fatal("history migration", err)
	}
	migrate("000004_routes", "up")
	t.Cleanup(func() { migrate("000004_routes", "down") })
	legacyRoute := uuid.New()
	if _, err := pool.Exec("INSERT INTO routes(id,name,format,description,program,deleted_at) VALUES ($1,'Архив','BUS','Описание','Программа',now())", legacyRoute); err != nil {
		t.Fatal(err)
	}
	migrate("000005_route_description", "up")
	t.Cleanup(func() { migrate("000005_route_description", "down") })
	var description string
	if err := pool.QueryRow("SELECT description FROM routes WHERE id=$1", legacyRoute).Scan(&description); err != nil || description != "Описание\n\nПрограмма" {
		t.Fatal("route description migration", err)
	}
	migrate("000006_fleet_incidents", "up")
	t.Cleanup(func() { migrate("000006_fleet_incidents", "down") })
	migrate("000007_fleet_journal_api", "up")
	t.Cleanup(func() { migrate("000007_fleet_journal_api", "down") })
	migrate("000008_tours", "up")
	t.Cleanup(func() { migrate("000008_tours", "down") })
	migrate("000009_reviews", "up")
	t.Cleanup(func() { migrate("000009_reviews", "down") })
	migrate("000010_contracts", "up")
	t.Cleanup(func() { migrate("000010_contracts", "down") })
	migrate("000011_operations", "up")
	t.Cleanup(func() { migrate("000011_operations", "down") })
	migrate("000012_uploads", "up")
	t.Cleanup(func() { migrate("000012_uploads", "down") })
	migrate("000013_staff_passports", "up")
	t.Cleanup(func() { migrate("000013_staff_passports", "down") })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	return db
}
