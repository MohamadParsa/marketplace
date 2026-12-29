package postgresrepo

import (
	"context"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

func (r *Repository) RecordSMSCampaignVisit(ctx context.Context, visit backoffice.SMSCampaignVisit) error {
	// Bound expiry work per landing, including when traffic resumes after a quiet period.
	_, err := r.db.Exec(ctx, `
		WITH expired AS (
			SELECT session_id, campaign, content FROM storefront_sms_campaign_visits
			WHERE visited_at < now() - interval '90 days'
			ORDER BY visited_at LIMIT 100 FOR UPDATE SKIP LOCKED
		), prune AS (
			DELETE FROM storefront_sms_campaign_visits AS visit USING expired
			WHERE (visit.session_id, visit.campaign, visit.content) = (expired.session_id, expired.campaign, expired.content)
		)
		INSERT INTO storefront_sms_campaign_visits (session_id, campaign, content)
		VALUES ($1::text::uuid, $2, $3)
		ON CONFLICT (session_id, campaign, content) DO NOTHING`, visit.SessionID, visit.Campaign, visit.Content)
	return err
}

func (r *Repository) SMSCampaignVisits(ctx context.Context, from, to time.Time) ([]backoffice.CampaignReportRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT (visited_at AT TIME ZONE 'Asia/Tehran')::date::text AS day,
		       campaign, content, count(*)
		FROM storefront_sms_campaign_visits
		WHERE visited_at >= $1 AND visited_at < $2
		GROUP BY 1, 2, 3 ORDER BY 1 DESC, 2, 3`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	report := []backoffice.CampaignReportRow{}
	for rows.Next() {
		row := backoffice.CampaignReportRow{Source: "cherriva", Medium: "sms"}
		if err = rows.Scan(&row.Day, &row.Campaign, &row.Content, &row.Visits); err != nil {
			return nil, err
		}
		row.ID = row.Day + "/" + row.Campaign + "/" + row.Content
		report = append(report, row)
	}
	return report, rows.Err()
}
