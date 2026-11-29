package catalog

// Missing legacy settings inherit; missing order snapshots remain unrestricted.
type CancellationSnapshot struct {
	Blocked       bool   `json:"blocked"`
	SourceLevel   string `json:"source_level"`
	SourceID      string `json:"source_id,omitempty"`
	SourceName    string `json:"source_name,omitempty"`
	SourceVersion int    `json:"source_version,omitempty"`
}

func (p *CancellationSnapshot) RestrictsWithdrawal() bool { return p != nil && p.Blocked }

// ResolveCancellation applies only explicit policy, never warranty text or category names.
func ResolveCancellation(categories []Category, p Product, v Variant) CancellationSnapshot {
	if v.WithdrawalBlocked != nil {
		return CancellationSnapshot{*v.WithdrawalBlocked, "variant", v.ID, v.SKU, v.Version}
	}
	if p.WithdrawalBlocked != nil {
		return CancellationSnapshot{*p.WithdrawalBlocked, "product", p.ID, p.Name, p.Version}
	}
	seen := map[string]bool{}
	for id := p.CategoryID; id != "" && !seen[id]; {
		seen[id] = true
		found := false
		for _, c := range categories {
			if c.ID != id {
				continue
			}
			if c.WithdrawalBlocked != nil {
				return CancellationSnapshot{*c.WithdrawalBlocked, "category", c.ID, c.Name, c.Version}
			}
			id, found = c.ParentID, true
			break
		}
		if !found {
			break
		}
	}
	return CancellationSnapshot{SourceLevel: "default"}
}
