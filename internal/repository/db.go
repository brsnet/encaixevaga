package repository

import (
	"fmt"
	"os"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
)

func NewPostgresDB() (*sqlx.DB, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		host := getEnv("DB_HOST", "localhost")
		port := getEnv("DB_PORT", "5432")
		user := getEnv("DB_USER", "encaixevaga")
		pass := getEnv("DB_PASSWORD", "encaixevaga")
		name := getEnv("DB_NAME", "encaixevaga")
		dsn = fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
			host, port, user, pass, name)
	}

	db, err := sqlx.Connect("postgres", dsn)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)

	if err := migrate(db); err != nil {
		return nil, fmt.Errorf("migration failed: %w", err)
	}

	return db, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func migrate(db *sqlx.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS jobs (
		id           BIGSERIAL PRIMARY KEY,
		title        TEXT NOT NULL,
		company      TEXT NOT NULL,
		city         TEXT NOT NULL,
		state        TEXT NOT NULL DEFAULT 'SC',
		tech_area    TEXT NOT NULL,
		level        TEXT NOT NULL DEFAULT 'não informado',
		salary_min   DECIMAL(10,2) DEFAULT 0,
		salary_max   DECIMAL(10,2) DEFAULT 0,
		source       TEXT NOT NULL,
		source_url   TEXT UNIQUE,
		posted_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		crawled_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS job_technologies (
		job_id    BIGINT REFERENCES jobs(id) ON DELETE CASCADE,
		tech_name TEXT NOT NULL,
		PRIMARY KEY (job_id, tech_name)
	);

	CREATE TABLE IF NOT EXISTS courses (
		id                BIGSERIAL PRIMARY KEY,
		name              TEXT NOT NULL,
		institution       TEXT NOT NULL,
		city              TEXT NOT NULL,
		state             TEXT NOT NULL DEFAULT 'SC',
		tech_area         TEXT NOT NULL,
		duration_months   INT NOT NULL DEFAULT 12,
		offered_slots     INT NOT NULL DEFAULT 0,
		employability_pct DECIMAL(5,2) DEFAULT 0,
		source            TEXT NOT NULL,
		updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);

	CREATE TABLE IF NOT EXISTS match_snapshots (
		id              BIGSERIAL PRIMARY KEY,
		tech_area       TEXT NOT NULL,
		city            TEXT NOT NULL,
		open_jobs       INT NOT NULL,
		coursed_per_year INT NOT NULL,
		demand_score    DECIMAL(5,2) NOT NULL,
		gap_type        TEXT NOT NULL,
		avg_salary      DECIMAL(10,2),
		snapshot_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);

	CREATE INDEX IF NOT EXISTS idx_jobs_city ON jobs(city);
	CREATE INDEX IF NOT EXISTS idx_jobs_tech_area ON jobs(tech_area);
	CREATE INDEX IF NOT EXISTS idx_jobs_posted_at ON jobs(posted_at);
	CREATE INDEX IF NOT EXISTS idx_courses_city ON courses(city);
	CREATE INDEX IF NOT EXISTS idx_courses_tech_area ON courses(tech_area);
	`
	_, err := db.Exec(schema)
	return err
}
