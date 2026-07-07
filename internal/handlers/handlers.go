package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/encaixevaga/api/internal/crawler"
	"github.com/encaixevaga/api/internal/models"
	"github.com/encaixevaga/api/internal/repository"
	"github.com/encaixevaga/api/internal/services"
)

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// — Job Handler —

type JobHandler struct {
	svc  *services.JobService
	repo *repository.JobRepository
}

func NewJobHandler(s *services.JobService, r *repository.JobRepository) *JobHandler {
	return &JobHandler{svc: s, repo: r}
}

func (h *JobHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))

	jobs, total, err := h.svc.List(models.JobFilter{
		City:     q.Get("city"),
		TechArea: q.Get("tech_area"),
		Level:    q.Get("level"),
		Source:   q.Get("source"),
		Page:     page,
		PageSize: 20,
	})
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{
		"data":  jobs,
		"total": total,
		"page":  page,
	})
}

func (h *JobHandler) GetJob(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"message": "use /jobs?city=X&tech_area=Y"})
}

func (h *JobHandler) GetJobsByCities(w http.ResponseWriter, r *http.Request) {
	stats, err := h.svc.GetCityStats()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, stats)
}

func (h *JobHandler) GetJobsByTechArea(w http.ResponseWriter, r *http.Request) {
	stats, err := h.svc.GetAreaStats()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, stats)
}

// POST /jobs/{id}/favorite
func (h *JobHandler) ToggleFavorite(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, 400, "id inválido")
		return
	}
	var body struct {
		Favorited bool `json:"favorited"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	if err := h.repo.ToggleFavorite(id, body.Favorited); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{"id": id, "favorited": body.Favorited})
}

// DELETE /jobs/non-favorited
func (h *JobHandler) DeleteNonFavorited(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteNonFavorited(); err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// — Course Handler —

type CourseHandler struct{ svc *services.CourseService }

func NewCourseHandler(s *services.CourseService) *CourseHandler { return &CourseHandler{svc: s} }

func (h *CourseHandler) ListCourses(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	courses, err := h.svc.List(q.Get("city"), q.Get("tech_area"))
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{"data": courses, "total": len(courses)})
}

func (h *CourseHandler) GetCourse(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"id": chi.URLParam(r, "id")})
}

func (h *CourseHandler) GetEmployabilityIndex(w http.ResponseWriter, r *http.Request) {
	courses, err := h.svc.GetEmployabilityIndex()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{"data": courses})
}

// — Match Handler —

type MatchHandler struct{ svc *services.MatchService }

func NewMatchHandler(s *services.MatchService) *MatchHandler { return &MatchHandler{svc: s} }

func (h *MatchHandler) GetDemandGap(w http.ResponseWriter, r *http.Request) {
	reports, err := h.svc.GetDemandGap()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{"data": reports, "total": len(reports)})
}

func (h *MatchHandler) GetTopOpportunities(w http.ResponseWriter, r *http.Request) {
	ops, err := h.svc.GetTopOpportunities()
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{"data": ops})
}

func (h *MatchHandler) GetMatchByCity(w http.ResponseWriter, r *http.Request) {
	city := chi.URLParam(r, "city")
	matches, err := h.svc.GetMatchByCity(city)
	if err != nil {
		writeError(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]interface{}{"city": city, "data": matches})
}

// — Crawler Handler —

type CrawlerHandler struct{ svc *crawler.CrawlerService }

func NewCrawlerHandler(s *crawler.CrawlerService) *CrawlerHandler { return &CrawlerHandler{svc: s} }

func (h *CrawlerHandler) TriggerCrawl(w http.ResponseWriter, r *http.Request) {
	go h.svc.RunAll()
	writeJSON(w, 202, map[string]string{"status": "crawl iniciado", "message": "processando em background"})
}

func (h *CrawlerHandler) GetStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, h.svc.GetStatus())
}
