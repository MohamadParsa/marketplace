package postgresrepo

import "context"

func (r *Repository) TorobFeedPublicKey(ctx context.Context) (*string, error) {
	relation, column := r.workspaceCommerceRelation()
	var key *string
	err := r.db.QueryRow(ctx, "SELECT "+column+" #>> '{integrations,torob_feed,public_key}' FROM "+relation+" WHERE singleton").Scan(&key)
	return key, err
}
