package models

import (
	"regexp"
	"strings"
	"time"
)

// User representa um usuário autenticado via LinkedIn
type User struct {
	ID          string    `db:"id"           json:"id"`
	LinkedInID  string    `db:"linkedin_id"  json:"linkedin_id"`
	Name        string    `db:"name"         json:"name"`
	Email       string    `db:"email"        json:"email"`
	Headline    string    `db:"headline"     json:"headline"`
	PhotoURL         string    `db:"photo_url"          json:"photo_url"`
	PublicProfileURL string    `db:"public_profile_url" json:"public_profile_url"`
	AccessToken      string    `db:"access_token"       json:"-"`
	CreatedAt   time.Time `db:"created_at"   json:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"   json:"updated_at"`

	// Dados do perfil LinkedIn (armazenados como JSON no banco)
	Positions   []Position `db:"-" json:"positions"`
	Skills      []string   `db:"-" json:"skills"`
	Experiences []string   `db:"-" json:"experiences"`
	Variations  []string   `db:"-" json:"variations"`
}

// Position representa um cargo/experiência do perfil LinkedIn
type Position struct {
	Title     string `json:"title"`
	Company   string `json:"company"`
	Current   bool   `json:"current"`
	StartYear int    `json:"start_year"`
}

// LinkedInProfile é o perfil completo retornado pelo LinkedIn API
type LinkedInProfile struct {
	ID        string     `json:"id"`
	FirstName string     `json:"localizedFirstName"`
	LastName  string     `json:"localizedLastName"`
	Headline  string     `json:"localizedHeadline"`
	PhotoURL  string     `json:"photo_url"`
	Email     string     `json:"email"`
	Positions   []Position `json:"positions"`
	Skills      []string   `json:"skills"`
	Experiences []string   `json:"experiences"` // empresas onde trabalhou
	Variations  []string   `json:"variations"`  // variações PT/EN dos cargos para busca
}

// UserSearchProfile é o perfil de busca derivado do LinkedIn
// usado para personalizar o crawler
type UserSearchProfile struct {
	Terms    []string // termos de busca derivados do perfil
	Titles   []string // cargos do usuário
	Skills   []string // skills do usuário
	Keywords []string // palavras-chave combinadas
}

// stopWords são palavras sem valor de busca em PT/EN
var stopWords = map[string]bool{
	"de": true, "do": true, "da": true, "dos": true, "das": true,
	"em": true, "no": true, "na": true, "nos": true, "nas": true,
	"e": true, "ou": true, "o": true, "a": true, "os": true, "as": true,
	"um": true, "uma": true, "para": true, "por": true, "com": true,
	"the": true, "of": true, "in": true, "and": true, "or": true,
	"for": true, "at": true, "to": true, "an": true,
}

// extractKeywords extrai palavras significativas de uma frase
func extractKeywords(phrase string) []string {
	// divide por espaço, /, |, &, -
	re := regexp.MustCompile(`[\s/|&\-,]+`)
	words := re.Split(strings.ToLower(phrase), -1)
	var kws []string
	seen := map[string]bool{}
	for _, w := range words {
		w = strings.TrimSpace(w)
		if len(w) >= 3 && !stopWords[w] && !seen[w] {
			kws = append(kws, w)
			seen[w] = true
		}
	}
	return kws
}

// BuildSearchProfile deriva termos de busca a partir do perfil do usuário
func BuildSearchProfile(u *User) *UserSearchProfile {
	seen := map[string]bool{}
	profile := &UserSearchProfile{}

	addTerm := func(term string) {
		term = strings.TrimSpace(term)
		if term == "" || seen[strings.ToLower(term)] {
			return
		}
		profile.Keywords = append(profile.Keywords, term)
		seen[strings.ToLower(term)] = true

		// também adiciona palavras individuais da frase
		for _, kw := range extractKeywords(term) {
			if !seen[kw] {
				profile.Keywords = append(profile.Keywords, kw)
				seen[kw] = true
			}
		}
	}

	// cargos reais (maior prioridade)
	for _, p := range u.Positions {
		if p.Title != "" {
			profile.Titles = append(profile.Titles, p.Title)
			addTerm(p.Title)
		}
	}

	// variações PT/EN geradas pela IA
	for _, v := range u.Variations {
		addTerm(v)
	}

	// skills técnicas
	for _, s := range u.Skills {
		if !seen[strings.ToLower(s)] {
			profile.Skills = append(profile.Skills, s)
			addTerm(s)
		}
	}

	// experiências (empresas)
	for _, e := range u.Experiences {
		addTerm(e)
	}

	// fallback se perfil vazio
	if len(profile.Keywords) == 0 {
		profile.Keywords = []string{"técnico"}
	}

	profile.Terms = profile.Keywords
	return profile
}
