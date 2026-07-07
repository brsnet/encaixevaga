package repository

import (
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/encaixevaga/api/internal/models"
)

type CourseRepository struct {
	db *sqlx.DB
}

func NewCourseRepository(db *sqlx.DB) *CourseRepository {
	return &CourseRepository{db: db}
}

func (r *CourseRepository) List(city, techArea string) ([]models.Course, error) {
	if r.db == nil {
		return mockCourses(city, techArea), nil
	}

	query := `SELECT * FROM courses WHERE state = 'SC'`
	args := []interface{}{}
	i := 1

	if city != "" {
		query += fmt.Sprintf(` AND city = $%d`, i)
		args = append(args, city)
		i++
	}
	if techArea != "" {
		query += fmt.Sprintf(` AND tech_area = $%d`, i)
		args = append(args, techArea)
		i++
	}
	query += ` ORDER BY employability_pct DESC`

	var courses []models.Course
	err := r.db.Select(&courses, query, args...)
	return courses, err
}

func (r *CourseRepository) GetEmployabilityRanking() ([]models.Course, error) {
	if r.db == nil {
		return mockEmployability(), nil
	}
	var courses []models.Course
	err := r.db.Select(&courses, `
		SELECT * FROM courses
		WHERE state = 'SC' AND employability_pct > 0
		ORDER BY employability_pct DESC
		LIMIT 20
	`)
	return courses, err
}

func mockCourses(city, _ string) []models.Course {
	if city == "" {
		city = "Joinville"
	}
	return []models.Course{
		{ID: 1, Name: "Técnico em Automação Industrial", Institution: "SENAI Joinville", City: city, TechArea: "Automação Industrial", Duration: 18, OfferedSlots: 80, EmployabilityPct: 91.2, Source: "senai", UpdatedAt: time.Now()},
		{ID: 2, Name: "Técnico em Eletrotécnica", Institution: "IF-SC Jaraguá do Sul", City: "Jaraguá do Sul", TechArea: "Eletrotécnica", Duration: 24, OfferedSlots: 60, EmployabilityPct: 88.5, Source: "ifsc", UpdatedAt: time.Now()},
		{ID: 3, Name: "Técnico em Informática", Institution: "SENAI Florianópolis", City: "Florianópolis", TechArea: "Informática/TI", Duration: 18, OfferedSlots: 120, EmployabilityPct: 85.0, Source: "senai", UpdatedAt: time.Now()},
		{ID: 4, Name: "Técnico em Mecânica", Institution: "IF-SC Joinville", City: "Joinville", TechArea: "Mecânica Industrial", Duration: 24, OfferedSlots: 90, EmployabilityPct: 79.3, Source: "ifsc", UpdatedAt: time.Now()},
		{ID: 5, Name: "Técnico em Logística", Institution: "SENAI Blumenau", City: "Blumenau", TechArea: "Logística", Duration: 12, OfferedSlots: 40, EmployabilityPct: 72.1, Source: "senai", UpdatedAt: time.Now()},
	}
}

func mockEmployability() []models.Course {
	return mockCourses("", "")
}
