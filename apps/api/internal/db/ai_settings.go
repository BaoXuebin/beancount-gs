package db

import (
	"context"
	"database/sql"
	"errors"
)

type ModelSettings struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	BaseURL  string `json:"base_url"`
	APIKey   string `json:"api_key,omitempty"`
}

func (s *Store) ModelSettings(ctx context.Context) (*ModelSettings, error) {
	var m ModelSettings
	err := s.db.QueryRowContext(ctx, "SELECT provider,model,base_url,api_key FROM ai_settings WHERE id=1").Scan(&m.Provider, &m.Model, &m.BaseURL, &m.APIKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &m, err
}
func (s *Store) SaveModelSettings(ctx context.Context, m ModelSettings) error {
	_, err := s.db.ExecContext(ctx, "INSERT OR REPLACE INTO ai_settings(id,provider,model,base_url,api_key) VALUES(1,?,?,?,?)", m.Provider, m.Model, m.BaseURL, m.APIKey)
	return err
}
