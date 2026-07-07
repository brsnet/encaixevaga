package services

import (
	"github.com/encaixevaga/api/internal/models"
	"github.com/encaixevaga/api/internal/repository"
)

type JobService struct {
	repo *repository.JobRepository
}

func NewJobService(r *repository.JobRepository) *JobService {
	return &JobService{repo: r}
}

func (s *JobService) List(f models.JobFilter) ([]models.Job, int, error) {
	return s.repo.ListFiltered(f)
}

func (s *JobService) GetCityStats() (interface{}, error) {
	return s.repo.CountByCityAndArea()
}

func (s *JobService) GetAreaStats() (interface{}, error) {
	return s.repo.CountByCityAndArea()
}

// CourseService ---

type CourseService struct {
	repo *repository.CourseRepository
}

func NewCourseService(r *repository.CourseRepository) *CourseService {
	return &CourseService{repo: r}
}

func (s *CourseService) List(city, techArea string) ([]models.Course, error) {
	return s.repo.List(city, techArea)
}

func (s *CourseService) GetEmployabilityIndex() ([]models.Course, error) {
	return s.repo.GetEmployabilityRanking()
}
