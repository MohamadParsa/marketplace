package catalog

import "testing"

func TestCancellationInheritanceExplicitFalseAndLegacyDefault(t *testing.T) {
	on, off := true, false
	categories := []Category{{ID: "root", WithdrawalBlocked: &on}, {ID: "near", ParentID: "root"}, {ID: "leaf", ParentID: "near"}}
	p := Product{ID: "p", CategoryID: "leaf"}
	v := Variant{ID: "v"}
	check := func(blocked bool, level, id string) {
		t.Helper()
		got := ResolveCancellation(categories, p, v)
		if got.Blocked != blocked || got.SourceLevel != level || got.SourceID != id {
			t.Fatal(got)
		}
	}
	check(true, "category", "root")
	categories[1].WithdrawalBlocked = &off
	check(false, "category", "near")
	p.WithdrawalBlocked = &on
	check(true, "product", "p")
	v.WithdrawalBlocked = &off
	check(false, "variant", "v")
	v.WithdrawalBlocked = nil
	check(true, "product", "p")
	p.WithdrawalBlocked = nil
	categories[1].WithdrawalBlocked = nil
	categories[0].WithdrawalBlocked = nil
	check(false, "default", "")
	categories[0].ParentID = "leaf"
	check(false, "default", "")
	var old *CancellationSnapshot
	if old.RestrictsWithdrawal() {
		t.Fatal("old order restricted")
	}
}
