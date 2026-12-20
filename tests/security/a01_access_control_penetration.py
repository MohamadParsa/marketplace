#!/usr/bin/env python3
"""Black-box A01 access-control penetration checks.

The test intentionally knows only HTTP contracts. It does not import application
packages or use the review database. Supply tokens and resource IDs from an
isolated test environment through environment variables before running it.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
from dataclasses import dataclass
from typing import Any
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen


@dataclass
class Response:
    status: int
    body: str
    headers: dict[str, str]


class PenetrationTest:
    def __init__(self, base_url: str, timeout: float) -> None:
        self.base_url = base_url.rstrip("/")
        self.timeout = timeout
        self.failures: list[str] = []
        self.skips: list[str] = []
        self.executed = 0

    def request(
        self,
        method: str,
        path: str,
        *,
        token: str | None = None,
        cookie: str | None = None,
        body: Any | None = None,
    ) -> Response:
        headers = {"Accept": "application/json"}
        if token:
            headers["Authorization"] = f"Bearer {token}"
        if cookie:
            headers["Cookie"] = cookie
        payload = None
        if body is not None:
            payload = json.dumps(body).encode("utf-8")
            headers["Content-Type"] = "application/json"
        request = Request(self.base_url + path, data=payload, headers=headers, method=method)
        try:
            with urlopen(request, timeout=self.timeout) as response:
                return Response(
                    response.status,
                    response.read().decode("utf-8", "replace"),
                    {key.lower(): value for key, value in response.headers.items()},
                )
        except HTTPError as error:
            return Response(
                error.code,
                error.read().decode("utf-8", "replace"),
                {key.lower(): value for key, value in error.headers.items()},
            )
        except URLError as error:
            raise RuntimeError(f"request failed for {method} {path}: {error}") from error

    def check(self, name: str, response: Response, expected: set[int], forbidden: tuple[str, ...] = ()) -> None:
        self.executed += 1
        if response.status not in expected:
            self.failures.append(f"{name}: expected {sorted(expected)}, got {response.status} body={response.body[:240]!r}")
            return
        lowered = response.body.lower()
        leaked = [value for value in forbidden if value.lower() in lowered]
        if leaked:
            self.failures.append(f"{name}: response leaked forbidden markers {leaked}")

    def skip(self, name: str, reason: str) -> None:
        self.skips.append(f"{name}: {reason}")

    def run(self, values: dict[str, str], strict: bool) -> int:
        self.check("anonymous backoffice workspace", self.request("GET", "/backoffice/workspace"), {401})

        backoffice = values.get("BACKOFFICE_TOKEN")
        viewer = values.get("VIEWER_TOKEN")
        seller = values.get("SELLER_TOKEN")
        finance = values.get("FINANCE_TOKEN")
        customer = values.get("CUSTOMER_TOKEN")
        other_customer = values.get("OTHER_CUSTOMER_TOKEN")

        if backoffice:
            self.check(
                "backoffice token on seller surface",
                self.request("GET", "/seller/workspace", token=backoffice),
                {401},
            )
            self.check(
                "backoffice token on finance surface",
                self.request("GET", "/finance/workspace", token=backoffice),
                {401},
            )
        else:
            self.skip("surface isolation", "PENTEST_BACKOFFICE_TOKEN is missing")

        if viewer:
            self.check(
                "viewer privilege escalation",
                self.request(
                    "POST",
                    "/backoffice/commands",
                    token=viewer,
                    body={
                        "action": "store.toggle",
                        "target": values.get("STORE_ID", "unknown-store"),
                        "idempotency_key": "a01-penetration-viewer",
                    },
                ),
                {401, 403},
            )
            self.check(
                "viewer finance workspace",
                self.request("GET", "/finance/workspace", token=viewer),
                {401, 403},
            )
        else:
            self.skip("viewer privilege escalation", "PENTEST_VIEWER_TOKEN is missing")

        if finance:
            self.check(
                "finance token on seller surface",
                self.request("GET", "/seller/workspace", token=finance),
                {401},
            )
        else:
            self.skip("finance surface isolation", "PENTEST_FINANCE_TOKEN is missing")

        foreign_store = values.get("FOREIGN_STORE_ID")
        offer_id = values.get("FOREIGN_OFFER_ID")
        if seller and foreign_store:
            self.check(
                "seller cross-store offer read",
                self.request("GET", f"/seller/stores/{foreign_store}/offers", token=seller),
                {403, 404},
                ("unit_price", "stock", "product_id"),
            )
            if offer_id:
                self.check(
                    "seller cross-store stock write",
                    self.request(
                        "PUT",
                        f"/seller/stores/{foreign_store}/offers/{offer_id}/stock",
                        token=seller,
                        body={"stock": 1, "version": 1},
                    ),
                    {403, 404},
                )
        else:
            self.skip("seller cross-store access", "PENTEST_SELLER_TOKEN or PENTEST_FOREIGN_STORE_ID is missing")

        foreign_order = values.get("FOREIGN_ORDER_ID")
        if customer and foreign_order:
            self.check(
                "customer foreign order read",
                self.request("GET", f"/storefront/account/orders/{foreign_order}", token=customer),
                {403, 404},
                ("customer", "phone", "address", "payment"),
            )
        else:
            self.skip("customer foreign order access", "PENTEST_CUSTOMER_TOKEN or PENTEST_FOREIGN_ORDER_ID is missing")

        receipt_id = values.get("FOREIGN_RECEIPT_ID")
        if other_customer and receipt_id:
            self.check(
                "customer foreign receipt read",
                self.request("GET", f"/storefront/wallet/receipts/{receipt_id}", token=other_customer),
                {403, 404},
            )
        else:
            self.skip("customer foreign receipt access", "PENTEST_OTHER_CUSTOMER_TOKEN or PENTEST_FOREIGN_RECEIPT_ID is missing")

        cookie = values.get("SESSION_COOKIE")
        if cookie:
            self.check(
                "cookie-only profile mutation",
                self.request(
                    "PATCH",
                    "/backoffice/account/profile",
                    cookie=cookie,
                    body={"name": "A01 penetration test"},
                ),
                {401, 403},
            )
        else:
            self.skip("cookie-only mutation", "PENTEST_SESSION_COOKIE is missing")

        if self.failures:
            print("FAIL")
            for failure in self.failures:
                print(f"- {failure}")
            return 1
        print(f"PASS ({self.executed} checks executed)")
        if self.skips:
            print("SKIPPED")
            for skipped in self.skips:
                print(f"- {skipped}")
            if strict:
                return 2
        return 0


def load_values() -> dict[str, str]:
    names = (
        "BACKOFFICE_TOKEN",
        "VIEWER_TOKEN",
        "SELLER_TOKEN",
        "FINANCE_TOKEN",
        "CUSTOMER_TOKEN",
        "OTHER_CUSTOMER_TOKEN",
        "FOREIGN_STORE_ID",
        "FOREIGN_OFFER_ID",
        "FOREIGN_ORDER_ID",
        "FOREIGN_RECEIPT_ID",
        "SESSION_COOKIE",
        "STORE_ID",
    )
    values = {}
    for name in names:
        value = os.environ.get(f"PENTEST_{name}") or os.environ.get(name)
        if value:
            values[name] = value
    return values


def main() -> int:
    parser = argparse.ArgumentParser(description="Run black-box OWASP A01 access-control checks")
    parser.add_argument("--base-url", default=os.environ.get("PENTEST_BASE_URL", ""))
    parser.add_argument("--timeout", type=float, default=10.0)
    parser.add_argument("--strict", action="store_true", help="fail when a credential/resource-specific check is skipped")
    args = parser.parse_args()
    if not args.base_url:
        parser.error("set --base-url or PENTEST_BASE_URL")
    try:
        return PenetrationTest(args.base_url, args.timeout).run(load_values(), args.strict)
    except RuntimeError as error:
        print(f"ERROR: {error}", file=sys.stderr)
        return 3


if __name__ == "__main__":
    raise SystemExit(main())
