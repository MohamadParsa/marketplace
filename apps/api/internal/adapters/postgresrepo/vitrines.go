package postgresrepo

import (
	"context"
	"errors"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (r *Repository) VerifiedVitrineByHost(ctx context.Context, host string, publishedOnly bool) (backoffice.Vitrine, error) {
	var site backoffice.Vitrine
	err := r.db.QueryRow(ctx, "SELECT v.payload FROM storefront_vitrines v JOIN storefront_vitrine_domains d ON d.vitrine_id=v.id WHERE d.host=$1 AND d.verified AND (NOT $2 OR v.published)", host, publishedOnly).Scan(&site)
	return site, vitrineError(err)
}

func (r *Repository) Vitrine(ctx context.Context, id string) (backoffice.Vitrine, error) {
	var site backoffice.Vitrine
	err := r.db.QueryRow(ctx, "SELECT payload FROM storefront_vitrines WHERE id=$1", id).Scan(&site)
	return site, vitrineError(err)
}

func (r *Repository) Vitrines(ctx context.Context) ([]backoffice.Vitrine, error) {
	rows, err := r.db.Query(ctx, "SELECT payload FROM storefront_vitrines ORDER BY id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[backoffice.Vitrine])
}

func (r *Repository) SaveVitrine(ctx context.Context, site backoffice.Vitrine, previous int) (backoffice.Vitrine, error) {
	return r.saveVitrine(ctx, site, previous, nil)
}

func (r *Repository) SaveVitrineWithMedia(ctx context.Context, site backoffice.Vitrine, previous int, assets ...content.BannerAsset) (backoffice.Vitrine, error) {
	return r.saveVitrine(ctx, site, previous, assets)
}

func (r *Repository) VitrineMedia(ctx context.Context, site, id string) (content.BannerAsset, error) {
	asset := content.BannerAsset{ID: id}
	err := r.db.QueryRow(ctx, "SELECT width,height,media FROM storefront_vitrine_media WHERE vitrine_id=$1 AND id=$2", site, id).Scan(&asset.Width, &asset.Height, &asset.Data)
	return asset, vitrineError(err)
}

func (r *Repository) saveVitrine(ctx context.Context, site backoffice.Vitrine, previous int, assets []content.BannerAsset) (backoffice.Vitrine, error) {
	site.Version = previous + 1
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if previous == 0 {
			if _, err := tx.Exec(ctx, "INSERT INTO storefront_vitrines(id, version, published, payload) VALUES($1,$2,$3,$4)", site.ID, site.Version, site.Published, site); err != nil {
				return err
			}
		} else {
			tag, err := tx.Exec(ctx, "UPDATE storefront_vitrines SET version=$2, published=$3, payload=$4 WHERE id=$1 AND version=$5", site.ID, site.Version, site.Published, site, previous)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return backoffice.ErrConflict
			}
		}
		if _, err := tx.Exec(ctx, "DELETE FROM storefront_vitrine_domains WHERE vitrine_id=$1", site.ID); err != nil {
			return err
		}
		for _, domain := range site.Domains {
			if _, err := tx.Exec(ctx, "INSERT INTO storefront_vitrine_domains(host,vitrine_id,verified) VALUES($1,$2,$3)", domain.Host, site.ID, domain.Verified); err != nil {
				return err
			}
		}
		for _, asset := range assets {
			if _, err := tx.Exec(ctx, "INSERT INTO storefront_vitrine_media(vitrine_id,id,width,height,media) VALUES($1,$2,$3,$4,$5)", site.ID, asset.ID, asset.Width, asset.Height, asset.Data); err != nil {
				return err
			}
		}
		return nil
	})
	return site, vitrineError(err)
}

func lockPublishedVitrine(ctx context.Context, tx pgx.Tx) error {
	site := backoffice.VitrineFromContext(ctx)
	if site.ID == "" {
		return nil
	}
	var version int
	err := tx.QueryRow(ctx, "SELECT version FROM storefront_vitrines WHERE id=$1 AND published FOR SHARE", site.ID).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && version != site.Version {
		return backoffice.ErrConflict
	}
	return err
}

func vitrineError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return backoffice.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		if pg.ConstraintName == "storefront_vitrine_domains_pkey" {
			return backoffice.ErrVitrineDomainTaken
		}
		return backoffice.ErrConflict
	}
	return err
}
