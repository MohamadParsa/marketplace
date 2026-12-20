package postgresrepo

import "context"

func (r *Repository) ReadFinancePayoutReceipt(ctx context.Context, paymentID string) ([]byte, error) {
	var data []byte
	err := r.db.QueryRow(ctx, "SELECT data FROM finance_payout_receipts WHERE payment_id=$1", paymentID).Scan(&data)
	return data, err
}
