package backofficememory

import (
	"context"
	"encoding/json"
	"slices"
	"sort"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
)

func (r *Repository) VerifiedVitrineByHost(ctx context.Context, host string, publishedOnly bool) (backoffice.Vitrine, error) {
	if err := ctx.Err(); err != nil {
		return backoffice.Vitrine{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, site := range r.vitrines {
		if (!publishedOnly || site.Published) && slices.ContainsFunc(site.Domains, func(d backoffice.VitrineDomain) bool { return d.Verified && d.Host == host }) {
			return cloneVitrine(site)
		}
	}
	return backoffice.Vitrine{}, backoffice.ErrNotFound
}

func (r *Repository) Vitrine(ctx context.Context, id string) (backoffice.Vitrine, error) {
	if err := ctx.Err(); err != nil {
		return backoffice.Vitrine{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	site, ok := r.vitrines[id]
	if !ok {
		return site, backoffice.ErrNotFound
	}
	return cloneVitrine(site)
}

func (r *Repository) Vitrines(ctx context.Context) ([]backoffice.Vitrine, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]backoffice.Vitrine, 0, len(r.vitrines))
	for _, site := range r.vitrines {
		copy, err := cloneVitrine(site)
		if err != nil {
			return nil, err
		}
		out = append(out, copy)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *Repository) SaveVitrine(ctx context.Context, site backoffice.Vitrine, previous int) (backoffice.Vitrine, error) {
	return r.saveVitrine(ctx, site, previous, nil)
}

func (r *Repository) SaveVitrineWithMedia(ctx context.Context, site backoffice.Vitrine, previous int, assets ...content.BannerAsset) (backoffice.Vitrine, error) {
	return r.saveVitrine(ctx, site, previous, assets)
}

func (r *Repository) VitrineMedia(ctx context.Context, site, id string) (content.BannerAsset, error) {
	if err := ctx.Err(); err != nil {
		return content.BannerAsset{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	asset, ok := r.vitrineMedia[site][id]
	if !ok {
		return asset, backoffice.ErrNotFound
	}
	asset.Data = slices.Clone(asset.Data)
	return asset, nil
}

func (r *Repository) saveVitrine(ctx context.Context, site backoffice.Vitrine, previous int, assets []content.BannerAsset) (backoffice.Vitrine, error) {
	if err := ctx.Err(); err != nil {
		return backoffice.Vitrine{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.vitrines[site.ID].Version != previous {
		return site, backoffice.ErrConflict
	}
	for id, item := range r.vitrines {
		if id == site.ID {
			continue
		}
		for _, domain := range site.Domains {
			if slices.ContainsFunc(item.Domains, func(other backoffice.VitrineDomain) bool { return other.Host == domain.Host }) {
				return site, backoffice.ErrVitrineDomainTaken
			}
		}
	}
	site.Version = previous + 1
	copy, err := cloneVitrine(site)
	if err != nil {
		return site, err
	}
	r.vitrines[site.ID] = copy
	for _, asset := range assets {
		if r.vitrineMedia[site.ID] == nil {
			r.vitrineMedia[site.ID] = make(map[string]content.BannerAsset)
		}
		a := asset
		a.Data = slices.Clone(a.Data)
		r.vitrineMedia[site.ID][a.ID] = a
	}
	return site, nil
}

func cloneVitrine(site backoffice.Vitrine) (backoffice.Vitrine, error) {
	data, err := json.Marshal(site)
	if err != nil {
		return backoffice.Vitrine{}, err
	}
	var copy backoffice.Vitrine
	err = json.Unmarshal(data, &copy)
	return copy, err
}
