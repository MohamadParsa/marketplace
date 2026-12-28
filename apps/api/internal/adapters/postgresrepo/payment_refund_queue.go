package postgresrepo

import (
	"context"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

// PendingPaymentRefunds reads only refund keys so the idle worker does not
// hydrate any catalog, media, wallet, or payment attempt data.
func (r *Repository) PendingPaymentRefunds(ctx context.Context, after string, limit int) ([]commerce.PaymentRefundKey, error) {
	relation, column := r.workspaceCommerceRelation()
	rows, err := r.db.Query(ctx, "SELECT f->>'id',f->>'purchase_id' FROM "+relation+
		" CROSS JOIN LATERAL jsonb_array_elements(coalesce(nullif("+column+"->'payment_refunds','null'),'[]')) f"+
		" WHERE singleton AND f->>'status'='pending' AND (f->>'id') COLLATE \"C\" > $1"+
		" ORDER BY (f->>'id') COLLATE \"C\" LIMIT $2", after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []commerce.PaymentRefundKey
	for rows.Next() {
		var key commerce.PaymentRefundKey
		if err = rows.Scan(&key.ID, &key.PurchaseID); err != nil {
			return nil, err
		}
		list = append(list, key)
	}
	return list, rows.Err()
}
