package repository

import (
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/encaixevaga/api/internal/models"
)

type JobRepository struct {
	db *sqlx.DB
}

func NewJobRepository(db *sqlx.DB) *JobRepository {
	return &JobRepository{db: db}
}

func (r *JobRepository) Insert(job *models.Job) error {
	if r.db == nil {
		return nil
	}
	query := `
		INSERT INTO jobs (title, company, city, state, tech_area, level, salary_min, salary_max, source, source_url, posted_at)
		VALUES (:title, :company, :city, :state, :tech_area, :level, :salary_min, :salary_max, :source, :source_url, :posted_at)
		ON CONFLICT (source_url) DO NOTHING
		RETURNING id`
	rows, err := r.db.NamedQuery(query, job)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		rows.Scan(&job.ID)
	}
	return nil
}

func (r *JobRepository) ListFiltered(f models.JobFilter) ([]models.Job, int, error) {
	if r.db == nil {
		return mockJobs(f), 42, nil
	}

	query := `SELECT * FROM jobs WHERE state = 'SC'`
	args := []interface{}{}
	i := 1

	if f.City != "" {
		query += ` AND city = $` + itoa(i)
		args = append(args, f.City)
		i++
	}
	if f.TechArea != "" {
		query += ` AND tech_area = $` + itoa(i)
		args = append(args, f.TechArea)
		i++
	}
	if f.Level != "" {
		query += ` AND level = $` + itoa(i)
		args = append(args, f.Level)
		i++
	}

	query += ` ORDER BY posted_at DESC`

	if f.PageSize == 0 {
		f.PageSize = 20
	}
	query += ` LIMIT $` + itoa(i) + ` OFFSET $` + itoa(i+1)
	args = append(args, f.PageSize, f.Page*f.PageSize)

	var jobs []models.Job
	err := r.db.Select(&jobs, query, args...)
	return jobs, len(jobs), err
}

type CityAreaStat struct {
	City      string  `db:"city"`
	TechArea  string  `db:"tech_area"`
	Count     int     `db:"count"`
	AvgSalary float64 `db:"avg_salary"`
}

func (r *JobRepository) CountByCityAndArea() ([]CityAreaStat, error) {
	if r.db == nil {
		return mockCityStats(), nil
	}

	var rows []CityAreaStat
	err := r.db.Select(&rows, `
		SELECT city, tech_area, COUNT(*) as count,
			   AVG((salary_min + salary_max) / 2) as avg_salary
		FROM jobs
		WHERE state = 'SC'
		  AND posted_at > NOW() - INTERVAL '30 days'
		GROUP BY city, tech_area
		ORDER BY count DESC
	`)
	return rows, err
}

func (r *JobRepository) CountRecentJobs(since time.Time) (int, error) {
	if r.db == nil {
		return 127, nil
	}
	var count int
	err := r.db.Get(&count, `SELECT COUNT(*) FROM jobs WHERE crawled_at > $1`, since)
	return count, err
}

func (r *JobRepository) ToggleFavorite(id int64, favorited bool) error {
	if r.db == nil {
		return nil
	}
	_, err := r.db.Exec(`UPDATE jobs SET favorited = $1 WHERE id = $2`, favorited, id)
	return err
}

func (r *JobRepository) DeleteNonFavorited() error {
	if r.db == nil {
		return nil
	}
	_, err := r.db.Exec(`DELETE FROM jobs WHERE favorited = false OR favorited IS NULL`)
	return err
}

func itoa(i int) string {
	return fmt.Sprintf("%d", i)
}

// — Mock data para desenvolvimento sem banco —

func mockJobs(f models.JobFilter) []models.Job {
	city := f.City
	if city == "" {
		city = "Joinville"
	}
	return []models.Job{
		{ID: 1, Title: "Técnico de Automação", Company: "WEG Equipamentos", City: city, TechArea: "Automação Industrial", Level: "junior", SalaryMin: 2800, SalaryMax: 3500, Source: "indeed", PostedAt: time.Now().Add(-2 * 24 * time.Hour)},
		{ID: 2, Title: "Eletrotécnico Industrial", Company: "Embraco", City: city, TechArea: "Eletrotécnica", Level: "pleno", SalaryMin: 3200, SalaryMax: 4200, Source: "catho", PostedAt: time.Now().Add(-5 * 24 * time.Hour)},
		{ID: 3, Title: "Técnico de TI - Suporte", Company: "Softplan", City: "Florianópolis", TechArea: "Informática/TI", Level: "trainee", SalaryMin: 2200, SalaryMax: 2800, Source: "linkedin", PostedAt: time.Now().Add(-1 * 24 * time.Hour)},
		{ID: 4, Title: "Técnico Mecânico", Company: "Tupy S.A.", City: "Joinville", TechArea: "Mecânica Industrial", Level: "junior", SalaryMin: 2600, SalaryMax: 3200, Source: "vagas", PostedAt: time.Now().Add(-3 * 24 * time.Hour)},
		{ID: 5, Title: "Analista de Logística Pleno", Company: "Hering", City: "Blumenau", TechArea: "Logística", Level: "pleno", SalaryMin: 3500, SalaryMax: 4800, Source: "indeed", PostedAt: time.Now().Add(-7 * 24 * time.Hour)},
	}
}

func mockCityStats() []CityAreaStat {
	return []CityAreaStat{
		{"Joinville", "Automação Industrial", 87, 3900},
		{"Joinville", "Mecânica Industrial", 64, 3400},
		{"Jaraguá do Sul", "Eletrotécnica", 52, 3600},
		{"Blumenau", "Logística", 41, 3200},
		{"Florianópolis", "Informática/TI", 93, 4200},
		{"Blumenau", "Eletrotécnica", 38, 3100},
	}
}
