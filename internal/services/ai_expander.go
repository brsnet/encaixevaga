package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/encaixevaga/api/internal/models"
)

// ExpandPositionsWithAI usa OpenAI para gerar variações PT/EN de cada cargo
// e retorna uma lista enriquecida de Positions
func ExpandPositionsWithAI(positions []models.Position) []models.Position {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		log.Println("OPENAI_API_KEY não configurada — pulando expansão de cargos")
		return positions
	}

	// coleta títulos únicos
	var titles []string
	seen := map[string]bool{}
	for _, p := range positions {
		if p.Title != "" && !seen[p.Title] {
			titles = append(titles, p.Title)
			seen[p.Title] = true
		}
	}
	if len(titles) == 0 {
		return positions
	}

	// monta prompt
	titlesJSON, _ := json.Marshal(titles)
	prompt := fmt.Sprintf(`Dado estes cargos de um profissional de tecnologia:
%s

Para cada cargo, retorne variações do nome em português e inglês que seriam usadas em buscas de vagas de emprego. Inclua abreviações comuns, sinônimos e variações de senioridade (Junior, Pleno, Senior).

Responda APENAS com um JSON array de strings, sem explicações. Exemplo:
["Engenheiro de Software", "Software Engineer", "Dev Backend", "Desenvolvedor", "Analista de Sistemas"]

Retorne entre 15 e 30 termos relevantes no total.`, string(titlesJSON))

	result, err := callOpenAI(apiKey, prompt)
	if err != nil {
		log.Printf("OpenAI expand error: %v", err)
		return positions
	}

	// parseia resposta — extrai array JSON
	result = strings.TrimSpace(result)
	// garante que começa com [
	if idx := strings.Index(result, "["); idx >= 0 {
		result = result[idx:]
	}
	if idx := strings.LastIndex(result, "]"); idx >= 0 {
		result = result[:idx+1]
	}

	var variations []string
	if err := json.Unmarshal([]byte(result), &variations); err != nil {
		log.Printf("OpenAI parse error: %v — raw: %s", err, result)
		return positions
	}

	// adiciona variações como posições extras (sem empresa, para uso nos termos de busca)
	existing := map[string]bool{}
	for _, p := range positions {
		existing[strings.ToLower(p.Title)] = true
	}

	var expanded []models.Position
	expanded = append(expanded, positions...)
	for _, v := range variations {
		v = strings.TrimSpace(v)
		if v != "" && !existing[strings.ToLower(v)] {
			expanded = append(expanded, models.Position{
				Title:   v,
				Current: false,
			})
			existing[strings.ToLower(v)] = true
		}
	}

	log.Printf("AI expandiu %d cargos → %d variações", len(titles), len(expanded))
	return expanded
}

func callOpenAI(apiKey, prompt string) (string, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"model": "gpt-4o-mini",
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"temperature": 0.3,
		"max_tokens":  500,
	})

	req, err := http.NewRequest("POST", "https://api.openai.com/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("OpenAI %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", err
	}
	if len(result.Choices) == 0 {
		return "", fmt.Errorf("sem resposta da OpenAI")
	}
	return result.Choices[0].Message.Content, nil
}
