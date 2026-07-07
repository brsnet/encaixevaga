package crawler

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
	"github.com/encaixevaga/api/internal/models"
)

// newBrowser cria um browser headless usando Chromium do sistema (via env CHROME_BIN)
// ou o browser padrão do rod se não estiver definido.
func newBrowser() *rod.Browser {
	chromeBin := os.Getenv("CHROME_BIN")

	var u string
	if chromeBin != "" {
		u = launcher.New().
			Bin(chromeBin).
			Headless(true).
			Set("no-sandbox").
			Set("disable-gpu").
			Set("disable-dev-shm-usage").
			Set("disable-setuid-sandbox").
			Set("lang", "pt-BR").
			MustLaunch()
	} else {
		u = launcher.New().
			Headless(true).
			Set("no-sandbox").
			Set("disable-gpu").
			Set("disable-dev-shm-usage").
			Set("lang", "pt-BR").
			MustLaunch()
	}

	return rod.New().ControlURL(u).MustConnect()
}

// crawlIndeedHeadless raspa o Indeed usando Chromium headless
func (c *CrawlerService) crawlIndeedHeadless() (int, error) {
	browser := newBrowser()
	defer browser.MustClose()

	count := 0
	replacer := strings.NewReplacer(
		"ã", "a", "â", "a", "ô", "o", "é", "e", "ê", "e",
		"ç", "c", "í", "i", "ó", "o", "ú", "u", "á", "a",
	)

	for _, city := range models.SCCities {
		cityEnc := strings.ReplaceAll(city, " ", "+")
		url := fmt.Sprintf("https://br.indeed.com/jobs?q=tecnico&l=%s%%2C+SC&sort=date", cityEnc)

		page, err := browser.Page(proto.TargetCreateTarget{URL: url})
		if err != nil {
			log.Printf("Indeed headless error for %s: %v", city, err)
			continue
		}

		// aguarda lista de vagas carregar
		page.Timeout(15 * time.Second).MustWaitLoad()
		_ = page.Timeout(8 * time.Second).WaitElementsMoreThan("[data-testid='slider_item'], .job_seen_beacon", 0)

		elements, err := page.Elements("[data-testid='slider_item'], .job_seen_beacon, .tapItem")
		if err != nil || len(elements) == 0 {
			log.Printf("Indeed: nenhum elemento em %s", city)
			page.MustClose()
			continue
		}

		for _, el := range elements {
			title := elText(el, "[data-testid='jobTitle'] span, .jobTitle span, h2 span")
			company := elText(el, "[data-testid='company-name'], .companyName")
			location := elText(el, "[data-testid='text-location'], .companyLocation")
			href, _ := el.Element("a")
			srcURL := ""
			if href != nil {
				if h, err2 := href.Attribute("href"); err2 == nil && h != nil {
					srcURL = "https://br.indeed.com" + *h
				}
			}

			_ = replacer // usado só para slug; cidade vem do location

			job := models.Job{
				Title:     strings.TrimSpace(title),
				Company:   strings.TrimSpace(company),
				City:      extractSCCity(location),
				State:     "SC",
				TechArea:  inferTechArea(title),
				Level:     inferLevel(title),
				Source:    "indeed",
				SourceURL: srcURL,
				PostedAt:  time.Now(),
			}

			if job.Title == "" || job.City == "" {
				continue
			}

			if err2 := c.jobRepo.Insert(&job); err2 == nil {
				count++
			}
		}

		page.MustClose()
		time.Sleep(3 * time.Second)
	}

	return count, nil
}

// crawlGlassdoorHeadless raspa o Glassdoor usando Chromium headless
func (c *CrawlerService) crawlGlassdoorHeadless() (int, error) {
	browser := newBrowser()
	defer browser.MustClose()

	count := 0

	// IDs de localização do Glassdoor para cidades de SC
	cityIDs := map[string]string{
		"Joinville":          "IC2420847",
		"Blumenau":           "IC2416838",
		"Florianópolis":      "IC2419941",
		"Jaraguá do Sul":     "IC2420210",
		"Chapecó":            "IC2417977",
		"Itajaí":             "IC2420293",
		"Criciúma":           "IC2418446",
		"São José":           "IC2423076",
		"Balneário Camboriú": "IC2416208",
	}

	for city, locID := range cityIDs {
		citySlug := strings.ToLower(strings.NewReplacer(
			" ", "-", "ã", "a", "â", "a", "ô", "o", "é", "e",
			"ê", "e", "ç", "c", "í", "i", "ó", "o", "ú", "u", "á", "a",
		).Replace(city))

		url := fmt.Sprintf(
			"https://www.glassdoor.com.br/Vaga/%s-sc-tecnico-vagas-SRCH_IL.0,%d_%s_KO%d,%d.htm",
			citySlug, len(citySlug)+3, locID, len(citySlug)+3, len(citySlug)+3+7,
		)

		page, err := browser.Page(proto.TargetCreateTarget{URL: url})
		if err != nil {
			log.Printf("Glassdoor headless error for %s: %v", city, err)
			continue
		}

		page.Timeout(15 * time.Second).MustWaitLoad()
		_ = page.Timeout(8 * time.Second).WaitElementsMoreThan("[data-test='jobListing'], li[data-id]", 0)

		elements, err := page.Elements("[data-test='jobListing'], li[data-id], .react-job-listing")
		if err != nil || len(elements) == 0 {
			log.Printf("Glassdoor: nenhum elemento em %s", city)
			page.MustClose()
			continue
		}

		for _, el := range elements {
			title := elText(el, "[data-test='job-title'], .job-title, a[data-test='job-title']")
			company := elText(el, "[data-test='employer-name'], .employer-name, .EmployerProfile")
			location := elText(el, "[data-test='emp-location'], .location, .css-1buaf54")

			href, _ := el.Element("a[data-test='job-title'], a.jobLink, a[href*='/Vaga/']")
			srcURL := ""
			if href != nil {
				if h, err2 := href.Attribute("href"); err2 == nil && h != nil {
					if strings.HasPrefix(*h, "http") {
						srcURL = *h
					} else {
						srcURL = "https://www.glassdoor.com.br" + *h
					}
				}
			}

			job := models.Job{
				Title:     strings.TrimSpace(title),
				Company:   strings.TrimSpace(company),
				City:      extractSCCity(location + " " + city),
				State:     "SC",
				TechArea:  inferTechArea(title),
				Level:     inferLevel(title),
				Source:    "glassdoor",
				SourceURL: srcURL,
				PostedAt:  time.Now(),
			}

			if job.Title == "" || job.City == "" {
				continue
			}

			if err2 := c.jobRepo.Insert(&job); err2 == nil {
				count++
			}
		}

		page.MustClose()
		time.Sleep(4 * time.Second)
	}

	return count, nil
}

// crawlGupyHeadless raspa o portal Gupy usando Chromium headless
func (c *CrawlerService) crawlGupyHeadless() (int, error) {
	browser := newBrowser()
	defer browser.MustClose()

	count := 0
	terms := c.getSearchTermsDedup()

	for _, term := range terms {
		url := fmt.Sprintf(
			"https://portal.gupy.io/job-search/term=%s&state=Santa%%20Catarina",
			strings.ReplaceAll(term, " ", "%20"),
		)

		page, err := browser.Page(proto.TargetCreateTarget{URL: url})
		if err != nil {
			log.Printf("Gupy headless error for %s: %v", term, err)
			continue
		}

		page.Timeout(15 * time.Second).MustWaitLoad()
		_ = page.Timeout(8 * time.Second).WaitElementsMoreThan(
			"article[data-testid], [data-testid='vacancy-card'], li[class*='sc-']", 0,
		)

		elements, err := page.Elements("article[data-testid], [data-testid='vacancy-card'], li[class*='VacancyCard']")
		if err != nil || len(elements) == 0 {
			log.Printf("Gupy: nenhuma vaga para %s", term)
			page.MustClose()
			time.Sleep(2 * time.Second)
			continue
		}

		for _, el := range elements {
			title := elText(el, "[data-testid='vacancy-name'], h3, h2, [class*='title']")
			company := elText(el, "[data-testid='vacancy-company-name'], [class*='company'], [class*='Company']")
			location := elText(el, "[data-testid='vacancy-city'], [class*='location'], [class*='city']")
			href, _ := el.Element("a")
			srcURL := ""
			if href != nil {
				if h, err2 := href.Attribute("href"); err2 == nil && h != nil {
					if strings.HasPrefix(*h, "http") {
						srcURL = *h
					} else {
						srcURL = "https://portal.gupy.io" + *h
					}
				}
			}

			job := models.Job{
				Title:     strings.TrimSpace(title),
				Company:   strings.TrimSpace(company),
				City:      extractSCCity(location + " Santa Catarina"),
				State:     "SC",
				TechArea:  inferTechArea(title),
				Level:     inferLevel(title),
				Source:    "gupy",
				SourceURL: srcURL,
				PostedAt:  time.Now(),
			}

			if job.Title == "" || job.City == "" {
				continue
			}

			if err2 := c.jobRepo.Insert(&job); err2 == nil {
				count++
			}
		}

		page.MustClose()
		time.Sleep(3 * time.Second)
	}

	return count, nil
}

// crawlInfoJobsHeadless raspa o InfoJobs usando Chromium headless
func (c *CrawlerService) crawlInfoJobsHeadless() (int, error) {
	browser := newBrowser()
	defer browser.MustClose()

	count := 0
	terms := c.getSearchTermsDedup()

	for _, term := range terms {
		termSlug := strings.ToLower(strings.ReplaceAll(term, " ", "-"))
		url := fmt.Sprintf(
			"https://www.infojobs.com.br/empregos/%s/sc.aspx",
			termSlug,
		)

		page, err := browser.Page(proto.TargetCreateTarget{URL: url})
		if err != nil {
			log.Printf("InfoJobs headless error for %s: %v", term, err)
			continue
		}

		page.Timeout(15 * time.Second).MustWaitLoad()
		_ = page.Timeout(8 * time.Second).WaitElementsMoreThan(
			"[class*='ij-OfferCard'], [data-testid*='offer'], li[class*='offer']", 0,
		)

		elements, err := page.Elements("[class*='ij-OfferCard'], [data-testid*='offer-item'], article[class*='offer']")
		if err != nil || len(elements) == 0 {
			log.Printf("InfoJobs: nenhuma vaga para %s", term)
			page.MustClose()
			time.Sleep(2 * time.Second)
			continue
		}

		for _, el := range elements {
			title := elText(el, "h2, h3, [class*='title'], [class*='Title']")
			company := elText(el, "[class*='company'], [class*='Company'], [class*='employer']")
			location := elText(el, "[class*='location'], [class*='city'], [class*='Location']")
			href, _ := el.Element("a")
			srcURL := ""
			if href != nil {
				if h, err2 := href.Attribute("href"); err2 == nil && h != nil {
					if strings.HasPrefix(*h, "http") {
						srcURL = *h
					} else {
						srcURL = "https://www.infojobs.com.br" + *h
					}
				}
			}

			job := models.Job{
				Title:     strings.TrimSpace(title),
				Company:   strings.TrimSpace(company),
				City:      extractSCCity(location),
				State:     "SC",
				TechArea:  inferTechArea(title),
				Level:     inferLevel(title),
				Source:    "infojobs",
				SourceURL: srcURL,
				PostedAt:  time.Now(),
			}

			if job.Title == "" || job.City == "" {
				continue
			}

			if err2 := c.jobRepo.Insert(&job); err2 == nil {
				count++
			}
		}

		page.MustClose()
		time.Sleep(3 * time.Second)
	}

	return count, nil
}

// elText extrai texto do primeiro seletor que der match
func elText(el *rod.Element, selector string) string {
	// tenta cada seletor separado por vírgula
	for _, sel := range strings.Split(selector, ",") {
		sel = strings.TrimSpace(sel)
		child, err := el.Element(sel)
		if err == nil && child != nil {
			txt, err2 := child.Text()
			if err2 == nil && txt != "" {
				return txt
			}
		}
	}
	return ""
}
