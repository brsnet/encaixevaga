package services

import (
	"github.com/encaixevaga/api/internal/models"
	"github.com/encaixevaga/api/internal/repository"
)

type MatchService struct {
	jobRepo    *repository.JobRepository
	courseRepo *repository.CourseRepository
	matchRepo  *repository.MatchRepository
}

func NewMatchService(j *repository.JobRepository, c *repository.CourseRepository, m *repository.MatchRepository) *MatchService {
	return &MatchService{jobRepo: j, courseRepo: c, matchRepo: m}
}

// GetDemandGap cruza vagas abertas × cursos ofertados por área/cidade
func (s *MatchService) GetDemandGap() ([]models.MatchReport, error) {
	jobStats, err := s.jobRepo.CountByCityAndArea()
	if err != nil {
		return nil, err
	}

	reports := make([]models.MatchReport, 0, len(jobStats))
	for _, stat := range jobStats {
		courses, err := s.courseRepo.List(stat.City, stat.TechArea)
		if err != nil {
			continue
		}

		totalSlots := 0
		var institutions []string
		for _, c := range courses {
			totalSlots += c.OfferedSlots
			institutions = append(institutions, c.Institution)
		}

		score, gapType := calculateDemandScore(stat.Count, totalSlots)

		r := models.MatchReport{
			TechArea:        stat.TechArea,
			City:            stat.City,
			OpenJobs:        stat.Count,
			CoursedPerYear:  totalSlots,
			DemandScore:     score,
			GapType:         gapType,
			AvgSalary:       stat.AvgSalary,
			TopInstitutions: dedup(institutions),
		}
		reports = append(reports, r)
		_ = s.matchRepo.SaveSnapshot(&r)
	}

	return reports, nil
}

// GetTopOpportunities retorna as 10 melhores oportunidades (alta demanda + pouca oferta de cursos)
func (s *MatchService) GetTopOpportunities() ([]models.MatchReport, error) {
	all, err := s.GetDemandGap()
	if err != nil {
		return nil, err
	}

	// Filtra apenas shortage e ordena por score
	var shortage []models.MatchReport
	for _, r := range all {
		if r.GapType == "shortage" {
			shortage = append(shortage, r)
		}
	}

	sortByScore(shortage)
	if len(shortage) > 10 {
		return shortage[:10], nil
	}
	return shortage, nil
}

// GetMatchByCity retorna análise para uma cidade específica
func (s *MatchService) GetMatchByCity(city string) ([]models.MatchReport, error) {
	all, err := s.GetDemandGap()
	if err != nil {
		return nil, err
	}
	var filtered []models.MatchReport
	for _, r := range all {
		if r.City == city {
			filtered = append(filtered, r)
		}
	}
	return filtered, nil
}

// calculateDemandScore: razão vagas/formandos → score 0-100 e tipo de gap
// Score > 70 = shortage, 40-70 = balanced, < 40 = surplus
func calculateDemandScore(openJobs, slotsPerYear int) (float64, string) {
	if slotsPerYear == 0 {
		if openJobs > 0 {
			return 100, "shortage"
		}
		return 0, "balanced"
	}

	ratio := float64(openJobs) / float64(slotsPerYear)
	// Normaliza: ratio 2.0 = score 100 (2x mais vagas que formandos)
	score := ratio * 50
	if score > 100 {
		score = 100
	}

	switch {
	case score >= 70:
		return score, "shortage"
	case score >= 40:
		return score, "balanced"
	default:
		return score, "surplus"
	}
}

func sortByScore(reports []models.MatchReport) {
	for i := 0; i < len(reports)-1; i++ {
		for j := i + 1; j < len(reports); j++ {
			if reports[j].DemandScore > reports[i].DemandScore {
				reports[i], reports[j] = reports[j], reports[i]
			}
		}
	}
}

func dedup(s []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
