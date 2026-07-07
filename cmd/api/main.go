package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/joho/godotenv"

	"github.com/encaixevaga/api/internal/crawler"
	"github.com/encaixevaga/api/internal/handlers"
	"github.com/encaixevaga/api/internal/models"
	"github.com/encaixevaga/api/internal/repository"
	"github.com/encaixevaga/api/internal/services"
)

func main() {
	_ = godotenv.Load()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	db, err := repository.NewPostgresDB()
	if err != nil {
		log.Printf("⚠️  DB not connected (running in mock mode): %v", err)
	}

	jobRepo := repository.NewJobRepository(db)
	courseRepo := repository.NewCourseRepository(db)
	matchRepo := repository.NewMatchRepository(db)
	userRepo := repository.NewUserRepository(db)

	jobService := services.NewJobService(jobRepo)
	courseService := services.NewCourseService(courseRepo)
	matchService := services.NewMatchService(jobRepo, courseRepo, matchRepo)
	authService := services.NewAuthService(userRepo)

	crawlerSvc := crawler.NewCrawlerService(jobRepo)
	crawlerSvc.StartScheduler()

	r := chi.NewRouter()

	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
	}))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"status":"ok","version":"1.0.0","region":"SC-BR"}`)
		})

		// Auth LinkedIn
		r.Route("/auth", func(r chi.Router) {
			h := handlers.NewAuthHandler(authService)
			r.Get("/linkedin", h.Login)
			r.Get("/linkedin/callback", h.Callback)
			r.Get("/me", h.Me)
			r.Post("/public-profile", h.SetPublicProfile)
			r.Post("/import-linkedin", h.ImportLinkedIn)
			r.Get("/logout", h.Logout)
		})

		r.Route("/jobs", func(r chi.Router) {
			h := handlers.NewJobHandler(jobService, jobRepo)
			r.Get("/", h.ListJobs)
			r.Get("/stats/cities", h.GetJobsByCities)
			r.Get("/stats/areas", h.GetJobsByTechArea)
			r.Delete("/non-favorited", h.DeleteNonFavorited)
			r.Get("/{id}", h.GetJob)
			r.Post("/{id}/favorite", h.ToggleFavorite)
		})

		r.Route("/courses", func(r chi.Router) {
			h := handlers.NewCourseHandler(courseService)
			r.Get("/", h.ListCourses)
			r.Get("/{id}", h.GetCourse)
			r.Get("/employability", h.GetEmployabilityIndex)
		})

		r.Route("/matches", func(r chi.Router) {
			h := handlers.NewMatchHandler(matchService)
			r.Get("/demand-gap", h.GetDemandGap)
			r.Get("/top-opportunities", h.GetTopOpportunities)
			r.Get("/city/{city}", h.GetMatchByCity)
		})

		r.Route("/crawler", func(r chi.Router) {
			h := handlers.NewCrawlerHandler(crawlerSvc)
			r.Post("/run", h.TriggerCrawl)
			r.Get("/status", h.GetStatus)
			// Endpoint para personalizar crawler com perfil do usuário logado
			r.Post("/personalize", func(w http.ResponseWriter, req *http.Request) {
				user := handlers.GetUserFromRequest(req)
				if user == nil {
					http.Error(w, "não autenticado", http.StatusUnauthorized)
					return
				}

				// aceita dados extras do frontend (variações editadas pelo usuário)
				var body struct {
					Positions   []string `json:"positions"`
					Skills      []string `json:"skills"`
					Experiences []string `json:"experiences"`
					Variations  []string `json:"variations"`
				}
				json.NewDecoder(req.Body).Decode(&body)

				// merge: dados do cookie + dados do frontend
				if len(body.Positions) > 0 {
					for _, t := range body.Positions {
						found := false
						for _, p := range user.Positions {
							if p.Title == t {
								found = true
								break
							}
						}
						if !found {
							user.Positions = append(user.Positions, models.Position{Title: t})
						}
					}
				}
				if len(body.Variations) > 0 {
					seen := map[string]bool{}
					for _, v := range user.Variations {
						seen[v] = true
					}
					for _, v := range body.Variations {
						if !seen[v] {
							user.Variations = append(user.Variations, v)
							seen[v] = true
						}
					}
				}
				if len(body.Skills) > 0 {
					seen := map[string]bool{}
					for _, s := range user.Skills {
						seen[s] = true
					}
					for _, s := range body.Skills {
						if !seen[s] {
							user.Skills = append(user.Skills, s)
							seen[s] = true
						}
					}
				}

				profile := models.BuildSearchProfile(user)
				crawlerSvc.SetUserProfile(profile)
				log.Printf("🔍 Crawler personalizado: %d termos de busca", len(profile.Keywords))
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"status":"ok","terms":%d}`, len(profile.Keywords))
			})
		})
	})

	// Serve frontend estático
	r.Handle("/*", http.FileServer(http.Dir("./frontend")))

	log.Printf("🚀 EncaixeVaga API rodando em :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, r))
}
