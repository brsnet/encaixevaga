package services

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/encaixevaga/api/internal/models"
)

// ParseLinkedInExport processa o ZIP exportado pelo LinkedIn
func ParseLinkedInExport(data []byte) (*models.LinkedInProfile, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("arquivo inválido: %w", err)
	}

	files := map[string][]byte{}
	for _, f := range r.File {
		name := f.Name
		base := name
		if idx := strings.LastIndex(name, "/"); idx >= 0 {
			base = name[idx+1:]
		}
		base = strings.ToLower(base)
		rc, err := f.Open()
		if err != nil {
			continue
		}
		content, _ := io.ReadAll(rc)
		rc.Close()
		files[base] = content
	}

	profile := &models.LinkedInProfile{}

	// ── Profile.csv ──────────────────────────────────────────────────────────
	if content, ok := files["profile.csv"]; ok {
		rows := readCSV(content)
		if len(rows) >= 2 {
			hdr := indexHeader(rows[0])
			row := rows[1]
			profile.FirstName = get(row, hdr, "first name")
			profile.LastName = get(row, hdr, "last name")
			profile.Headline = get(row, hdr, "headline")
			summary := get(row, hdr, "summary")
			industry := get(row, hdr, "industry")

			// Posições: divide headline por | · e depois por &
			profile.Positions = parsePositions(profile.Headline)

			// Skills: headline segmentos + tech do summary + industry
			profile.Skills = extractSkills(profile.Headline, summary, industry)
		}
	}

	// ── Positions.csv (export completo) ──────────────────────────────────────
	if content, ok := files["positions.csv"]; ok {
		rows := readCSV(content)
		if len(rows) >= 2 {
			hdr := indexHeader(rows[0])
			profile.Positions = nil
			for _, row := range rows[1:] {
				title := get(row, hdr, "title")
				company := get(row, hdr, "company name")
				if company == "" {
					company = get(row, hdr, "company")
				}
				end := get(row, hdr, "finished on")
				if title != "" {
					profile.Positions = append(profile.Positions, models.Position{
						Title:   title,
						Company: company,
						Current: end == "" || strings.EqualFold(end, "present"),
					})
					if company != "" {
						profile.Experiences = appendUniq(profile.Experiences, company)
					}
				}
			}
		}
	}

	// ── Skills.csv (export completo) ─────────────────────────────────────────
	if content, ok := files["skills.csv"]; ok {
		rows := readCSV(content)
		if len(rows) >= 2 {
			hdr := indexHeader(rows[0])
			for _, row := range rows[1:] {
				skill := get(row, hdr, "name")
				if skill == "" && len(row) > 0 {
					skill = strings.TrimSpace(row[0])
				}
				if skill != "" {
					profile.Skills = appendUniq(profile.Skills, skill)
				}
			}
		}
	}

	// ── Recommendations_Received.csv — empresas onde trabalhou ───────────────
	if content, ok := files["recommendations_received.csv"]; ok {
		rows := readCSV(content)
		if len(rows) >= 2 {
			hdr := indexHeader(rows[0])
			for _, row := range rows[1:] {
				// empresa do recomendador = empresa onde o usuário trabalhou junto
				company := get(row, hdr, "company")
				if company != "" {
					profile.Experiences = appendUniq(profile.Experiences, company)
				}
				// job title do recomendador pode indicar nível de hierarquia
				// mas não é cargo do usuário, então não adiciona em Positions
			}
		}
	}

	// ── Invitations.csv — URL do perfil ──────────────────────────────────────
	if content, ok := files["invitations.csv"]; ok {
		rows := readCSV(content)
		if len(rows) >= 2 {
			hdr := indexHeader(rows[0])
			for _, row := range rows[1:] {
				url := get(row, hdr, "inviterprofileurl")
				if url != "" && strings.Contains(url, "/in/") {
					profile.ID = extractLinkedInID(url)
					break
				}
			}
		}
	}

	if len(profile.Positions) == 0 && len(profile.Skills) == 0 && profile.Headline == "" {
		return nil, fmt.Errorf("nenhum dado encontrado. Verifique se o arquivo é um export do LinkedIn")
	}

	return profile, nil
}

// parsePositions divide o headline em cargos individuais
// Ex: "Architect & Engineering Manager | FinTech Platforms | Multicloud..."
// → ["Architect", "Engineering Manager"]
func parsePositions(headline string) []models.Position {
	if headline == "" {
		return nil
	}

	// pega só o primeiro segmento antes do primeiro |
	firstSegment := regexp.MustCompile(`\s*\|\s*`).Split(headline, -1)[0]

	// divide por & e / dentro do primeiro segmento
	parts := regexp.MustCompile(`\s*[&/]\s*`).Split(firstSegment, -1)

	var positions []models.Position
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if len(p) >= 3 {
			positions = append(positions, models.Position{
				Title:   p,
				Current: i == 0,
			})
		}
	}
	return positions
}

// extractSkills extrai skills individuais do headline, summary e industry
func extractSkills(headline, summary, industry string) []string {
	var skills []string

	// segmentos do headline (após o primeiro | )
	parts := regexp.MustCompile(`\s*\|\s*`).Split(headline, -1)
	for _, part := range parts[1:] { // pula o primeiro (é cargo)
		// divide cada segmento por , e &
		subParts := regexp.MustCompile(`\s*[,&]\s*`).Split(part, -1)
		for _, sp := range subParts {
			sp = strings.TrimSpace(sp)
			// remove parênteses
			sp = regexp.MustCompile(`[()]`).ReplaceAllString(sp, "")
			sp = strings.TrimSpace(sp)
			if len(sp) >= 2 {
				skills = appendUniq(skills, sp)
			}
		}
	}

	// industry como skill
	if industry != "" {
		skills = appendUniq(skills, industry)
	}

	// palavras-chave técnicas do summary
	techPatterns := []string{
		`AWS`, `GCP`, `Azure`, `Docker`, `Kubernetes`, `Terraform`,
		`Go\b`, `Golang`, `Java\b`, `Python`, `Node\.?JS`, `React`,
		`TypeScript`, `SQL`, `NoSQL`, `MongoDB`, `PostgreSQL`, `Redis`,
		`Kafka`, `RabbitMQ`, `gRPC`, `REST`, `GraphQL`, `CI/CD`,
		`DevOps`, `SRE`, `DORA`, `Observability`, `FinTech`,
		`Microservices`, `Event-Driven`, `Scrum`, `Agile`,
		`Machine Learning`, `AI\b`, `LLM`,
	}
	for _, p := range techPatterns {
		re, err := regexp.Compile(`(?i)\b` + p + `\b`)
		if err != nil {
			continue
		}
		if m := re.FindString(summary + " " + headline); m != "" {
			skills = appendUniq(skills, m)
		}
	}

	return skills
}

func appendUniq(slice []string, val string) []string {
	val = strings.TrimSpace(val)
	if val == "" {
		return slice
	}
	for _, s := range slice {
		if strings.EqualFold(s, val) {
			return slice
		}
	}
	return append(slice, val)
}

func extractLinkedInID(url string) string {
	parts := strings.Split(url, "/in/")
	if len(parts) < 2 {
		return ""
	}
	id := strings.Split(parts[1], "/")[0]
	return strings.Split(id, "?")[0]
}

func readCSV(data []byte) [][]string {
	r := csv.NewReader(bytes.NewReader(data))
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	rows, _ := r.ReadAll()
	return rows
}

func indexHeader(header []string) map[string]int {
	m := map[string]int{}
	for i, h := range header {
		m[strings.ToLower(strings.TrimSpace(h))] = i
	}
	return m
}

func get(row []string, hdr map[string]int, key string) string {
	if i, ok := hdr[key]; ok && i < len(row) {
		return strings.TrimSpace(row[i])
	}
	return ""
}
