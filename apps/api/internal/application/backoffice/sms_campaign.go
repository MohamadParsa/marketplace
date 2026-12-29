package backoffice

import (
	"context"
	"regexp"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type SMSCampaignVisit struct {
	SessionID string `json:"session_id"`
	Campaign  string `json:"campaign"`
	Content   string `json:"content"`
}

type smsCampaignRepository interface {
	RecordSMSCampaignVisit(context.Context, SMSCampaignVisit) error
	SMSCampaignVisits(context.Context, time.Time, time.Time) ([]CampaignReportRow, error)
}

var smsCampaignLabel = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
var smsCampaignSensitiveNumber = regexp.MustCompile(`[0-9]{5}`)
var smsCampaignSessionID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func (s *Service) RecordSMSCampaignVisit(ctx context.Context, visit SMSCampaignVisit) error {
	if !smsCampaignSessionID.MatchString(visit.SessionID) ||
		!smsCampaignLabel.MatchString(visit.Campaign) || smsCampaignSensitiveNumber.MatchString(visit.Campaign) ||
		(visit.Content != "handsfree" && visit.Content != "powerbank") {
		return ErrInvalid
	}
	repo, ok := s.repository.(smsCampaignRepository)
	if !ok {
		return ErrNotFound
	}
	return repo.RecordSMSCampaignVisit(ctx, visit)
}

func (s *Service) ReadSMSCampaignReport(ctx context.Context, actor identity.User, q operationlog.Query) (CampaignReport, error) {
	if _, err := s.logAdmin(ctx, actor); err != nil {
		return CampaignReport{}, err
	}
	if q.Validate() != nil || q.Cursor != "" {
		return CampaignReport{}, ErrInvalid
	}
	repo, ok := s.repository.(smsCampaignRepository)
	if !ok {
		return CampaignReport{}, ErrNotFound
	}
	loc := time.FixedZone("Tehran", 3*3600+30*60)
	now := s.clock.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	oldest := today.AddDate(0, 0, -89)
	end := today.AddDate(0, 0, 1)
	if !q.To.IsZero() && q.To.Before(end) {
		end = q.To.Add(time.Millisecond)
	}
	start := end.AddDate(0, 0, -30)
	if !q.From.IsZero() {
		start = q.From
	}
	if start.Before(oldest) {
		start = oldest
	}
	result := CampaignReport{Rows: []CampaignReportRow{}, Lines: []CampaignReportLine{}}
	if !start.Before(end) {
		return result, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := repo.SMSCampaignVisits(ctx, start, end)
	if err != nil {
		return CampaignReport{}, err
	}
	result.Rows = rows
	return result, nil
}
