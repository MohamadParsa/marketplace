package postgresrepo

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

// Only inputs consumed by the secondary writers are captured here. The
// authoritative workspace, URL aliases and public shared metadata still commit
// in the original transaction. Before-images are independent of mutations.
type workspaceProjections struct {
	identity accessProjection
	finance  []byte
	gateways []byte
	products []byte
}

type accessProjection struct {
	users       []backoffice.User
	stores      []string
	roles       []identity.RoleDefinition
	grants      []identity.RoleGrant
	memberships []identity.StoreMembership
	owners      []backoffice.PurchaseOwner
}

func captureAccess(w backoffice.Workspace) accessProjection {
	out := accessProjection{
		users: slices.Clone(w.Users), memberships: slices.Clone(w.StoreMemberships),
		owners: slices.Clone(w.Purchases),
	}
	for _, s := range w.Stores {
		out.stores = append(out.stores, s.ID)
	}
	if w.Access != nil {
		out.grants = slices.Clone(w.Access.Grants)
		out.roles = slices.Clone(w.Access.Roles)
		for i := range out.roles {
			out.roles[i].Permissions = slices.Clone(out.roles[i].Permissions)
		}
	}
	return out
}

func financeProjection(c *commerce.State) ([]byte, error) {
	if c == nil {
		return nil, nil
	}
	return json.Marshal(struct {
		Accounts []commerce.CreditAccount
		Lots     []commerce.CreditLot
		Entries  []commerce.WalletEntry
		Deposits []commerce.Deposit
		Receipts []commerce.Receipt
	}{c.CreditAccounts, c.CreditLots, c.Entries, c.Deposits, c.Receipts})
}

func gatewayProjection(c *commerce.State) ([]byte, error) {
	var attempts []commerce.PaymentAttempt
	var operations []commerce.Operation
	if c != nil {
		for _, attempt := range c.PaymentAttempts {
			if attempt.Gateway != nil {
				attempts = append(attempts, attempt)
			}
		}
		for _, op := range c.Operations {
			if gatewayOperation(op) {
				operations = append(operations, op)
			}
		}
	}
	return json.Marshal(struct {
		Attempts   []commerce.PaymentAttempt
		Operations []commerce.Operation
	}{attempts, operations})
}

func productProjection(w backoffice.Workspace) ([]byte, error) {
	return json.Marshal(struct {
		Products []catalog.Product
		Variants []catalog.Variant
		Offers   []catalog.Offer
	}{w.Products, w.Variants, w.Offers})
}

func captureWorkspaceProjections(w backoffice.Workspace, compareProducts bool) (workspaceProjections, error) {
	p := workspaceProjections{identity: captureAccess(w)}
	var err error
	if p.finance, err = financeProjection(w.Commerce); err != nil {
		return p, err
	}
	if p.gateways, err = gatewayProjection(w.Commerce); err != nil {
		return p, err
	}
	if compareProducts {
		p.products, err = productProjection(w)
	}
	return p, err
}

type workspaceProjectionChanges struct {
	identity, finance, gateways, products bool
}

func changedWorkspaceProjections(before *workspaceProjections, w backoffice.Workspace, compareProducts bool) (workspaceProjectionChanges, error) {
	if before == nil {
		return workspaceProjectionChanges{identity: true, finance: true, gateways: true, products: true}, nil
	}
	after, err := captureWorkspaceProjections(w, compareProducts)
	if err != nil {
		return workspaceProjectionChanges{}, err
	}
	return workspaceProjectionChanges{
		identity: !reflect.DeepEqual(before.identity, after.identity),
		finance:  !bytes.Equal(before.finance, after.finance),
		gateways: !bytes.Equal(before.gateways, after.gateways),
		products: !bytes.Equal(before.products, after.products),
	}, nil
}
