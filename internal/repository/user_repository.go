package repository

import (
	"encoding/json"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/encaixevaga/api/internal/models"
)

type UserRepository struct {
	db *sqlx.DB
}

func NewUserRepository(db *sqlx.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Upsert(u *models.User) error {
	if r.db == nil {
		return nil
	}

	posJSON, _ := json.Marshal(u.Positions)
	skillsJSON, _ := json.Marshal(u.Skills)

	_, err := r.db.Exec(`
		INSERT INTO users (linkedin_id, name, email, headline, photo_url, access_token, positions, skills, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NOW(),NOW())
		ON CONFLICT (linkedin_id) DO UPDATE SET
			name=EXCLUDED.name, email=EXCLUDED.email, headline=EXCLUDED.headline,
			photo_url=EXCLUDED.photo_url, access_token=EXCLUDED.access_token,
			positions=EXCLUDED.positions, skills=EXCLUDED.skills, updated_at=NOW()
	`, u.LinkedInID, u.Name, u.Email, u.Headline, u.PhotoURL, u.AccessToken, posJSON, skillsJSON)

	return err
}

func (r *UserRepository) GetByLinkedInID(linkedInID string) (*models.User, error) {
	if r.db == nil {
		return nil, nil
	}

	var row struct {
		ID          string    `db:"id"`
		LinkedInID  string    `db:"linkedin_id"`
		Name        string    `db:"name"`
		Email       string    `db:"email"`
		Headline    string    `db:"headline"`
		PhotoURL    string    `db:"photo_url"`
		AccessToken string    `db:"access_token"`
		Positions   []byte    `db:"positions"`
		Skills      []byte    `db:"skills"`
		CreatedAt   time.Time `db:"created_at"`
		UpdatedAt   time.Time `db:"updated_at"`
	}

	err := r.db.Get(&row, `SELECT * FROM users WHERE linkedin_id=$1`, linkedInID)
	if err != nil {
		return nil, err
	}

	u := &models.User{
		ID:          row.ID,
		LinkedInID:  row.LinkedInID,
		Name:        row.Name,
		Email:       row.Email,
		Headline:    row.Headline,
		PhotoURL:    row.PhotoURL,
		AccessToken: row.AccessToken,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
	json.Unmarshal(row.Positions, &u.Positions)
	json.Unmarshal(row.Skills, &u.Skills)

	return u, nil
}
