package operationlog

import (
	"context"
	"regexp"
	"strings"
)

type CampaignTrace struct {
	First string `json:"first"`
	Last  string `json:"last"`
}

type campaignKey struct{}

var campaignLabel = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
var longNumber = regexp.MustCompile(`[0-9]{5}`)

func ValidCampaignTouch(value string) bool {
	fields := strings.Split(value, "|")
	if len(fields) != 5 {
		return false
	}
	source, medium, campaign, content, referrer := fields[0], fields[1], fields[2], fields[3], fields[4]
	return member(source, "direct", "bale", "sms", "email", "social", "seller", "search", "comparator", "referral") &&
		member(medium, "direct", "organic", "referral", "sms", "email", "cpc") &&
		(campaign == "" || campaignLabel.MatchString(campaign) && !longNumber.MatchString(campaign)) &&
		member(content, "", "banner", "hero", "post", "story", "catalog", "message") &&
		member(referrer, "", "google", "bale", "torob", "iranmarket", "instagram")
}

func WithCampaign(ctx context.Context, header string) context.Context {
	if len(header) > 250 {
		return ctx
	}
	first, last, ok := strings.Cut(header, ";")
	if !ok || !ValidCampaignTouch(first) || !ValidCampaignTouch(last) {
		return ctx
	}
	return context.WithValue(ctx, campaignKey{}, CampaignTrace{First: first, Last: last})
}

func Campaign(ctx context.Context) CampaignTrace {
	value, _ := ctx.Value(campaignKey{}).(CampaignTrace)
	return value
}

func (t CampaignTrace) AddAttributes(attrs map[string]any) {
	if t.First != "" && t.Last != "" {
		attrs["campaign_first"] = t.First
		attrs["campaign_last"] = t.Last
	}
}
