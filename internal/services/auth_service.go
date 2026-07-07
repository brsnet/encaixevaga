package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/encaixevaga/api/internal/models"
	"github.com/encaixevaga/api/internal/repository"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/linkedin"
)

type AuthService struct {
	userRepo *repository.UserRepository
	oauth    *oauth2.Config
}

func NewAuthService(userRepo *repository.UserRepository) *AuthService {
	callbackURL := os.Getenv("LINKEDIN_CALLBACK_URL")
	if callbackURL == "" {
		callbackURL = "http://localhost:8080/auth/linkedin/callback"
	}

	cfg := &oauth2.Config{
		ClientID:     os.Getenv("LINKEDIN_CLIENT_ID"),
		ClientSecret: os.Getenv("LINKEDIN_CLIENT_SECRET"),
		RedirectURL:  callbackURL,
		Scopes:       []string{"openid", "profile", "email"},
		Endpoint:     linkedin.Endpoint,
	}

	return &AuthService{userRepo: userRepo, oauth: cfg}
}

// AuthURL retorna a URL de autorização do LinkedIn
func (s *AuthService) AuthURL(state string) string {
	return s.oauth.AuthCodeURL(state, oauth2.AccessTypeOnline)
}

// ExchangeCode troca o code pelo token e busca o perfil
func (s *AuthService) ExchangeCode(ctx context.Context, code string) (*models.User, error) {
	token, err := s.oauth.Exchange(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("troca de código falhou: %w", err)
	}

	profile, err := s.fetchProfile(ctx, token.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("falha ao buscar perfil: %w", err)
	}

	user := &models.User{
		LinkedInID:  profile.ID,
		Name:        profile.FirstName + " " + profile.LastName,
		Email:       profile.Email,
		Headline:    profile.Headline,
		PhotoURL:    profile.PhotoURL,
		AccessToken: token.AccessToken,
		Positions:   profile.Positions,
		Skills:      profile.Skills,
		UpdatedAt:   time.Now(),
	}

	// Persiste ou atualiza no banco
	if s.userRepo != nil {
		if err := s.userRepo.Upsert(user); err != nil {
			// não fatal; segue sem banco
			fmt.Printf("warn: upsert user: %v\n", err)
		}
	}

	return user, nil
}

// fetchProfile busca dados do perfil via LinkedIn API
func (s *AuthService) fetchProfile(ctx context.Context, accessToken string) (*models.LinkedInProfile, error) {
	client := &http.Client{Timeout: 10 * time.Second}

	profile := &models.LinkedInProfile{}

	// Dados básicos (OpenID Connect userinfo)
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.linkedin.com/v2/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var userinfo struct {
		Sub        string `json:"sub"`
		Name       string `json:"name"`
		GivenName  string `json:"given_name"`
		FamilyName string `json:"family_name"`
		Email      string `json:"email"`
		Picture    string `json:"picture"`
	}
	if err := json.Unmarshal(body, &userinfo); err != nil {
		return nil, fmt.Errorf("parse userinfo: %w", err)
	}

	profile.ID = userinfo.Sub
	profile.FirstName = userinfo.GivenName
	profile.LastName = userinfo.FamilyName
	profile.Email = userinfo.Email
	profile.PhotoURL = userinfo.Picture

	// Tenta buscar headline via /v2/me (pode retornar dependendo do app)
	profile.Headline = s.fetchHeadline(ctx, client, accessToken)

	// Tenta posições e skills (requer r_fullprofile — retorna vazio na maioria dos apps)
	profile.Positions = s.fetchPositions(ctx, client, accessToken)
	profile.Skills = s.fetchSkills(ctx, client, accessToken)

	// Fallback: deriva dados do headline quando API não retorna
	if len(profile.Positions) == 0 && profile.Headline != "" {
		profile.Positions = []models.Position{{Title: profile.Headline, Current: true}}
	}
	if len(profile.Skills) == 0 && profile.Headline != "" {
		// divide headline em termos como skills base
		for _, part := range strings.FieldsFunc(profile.Headline, func(r rune) bool {
			return r == '|' || r == '·' || r == '/' || r == ',' || r == '-'
		}) {
			part = strings.TrimSpace(part)
			if len(part) > 2 {
				profile.Skills = append(profile.Skills, part)
			}
		}
	}

	return profile, nil
}

func (s *AuthService) fetchHeadline(ctx context.Context, client *http.Client, token string) string {
	req, _ := http.NewRequestWithContext(ctx, "GET",
		"https://api.linkedin.com/v2/me?projection=(localizedHeadline)",
		nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("LinkedIn-Version", "202401")

	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return ""
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var result struct {
		Headline string `json:"localizedHeadline"`
	}
	json.Unmarshal(body, &result)
	return result.Headline
}

func (s *AuthService) fetchPositions(ctx context.Context, client *http.Client, token string) []models.Position {
	req, _ := http.NewRequestWithContext(ctx, "GET",
		"https://api.linkedin.com/v2/positions?q=members&projection=(elements*(title,company~(localizedName),timePeriod))",
		nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("LinkedIn-Version", "202401")

	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var result struct {
		Elements []struct {
			Title   string `json:"title"`
			Company struct {
				LocalizedName string `json:"localizedName"`
			} `json:"company~"`
			TimePeriod struct {
				EndDate *struct{} `json:"endDate"`
			} `json:"timePeriod"`
		} `json:"elements"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil
	}

	var positions []models.Position
	for _, el := range result.Elements {
		positions = append(positions, models.Position{
			Title:   el.Title,
			Company: el.Company.LocalizedName,
			Current: el.TimePeriod.EndDate == nil,
		})
	}
	return positions
}

func (s *AuthService) fetchSkills(ctx context.Context, client *http.Client, token string) []string {
	req, _ := http.NewRequestWithContext(ctx, "GET",
		"https://api.linkedin.com/v2/skills?q=members&projection=(elements*(name~(localized(pt_BR,en_US))))",
		nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("LinkedIn-Version", "202401")

	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		return nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var result struct {
		Elements []struct {
			Name struct {
				Localized map[string]string `json:"localized"`
			} `json:"name~"`
		} `json:"elements"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil
	}

	var skills []string
	seen := map[string]bool{}
	for _, el := range result.Elements {
		for _, name := range el.Name.Localized {
			name = strings.TrimSpace(name)
			if name != "" && !seen[name] {
				skills = append(skills, name)
				seen[name] = true
			}
		}
	}
	return skills
}
