#!/usr/bin/env python3
"""Bootstrap synthetic OTP sessions and run the independent A01 checks."""

from __future__ import annotations

import json
import os
import subprocess
import sys
from urllib.request import Request, urlopen


def post(base_url: str, path: str, body: dict[str, str]) -> tuple[dict, str]:
    request = Request(
        base_url.rstrip("/") + path,
        data=json.dumps(body).encode("utf-8"),
        headers={"Content-Type": "application/json", "Accept": "application/json"},
        method="POST",
    )
    with urlopen(request, timeout=10) as response:
        payload = json.loads(response.read().decode("utf-8"))
        cookie = response.headers.get("Set-Cookie", "").split(";", 1)[0]
        return payload, cookie


def login(base_url: str, surface: str, phone: str) -> tuple[str, str]:
    challenge, _ = post(base_url, f"/{surface}/auth/request-otp", {"phone": phone})
    if not challenge.get("request_id") or not challenge.get("test_code"):
        raise RuntimeError(f"synthetic OTP was not exposed for {surface}/{phone}")
    session, cookie = post(
        base_url,
        f"/{surface}/auth/verify-otp",
        {"request_id": challenge["request_id"], "code": challenge["test_code"]},
    )
    token = session.get("token")
    if not token:
        raise RuntimeError(f"session token missing for {surface}/{phone}")
    return token, cookie


def main() -> int:
    if len(sys.argv) != 2:
        print("usage: a01_local_fixture_gate.py BASE_URL", file=sys.stderr)
        return 2
    base_url = sys.argv[1]
    backoffice_token, backoffice_cookie = login(base_url, "backoffice", "09000000001")
    sessions = {
        "PENTEST_BACKOFFICE_TOKEN": backoffice_token,
        "PENTEST_VIEWER_TOKEN": login(base_url, "backoffice", "09000000005")[0],
        "PENTEST_SELLER_TOKEN": login(base_url, "seller", "09120000002")[0],
        "PENTEST_FINANCE_TOKEN": login(base_url, "finance", "09000000004")[0],
        "PENTEST_CUSTOMER_TOKEN": login(base_url, "storefront", "09000000001")[0],
        "PENTEST_OTHER_CUSTOMER_TOKEN": login(base_url, "storefront", "09000000005")[0],
    }
    sessions.update(
        {
            "PENTEST_SESSION_COOKIE": backoffice_cookie,
            "PENTEST_BASE_URL": base_url,
            "PENTEST_STORE_ID": "s1",
            "PENTEST_FOREIGN_STORE_ID": "s2",
            "PENTEST_FOREIGN_OFFER_ID": "of2",
            "PENTEST_FOREIGN_ORDER_ID": "ORD-1042",
            "PENTEST_FOREIGN_RECEIPT_ID": "receipt-fixture",
        }
    )
    environment = os.environ.copy()
    environment.update(sessions)
    script = os.path.join(os.path.dirname(__file__), "a01_access_control_penetration.py")
    return subprocess.call([sys.executable, script, "--base-url", base_url, "--strict"], env=environment)


if __name__ == "__main__":
    raise SystemExit(main())
