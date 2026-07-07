package handlers

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/encaixevaga/api/internal/models"
	"github.com/encaixevaga/api/internal/services"
)

type AuthHandler struct {
	auth *services.AuthService
}

func NewAuthHandler(auth *services.AuthService) *AuthHandler {
	return &AuthHandler{auth: auth}
}

// GET /auth/linkedin — redireciona para o LinkedIn
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	state := randomState()
	http.SetCookie(w, &http.Cookie{
		Name:     "oauth_state",
		Value:    state,
		Path:     "/",
		HttpOnly: true,
		MaxAge:   300,
	})
	http.Redirect(w, r, h.auth.AuthURL(state), http.StatusFound)
}

// GET /auth/linkedin/callback — recebe o code e retorna o perfil
func (h *AuthHandler) Callback(w http.ResponseWriter, r *http.Request) {
	// valida state
	stateCookie, err := r.Cookie("oauth_state")
	if err != nil || stateCookie.Value != r.URL.Query().Get("state") {
		http.Error(w, "state inválido", http.StatusBadRequest)
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "código ausente", http.StatusBadRequest)
		return
	}

	user, err := h.auth.ExchangeCode(r.Context(), code)
	if err != nil {
		http.Error(w, fmt.Sprintf("falha na autenticação: %v", err), http.StatusInternalServerError)
		return
	}

	// Serializa perfil em cookie de sessão simples (produção usaria JWT)
	profileJSON, _ := json.Marshal(user)
	encoded := base64.StdEncoding.EncodeToString(profileJSON)
	http.SetCookie(w, &http.Cookie{
		Name:    "user_session",
		Value:   encoded,
		Path:    "/",
		MaxAge:  int((24 * time.Hour).Seconds()),
		// HttpOnly: true em produção
	})

	// Redireciona pro frontend com flag de sucesso
	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = "/"
	}
	http.Redirect(w, r, frontendURL+"?auth=success", http.StatusFound)
}

// GET /auth/me — retorna o perfil do usuário logado
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	if user == nil {
		http.Error(w, "não autenticado", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(user)
}

// POST /auth/public-profile — salva URL do perfil público e raspa dados
func (h *AuthHandler) SetPublicProfile(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	if user == nil {
		http.Error(w, "não autenticado", http.StatusUnauthorized)
		return
	}

	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.URL == "" {
		http.Error(w, "url obrigatória", http.StatusBadRequest)
		return
	}

	user.PublicProfileURL = body.URL

	// atualiza cookie com URL salva
	profileJSON, _ := json.Marshal(user)
	encoded := base64.StdEncoding.EncodeToString(profileJSON)
	http.SetCookie(w, &http.Cookie{
		Name:   "user_session",
		Value:  encoded,
		Path:   "/",
		MaxAge: int((24 * time.Hour).Seconds()),
	})

	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"status":"ok","url":"%s"}`, body.URL)
}

// POST /auth/import-linkedin — recebe PDF ou ZIP exportado do LinkedIn e extrai dados
func (h *AuthHandler) ImportLinkedIn(w http.ResponseWriter, r *http.Request) {
	user := userFromRequest(r)
	if user == nil {
		http.Error(w, "não autenticado", http.StatusUnauthorized)
		return
	}

	r.ParseMultipartForm(10 << 20) // 10MB
	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "arquivo obrigatório", http.StatusBadRequest)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "erro ao ler arquivo", http.StatusInternalServerError)
		return
	}

	// detecta tipo do arquivo: PDF ou ZIP
	var parsed *models.LinkedInProfile
	if len(data) > 4 && string(data[:4]) == "%PDF" {
		parsed, err = services.ParseLinkedInPDF(data)
	} else {
		parsed, err = services.ParseLinkedInExport(data)
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("erro ao processar arquivo: %v", err), http.StatusBadRequest)
		return
	}

	if len(parsed.Positions) > 0 {
		// ADICIONA ao existente, não substitui
		existing := map[string]bool{}
		for _, p := range user.Positions {
			existing[strings.ToLower(p.Title)] = true
		}
		for _, p := range parsed.Positions {
			if !existing[strings.ToLower(p.Title)] {
				user.Positions = append(user.Positions, p)
				existing[strings.ToLower(p.Title)] = true
			}
		}
	}
	if len(parsed.Skills) > 0 {
		existing := map[string]bool{}
		for _, s := range user.Skills {
			existing[strings.ToLower(s)] = true
		}
		for _, s := range parsed.Skills {
			if !existing[strings.ToLower(s)] {
				user.Skills = append(user.Skills, s)
				existing[strings.ToLower(s)] = true
			}
		}
	}
	if len(parsed.Experiences) > 0 {
		existing := map[string]bool{}
		for _, e := range user.Experiences {
			existing[strings.ToLower(e)] = true
		}
		for _, e := range parsed.Experiences {
			if !existing[strings.ToLower(e)] {
				user.Experiences = append(user.Experiences, e)
				existing[strings.ToLower(e)] = true
			}
		}
	}
	if len(parsed.Variations) > 0 {
		existing := map[string]bool{}
		for _, v := range user.Variations {
			existing[strings.ToLower(v)] = true
		}
		for _, v := range parsed.Variations {
			if !existing[strings.ToLower(v)] {
				user.Variations = append(user.Variations, v)
				existing[strings.ToLower(v)] = true
			}
		}
	}
	if parsed.Headline != "" {
		user.Headline = parsed.Headline
	}
	if parsed.FirstName != "" && user.Name == "" {
		user.Name = parsed.FirstName + " " + parsed.LastName
	}

	profileJSON, _ := json.Marshal(user)
	encoded := base64.StdEncoding.EncodeToString(profileJSON)
	http.SetCookie(w, &http.Cookie{
		Name:   "user_session",
		Value:  encoded,
		Path:   "/",
		MaxAge: int((24 * time.Hour).Seconds()),
	})

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"positions":   parsed.Positions,
		"skills":      parsed.Skills,
		"experiences": parsed.Experiences,
		"headline":    parsed.Headline,
	})
}

// GET /auth/logout
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:   "user_session",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"status":"logged_out"}`)
}

// GetUserFromRequest extrai o usuário do cookie de sessão (exportado para uso no main)
func GetUserFromRequest(r *http.Request) *models.User {
	return userFromRequest(r)
}

// userFromRequest extrai o usuário do cookie de sessão
func userFromRequest(r *http.Request) *models.User {
	cookie, err := r.Cookie("user_session")
	if err != nil {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(cookie.Value)
	if err != nil {
		return nil
	}
	var user models.User
	if err := json.Unmarshal(decoded, &user); err != nil {
		return nil
	}
	return &user
}

func randomState() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}
