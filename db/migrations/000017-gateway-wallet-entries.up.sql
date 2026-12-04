ALTER TABLE commerce_wallet_entries
 DROP CONSTRAINT commerce_wallet_entries_kind_check,
 DROP CONSTRAINT commerce_wallet_entries_check;

ALTER TABLE commerce_wallet_entries
 ADD CONSTRAINT commerce_wallet_entries_kind_check
  CHECK (kind IN ('deposit-credit','gateway-credit','order-payment','manual-refund','order-cancel-credit','admin-credit')),
 ADD CONSTRAINT commerce_wallet_entries_check
  CHECK ((kind IN ('deposit-credit','gateway-credit','order-cancel-credit','admin-credit') AND amount > 0)
     OR (kind IN ('order-payment','manual-refund') AND amount < 0));
