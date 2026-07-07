package crawler

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gocolly/colly/v2"
	"github.com/encaixevaga/api/internal/models"
	"github.com/encaixevaga/api/internal/repository"
	"github.com/robfig/cron/v3"
)

type CrawlerService struct {
	jobRepo      *repository.JobRepository
	status       models.CrawlerStatus
	mu           sync.RWMutex
	scheduler    *cron.Cron
	searchTerms  []string // termos personalizados do perfil LinkedIn
}

func NewCrawlerService(repo *repository.JobRepository) *CrawlerService {
	return &CrawlerService{
		jobRepo: repo,
		status: models.CrawlerStatus{
			Sources: []models.SourceStatus{
				{Name: "empregos.com.br", Status: "idle"},
				{Name: "catho", Status: "idle"},
				{Name: "vagas.com", Status: "idle"},
				{Name: "indeed", Status: "idle"},
				{Name: "glassdoor", Status: "idle"},
				{Name: "gupy", Status: "idle"},
				{Name: "infojobs", Status: "idle"},
			},
		},
	}
}

// SetUserProfile atualiza os termos de busca com base no perfil LinkedIn do usuário
func (c *CrawlerService) SetUserProfile(profile *models.UserSearchProfile) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if profile != nil && len(profile.Keywords) > 0 {
		c.searchTerms = profile.Keywords
		log.Printf("🔍 Crawler personalizado com %d termos: %v", len(profile.Keywords), profile.Keywords)
	}
}

// getSearchTerms retorna os termos de busca ativos (perfil do usuário ou padrão)
func (c *CrawlerService) getSearchTerms() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.searchTerms) > 0 {
		return c.searchTerms
	}
	return []string{"técnico"}
}

// getSearchTermsDedup retorna termos únicos e limpos para busca,
// priorizando frases completas sobre palavras individuais quando a palavra
// já está contida numa frase (evita buscas redundantes)
func (c *CrawlerService) getSearchTermsDedup() []string {
	terms := c.getSearchTermsDedup()
	if len(terms) == 0 {
		return []string{"técnico"}
	}

	// separa frases (2+ palavras) de palavras únicas
	var phrases, singles []string
	for _, t := range terms {
		if strings.Contains(t, " ") {
			phrases = append(phrases, t)
		} else {
			singles = append(singles, t)
		}
	}

	// remove palavras únicas que já estão contidas em alguma frase
	var result []string
	result = append(result, phrases...)
	for _, s := range singles {
		covered := false
		for _, p := range phrases {
			if strings.Contains(strings.ToLower(p), strings.ToLower(s)) {
				covered = true
				break
			}
		}
		if !covered {
			result = append(result, s)
		}
	}

	// limita para não fazer buscas excessivas (máx 15 termos por crawler)
	if len(result) > 15 {
		result = result[:15]
	}

	return result
}

// StartScheduler roda o crawler automaticamente a cada 6 horas
func (c *CrawlerService) StartScheduler() {
	c.scheduler = cron.New()
	c.scheduler.AddFunc("0 */6 * * *", func() {
		log.Println("🕷️  Crawler agendado iniciando...")
		c.RunAll()
	})
	c.scheduler.Start()
}

func (c *CrawlerService) RunAll() {
	c.mu.Lock()
	c.status.IsRunning = true
	c.status.LastRun = time.Now()
	c.mu.Unlock()

	var wg sync.WaitGroup
	sources := []struct {
		name string
		fn   func() (int, error)
	}{
		{"empregos.com.br", c.crawlEmpregos},
		{"catho", c.crawlCatho},
		{"vagas.com", c.crawlVagas},
		{"indeed", c.crawlIndeedHeadless},
		{"glassdoor", c.crawlGlassdoorHeadless},
		{"gupy", c.crawlGupyHeadless},
		{"infojobs", c.crawlInfoJobsHeadless},
	}

	for _, src := range sources {
		wg.Add(1)
		go func(name string, fn func() (int, error)) {
			defer wg.Done()
			c.setSourceStatus(name, "running", 0)
			count, err := fn()
			if err != nil {
				log.Printf("❌ Crawler %s: %v", name, err)
				c.setSourceStatus(name, "error", 0)
				return
			}
			c.setSourceStatus(name, "ok", count)
			log.Printf("✅ %s: %d vagas coletadas", name, count)
		}(src.name, src.fn)
	}

	wg.Wait()

	c.mu.Lock()
	c.status.IsRunning = false
	c.status.NextRun = time.Now().Add(6 * time.Hour)
	c.mu.Unlock()
}

func (c *CrawlerService) GetStatus() models.CrawlerStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

// crawlEmpregos busca vagas técnicas em SC no empregos.com.br
func (c *CrawlerService) crawlEmpregos() (int, error) {
	count := 0
	col := newCollector("empregos.com.br", "www.empregos.com.br")

	// Cada vaga tem h2 com título; empresa em h3>a[href*=/empresa/]; link em a[href*=/vaga/]
	col.OnHTML("h2", func(e *colly.HTMLElement) {
		title := strings.TrimSpace(e.Text)
		if title == "" {
			return
		}

		// sobe até o container da vaga (div/article/section/li)
		container := e.DOM.Closest("div, article, section, li")

		company := strings.TrimSpace(container.Find("h3 a[href*='/empresa/']").First().Text())
		href, _ := container.Find("a[href*='/vaga/']").First().Attr("href")
		if href != "" && !strings.HasPrefix(href, "http") {
			href = "https://www.empregos.com.br" + href
		}
		// localização: primeiro h3 que não seja empresa
		location := ""
		container.Find("h3").Each(func(_ int, s *goquery.Selection) {
			if s.Find("a[href*='/empresa/']").Length() == 0 {
				txt := strings.TrimSpace(s.Text())
				if txt != "" && location == "" {
					location = txt
				}
			}
		})

		job := models.Job{
			Title:     title,
			Company:   company,
			City:      extractSCCity(location),
			State:     "SC",
			TechArea:  inferTechArea(title),
			Level:     inferLevel(title),
			Source:    "empregos.com.br",
			SourceURL: href,
			PostedAt:  time.Now(),
		}

		if job.Title == "" || job.City == "" {
			return
		}

		if err := c.jobRepo.Insert(&job); err == nil {
			count++
		}
	})

	slugger := strings.NewReplacer(
		" ", "-", "ã", "a", "â", "a", "ô", "o", "é", "e", "ê", "e", "ç", "c", "í", "i", "ó", "o", "ú", "u",
	)
	terms := c.getSearchTermsDedup()
	for _, city := range models.SCCities {
		citySlug := strings.ToLower(slugger.Replace(city))
		for _, term := range terms {
			termSlug := strings.ToLower(slugger.Replace(term))
			visitURL := fmt.Sprintf("https://www.empregos.com.br/vagas/sc/%s/%s", citySlug, termSlug)
			if err := col.Visit(visitURL); err != nil {
				log.Printf("Empregos.com.br visit error for %s/%s: %v", city, term, err)
			}
		}
	}

	return count, nil
}

func (c *CrawlerService) crawlCatho() (int, error) {
	count := 0
	col := newCollector("catho.com.br", "www.catho.com.br")

	// Catho renderiza via JS — captura links de vagas listados no HTML estático
	col.OnHTML("article[class*='JobCard'], li[class*='job'], [data-testid*='job']", func(e *colly.HTMLElement) {
		title := strings.TrimSpace(e.ChildText("h2, h3, [class*='title'], [class*='Title']"))
		company := strings.TrimSpace(e.ChildText("[class*='company'], [class*='Company']"))
		location := strings.TrimSpace(e.ChildText("[class*='location'], [class*='Location'], [class*='city']"))
		href := e.ChildAttr("a", "href")

		job := models.Job{
			Title:     title,
			Company:   company,
			City:      extractSCCity(location),
			State:     "SC",
			TechArea:  inferTechArea(title),
			Level:     inferLevel(title),
			Source:    "catho",
			SourceURL: "https://www.catho.com.br" + href,
			PostedAt:  time.Now(),
		}

		if job.Title == "" || job.City == "" {
			return
		}

		if err := c.jobRepo.Insert(&job); err == nil {
			count++
		}
	})

	for _, city := range models.SCCities {
		citySlug := strings.ToLower(strings.ReplaceAll(city, " ", "-"))
		visitURL := fmt.Sprintf("https://www.catho.com.br/vagas-emprego/santa-catarina/%s/tecnico/", citySlug)
		if err := col.Visit(visitURL); err != nil {
			log.Printf("Catho visit error for %s: %v", city, err)
		}
	}

	return count, nil
}

func (c *CrawlerService) crawlVagas() (int, error) {
	count := 0
	col := newCollector("vagas.com.br", "www.vagas.com.br")

	// vagas.com: título em h2>a[href*="/vagas/v"], empresa e localização em elementos irmãos
	col.OnHTML("h2 a[href*='/vagas/v']", func(e *colly.HTMLElement) {
		title := strings.TrimSpace(e.Text)
		href := e.Attr("href")
		if href != "" && !strings.HasPrefix(href, "http") {
			href = "https://www.vagas.com.br" + href
		}

		container := e.DOM.Closest("li, div, article")
		company := strings.TrimSpace(container.Find(".nome-empresa, [class*='company'], [class*='empresa']").First().Text())
		location := strings.TrimSpace(container.Find("[class*='local'], [class*='location'], [class*='cidade']").First().Text())

		// fallback: texto após o h2 que contém "/ SC" ou nome de cidade
		if location == "" {
			container.Find("*").Each(func(_ int, s *goquery.Selection) {
				txt := strings.TrimSpace(s.Text())
				if strings.Contains(txt, "/ SC") || strings.Contains(txt, "/SC") {
					location = txt
				}
			})
		}

		job := models.Job{
			Title:     title,
			Company:   company,
			City:      extractSCCity(location),
			State:     "SC",
			TechArea:  inferTechArea(title),
			Level:     inferLevel(title),
			Source:    "vagas.com",
			SourceURL: href,
			PostedAt:  time.Now(),
		}

		if job.Title == "" || job.City == "" {
			return
		}

		if err := c.jobRepo.Insert(&job); err == nil {
			count++
		}
	})

	vagasSlugger := strings.NewReplacer(" ", "-", "ã", "a", "ô", "o", "é", "e", "ç", "c", "í", "i", "ó", "o", "ú", "u")
	terms := c.getSearchTermsDedup()
	for _, city := range models.SCCities {
		citySlug := strings.ToLower(vagasSlugger.Replace(city))
		for _, term := range terms {
			termSlug := strings.ToLower(vagasSlugger.Replace(term))
			visitURL := fmt.Sprintf("https://www.vagas.com.br/vagas-de-%s-em-%s?estados[]=SC", termSlug, citySlug)
			if err := col.Visit(visitURL); err != nil {
				log.Printf("Vagas.com visit error for %s/%s: %v", city, term, err)
			}
		}
	}

	return count, nil
}

func newCollector(allowedDomains ...string) *colly.Collector {
	col := colly.NewCollector(
		colly.AllowedDomains(allowedDomains...),
		colly.MaxDepth(2),
		colly.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"),
	)
	col.Limit(&colly.LimitRule{
		DomainGlob:  "*",
		Parallelism: 1,
		Delay:       3 * time.Second,
		RandomDelay: 2 * time.Second,
	})
	col.SetRequestTimeout(20 * time.Second)
	col.OnRequest(func(r *colly.Request) {
		r.Headers.Set("Accept-Language", "pt-BR,pt;q=0.9")
		r.Headers.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	})
	return col
}

// inferTechArea classifica o cargo pela área técnica
func inferTechArea(title string) string {
	t := strings.ToLower(title)
	switch {
	case contains(t, "automação", "automation", "plc", "clp"):
		return "Automação Industrial"
	case contains(t, "eletro", "elétrica", "elétrico"):
		return "Eletrotécnica"
	case contains(t, "mecân", "torneiro", "fresador", "soldador"):
		return "Mecânica Industrial"
	case contains(t, "ti ", "t.i", "informática", "software", "suporte", "redes", "sistema"):
		return "Informática/TI"
	case contains(t, "logística", "logistic", "almoxarife", "estoque"):
		return "Logística"
	case contains(t, "químic", "química"):
		return "Química"
	case contains(t, "eletrônic", "circuit"):
		return "Eletrônica"
	case contains(t, "refrigeração", "climatização", "hvac"):
		return "Refrigeração e Climatização"
	case contains(t, "segurança do trabalho", "ssma", "meio ambiente"):
		return "Segurança do Trabalho"
	default:
		return "Outros"
	}
}

func inferLevel(title string) string {
	t := strings.ToLower(title)
	switch {
	case contains(t, "sênior", "senior", "sr."):
		return "senior"
	case contains(t, "pleno", "pl."):
		return "pleno"
	case contains(t, "júnior", "junior", "jr."):
		return "junior"
	case contains(t, "trainee", "estágio", "estagiário", "aprendiz"):
		return "trainee"
	default:
		return "não informado"
	}
}

func extractSCCity(location string) string {
	loc := strings.ToLower(location)
	for _, city := range models.SCCities {
		if strings.Contains(loc, strings.ToLower(city)) {
			return city
		}
	}
	// Se menciona SC mas cidade não listada, retorna SC genérico
	if strings.Contains(loc, "santa catarina") || strings.Contains(loc, ", sc") || strings.Contains(loc, "-sc") {
		return "Santa Catarina"
	}
	return ""
}

func contains(s string, keywords ...string) bool {
	for _, k := range keywords {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

func (c *CrawlerService) setSourceStatus(name, status string, count int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, s := range c.status.Sources {
		if s.Name == name {
			c.status.Sources[i].Status = status
			c.status.Sources[i].LastSync = time.Now()
			if count > 0 {
				c.status.Sources[i].JobsFound = count
				c.status.JobsCrawled += count
			}
			return
		}
	}
}
