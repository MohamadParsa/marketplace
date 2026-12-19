package backoffice

import (
	"context"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

// StaffWorkspaceView selects internal read inputs. The authentication and
// response projection are still owned by each service method.
type StaffWorkspaceView string

const (
	StaffCatalogDirectory StaffWorkspaceView = "catalog-directory"
	StaffStoreSettings    StaffWorkspaceView = "store-settings"
	StaffStoreOrderAlerts StaffWorkspaceView = "store-order-alerts"
)

func (s *Service) staffWorkspace(ctx context.Context, view StaffWorkspaceView) (Workspace, error) {
	if repo, ok := s.repository.(interface {
		StaffWorkspace(context.Context, StaffWorkspaceView) (Workspace, error)
	}); ok {
		return repo.StaffWorkspace(ctx, view)
	}
	return s.repository.Snapshot(ctx)
}

func (s *Service) ReadCatalogDirectory(ctx context.Context, actor identity.User) (Workspace, error) {
	if actor.Surface != identity.SurfaceBackoffice {
		return Workspace{}, ErrForbidden
	}
	state, err := s.staffWorkspace(ctx, StaffCatalogDirectory)
	if err != nil {
		return Workspace{}, err
	}
	// The catalog grid counts products per brand. Axis conversion also uses
	// the existing product attributes to suggest combinations.
	directory := Workspace{
		Users: state.Users, Access: state.Access, StoreMemberships: state.StoreMemberships,
		Stores: state.Stores, Categories: state.Categories, Attributes: state.Attributes,
		Brands: state.Brands, WarrantyRequests: state.WarrantyRequests,
		RecordNumbers: state.RecordNumbers, DisplaySettings: state.DisplaySettings,
	}
	for _, p := range state.Products {
		directory.Products = append(directory.Products, catalog.Product{
			ID: p.ID, Name: p.Name, BrandID: p.BrandID, CategoryID: p.CategoryID,
			Attributes: p.Attributes, Status: p.Status, RequestStoreID: p.RequestStoreID,
		})
	}
	return panelState(directory, actor, true)
}

func (s *Service) snapshotWithoutBannerMedia(ctx context.Context) (Workspace, error) {
	if repo, ok := s.repository.(interface {
		PanelWorkspace(context.Context) (Workspace, error)
	}); ok {
		return repo.PanelWorkspace(ctx)
	}
	return s.repository.Snapshot(ctx)
}

func (s *Service) updateWithoutBannerMedia(ctx context.Context, apply func(*Workspace) error) error {
	if repo, ok := s.repository.(interface {
		UpdateWithoutBannerMedia(context.Context, func(*Workspace) error) error
	}); ok {
		return repo.UpdateWithoutBannerMedia(ctx, apply)
	}
	return s.repository.Update(ctx, apply)
}
