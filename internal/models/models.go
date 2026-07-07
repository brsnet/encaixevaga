package models

import "time"

// Job representa uma vaga de emprego coletada dos portais
type Job struct {
	ID           int64     `db:"id"           json:"id"`
	Title        string    `db:"title"        json:"title"`
	Company      string    `db:"company"      json:"company"`
	City         string    `db:"city"         json:"city"`
	State        string    `db:"state"        json:"state"`
	TechArea     string    `db:"tech_area"    json:"tech_area"`
	Level        string    `db:"level"        json:"level"` // junior, pleno, senior, trainee
	SalaryMin    float64   `db:"salary_min"   json:"salary_min"`
	SalaryMax    float64   `db:"salary_max"   json:"salary_max"`
	Source       string    `db:"source"       json:"source"` // indeed, catho, linkedin, vagas
	SourceURL    string    `db:"source_url"   json:"source_url"`
	PostedAt     time.Time `db:"posted_at"    json:"posted_at"`
	CrawledAt    time.Time `db:"crawled_at"   json:"crawled_at"`
	RequiresTech []string  `db:"-"            json:"requires_tech"` // tecnologias exigidas
	Favorited    bool      `db:"favorited"    json:"favorited"`
}

// Course representa um curso técnico ofertado (MEC/SENAI/IF-SC)
type Course struct {
	ID              int64     `db:"id"               json:"id"`
	Name            string    `db:"name"             json:"name"`
	Institution     string    `db:"institution"      json:"institution"`
	City            string    `db:"city"             json:"city"`
	State           string    `db:"state"            json:"state"`
	TechArea        string    `db:"tech_area"        json:"tech_area"`
	Duration        int       `db:"duration_months"  json:"duration_months"`
	OfferedSlots    int       `db:"offered_slots"    json:"offered_slots"` // vagas/ano
	EmployabilityPct float64  `db:"employability_pct" json:"employability_pct"` // % empregados em 6 meses
	Source          string    `db:"source"           json:"source"` // mec, senai, ifsc
	UpdatedAt       time.Time `db:"updated_at"       json:"updated_at"`
}

// MatchReport cruza oferta de cursos com demanda do mercado
type MatchReport struct {
	TechArea        string  `json:"tech_area"`
	City            string  `json:"city"`
	OpenJobs        int     `json:"open_jobs"`
	CoursedPerYear  int     `json:"coursed_per_year"`
	DemandScore     float64 `json:"demand_score"`      // 0-100
	GapType         string  `json:"gap_type"`          // "shortage" | "surplus" | "balanced"
	AvgSalary       float64 `json:"avg_salary"`
	TopInstitutions []string `json:"top_institutions"`
}

// CrawlerStatus acompanha o estado do crawler
type CrawlerStatus struct {
	LastRun     time.Time `json:"last_run"`
	NextRun     time.Time `json:"next_run"`
	JobsCrawled int       `json:"jobs_crawled"`
	Sources     []SourceStatus `json:"sources"`
	IsRunning   bool      `json:"is_running"`
}

type SourceStatus struct {
	Name      string    `json:"name"`
	LastSync  time.Time `json:"last_sync"`
	JobsFound int       `json:"jobs_found"`
	Status    string    `json:"status"` // ok, error, running
}

// Filtros para listagem de vagas
type JobFilter struct {
	City     string `json:"city"`
	TechArea string `json:"tech_area"`
	Level    string `json:"level"`
	Source   string `json:"source"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
}

// Cidades monitoradas em SC
var SCCities = []string{
	"Joinville", "Jaraguá do Sul", "Blumenau", "Florianópolis",
	"Chapecó", "Itajaí", "Criciúma", "São José", "Balneário Camboriú",
}

// Áreas técnicas monitoradas
var TechAreas = []string{
	"Mecânica Industrial", "Eletrotécnica", "Automação Industrial",
	"Informática/TI", "Logística", "Química", "Eletrônica",
	"Refrigeração e Climatização", "Segurança do Trabalho",
}
