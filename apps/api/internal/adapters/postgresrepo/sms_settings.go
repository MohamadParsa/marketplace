package postgresrepo

import (
	"context"
	"encoding/json"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

// SMSSettingsSnapshot keeps authentication and message delivery out of the full workspace read.
func (r *Repository) SMSSettingsSnapshot(ctx context.Context) (*commerce.SMSSettings, error) {
	query := `SELECT payload #> '{commerce,integrations,sms}' FROM review_workspace WHERE singleton`
	if r.splitWorkspace {
		query = `SELECT section_commerce #> '{integrations,sms}' FROM review_workspace_storage WHERE singleton`
	}
	var raw []byte
	if err := r.db.QueryRow(ctx, query).Scan(&raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, nil
	}
	var settings *commerce.SMSSettings
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, err
	}
	return settings, nil
}
