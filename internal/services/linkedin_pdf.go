package services

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"

	"github.com/encaixevaga/api/internal/models"
)

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ParseLinkedInPDF extrai dados do PDF exportado pelo LinkedIn via OpenAI
func ParseLinkedInPDF(pdfData []byte) (*models.LinkedInProfile, error) {
	tmp, err := writeTempFile(pdfData, "*.pdf")
	if err != nil {
		return nil, fmt.Errorf("erro ao criar arquivo temporário: %w", err)
	}
	defer removeTempFile(tmp)

	out, err := exec.Command("pdftotext", tmp, "-").Output()
	if err != nil {
		return nil, fmt.Errorf("pdftotext falhou: %w", err)
	}

	text := string(out)
	if len(text) < 100 {
		return nil, fmt.Errorf("PDF vazio ou ilegível")
	}

	return extractWithOpenAI(text)
}

func extractWithOpenAI(text string) (*models.LinkedInProfile, error) {
	if len(text) > 8000 {
		text = text[:8000]
	}

	prompt := fmt.Sprintf(`Analise este texto extraído de um perfil do LinkedIn e retorne um JSON estruturado.

TEXTO DO PERFIL:
%s

Retorne APENAS um JSON válido com esta estrutura exata (sem explicações, sem markdown):
{
  "first_name": "...",
  "last_name": "...",
  "headline": "...",
  "positions": [
    {"title": "cargo original", "company": "empresa", "current": true}
  ],
  "position_variations": ["variação PT 1", "variação EN 1", "..."],
  "skills": ["skill1", "skill2"],
  "experiences": ["Empresa 1", "Empresa 2"]
}

Regras OBRIGATÓRIAS:
- positions: apenas cargos reais da seção Experience, sem descrições de texto
- position_variations: OBRIGATÓRIO incluir pelo menos 10 traduções em PORTUGUÊS BRASILEIRO dos cargos encontrados. Exemplo: "Engineering Manager" → "Gerente de Engenharia", "Tech Lead" → "Líder Técnico", "Software Architect" → "Arquiteto de Software". Inclua também variações de senioridade: Júnior, Pleno, Sênior, Coordenador, Head, Especialista, Analista. Total: 20-25 itens misturando PT e EN.
- skills: tecnologias e competências (Top Skills + menções nas descrições)
- experiences: apenas nomes de empresas onde trabalhou`, text)

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		log.Println("⚠️  OPENAI_API_KEY não configurada — usando extração básica")
		return extractBasic(text), nil
	}
	log.Printf("🤖 Chamando OpenAI para extrair perfil (key: ...%s)", apiKey[len(apiKey)-6:])

	raw, err := callOpenAI(apiKey, prompt)
	if err != nil {
		log.Printf("❌ OpenAI erro: %v", err)
		return extractBasic(text), nil
	}
	log.Printf("✅ OpenAI respondeu (%d chars)", len(raw))

	raw = strings.TrimSpace(raw)
	if idx := strings.Index(raw, "{"); idx >= 0 {
		raw = raw[idx:]
	}
	if idx := strings.LastIndex(raw, "}"); idx >= 0 {
		raw = raw[:idx+1]
	}

	var parsed struct {
		FirstName          string            `json:"first_name"`
		LastName           string            `json:"last_name"`
		Headline           string            `json:"headline"`
		Positions          []models.Position `json:"positions"`
		PositionVariations []string          `json:"position_variations"`
		Skills             []string          `json:"skills"`
		Experiences        []string          `json:"experiences"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		log.Printf("❌ JSON parse erro: %v\nRaw: %s", err, raw[:minInt(200, len(raw))])
		return extractBasic(text), nil
	}
	log.Printf("✅ Parsed: %d cargos, %d variações, %d skills, %d empresas",
		len(parsed.Positions), len(parsed.PositionVariations), len(parsed.Skills), len(parsed.Experiences))

	// variações limpas e únicas
	seen := map[string]bool{}
	var variations []string
	for _, p := range parsed.Positions {
		seen[strings.ToLower(p.Title)] = true
	}
	for _, v := range parsed.PositionVariations {
		v = strings.TrimSpace(v)
		if v != "" && !seen[strings.ToLower(v)] {
			variations = append(variations, v)
			seen[strings.ToLower(v)] = true
		}
	}

	profile := &models.LinkedInProfile{
		FirstName:   parsed.FirstName,
		LastName:    parsed.LastName,
		Headline:    parsed.Headline,
		Positions:   parsed.Positions,
		Skills:      parsed.Skills,
		Experiences: parsed.Experiences,
		Variations:  variations,
	}

	return profile, nil
}

func isSectionHeader(s string) bool {
	headers := []string{"Experience", "Education", "Skills", "Summary", "Languages",
		"Certifications", "Honors", "Volunteer", "Publications", "Projects",
		"Courses", "Recommendations", "Contact", "Top Skills"}
	for _, h := range headers {
		if strings.EqualFold(s, h) {
			return true
		}
	}
	return false
}

// extractBasic: fallback sem OpenAI
func extractBasic(text string) *models.LinkedInProfile {
	profile := &models.LinkedInProfile{}
	lines := strings.Split(text, "\n")
	inTopSkills := false
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "Top Skills" {
			inTopSkills = true
			continue
		}
		if inTopSkills {
			if l == "" || isSectionHeader(l) {
				inTopSkills = false
				continue
			}
			if len(l) > 1 && len(l) < 60 {
				profile.Skills = appendUniq(profile.Skills, l)
			}
		}
		if strings.Contains(l, "|") && len(l) > 20 && profile.Headline == "" {
			profile.Headline = l
		}
	}
	return profile
}
