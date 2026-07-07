package repository

import (
	"github.com/jmoiron/sqlx"
	"github.com/encaixevaga/api/internal/models"
)

type MatchRepository struct {
	db *sqlx.DB
}

func NewMatchRepository(db *sqlx.DB) *MatchRepository {
	return &MatchRepository{db: db}
}

func (r *MatchRepository) SaveSnapshot(m *models.MatchReport) error {
	if r.db == nil {
		return nil
	}
	_, err := r.db.Exec(`
		INSERT INTO match_snapshots (tech_area, city, open_jobs, coursed_per_year, demand_score, gap_type, avg_salary)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		m.TechArea, m.City, m.OpenJobs, m.CoursedPerYear, m.DemandScore, m.GapType, m.AvgSalary,
	)
	return err
}
