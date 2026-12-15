#!/usr/bin/env python3
"""Device load harness for GEO Sentinel ingest (local / CI only).

Does not store or print real coordinates. Use against a local ingest-gateway.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.request


def main() -> int:
    parser = argparse.ArgumentParser(description="GEO Sentinel device load harness")
    parser.add_argument(
        "--url",
        default=os.environ.get("INGEST_URL", "http://localhost:8081/ingest/v1/ping"),
        help="Ingest endpoint",
    )
    parser.add_argument("--device-id", default="dev-load-1")
    parser.add_argument("--rate", type=float, default=1.0, help="Requests per second")
    parser.add_argument("--count", type=int, default=5, help="Number of pings (0 = forever)")
    parser.add_argument("--help-only", action="store_true", help=argparse.SUPPRESS)
    args = parser.parse_args()

    if args.help_only:
        parser.print_help()
        return 0

    delay = 1.0 / args.rate if args.rate > 0 else 1.0
    sent = 0
    while args.count == 0 or sent < args.count:
        payload = {
            "device_id": args.device_id,
            "seq": sent,
            # Redacted placeholder — never send real lat/lon from this harness by default.
            "location": {"redacted": True},
            "ts": int(time.time()),
        }
        body = json.dumps(payload).encode("utf-8")
        req = urllib.request.Request(
            args.url,
            data=body,
            headers={"Content-Type": "application/json", "User-Agent": "geo-load-harness/0.1"},
            method="POST",
        )
        try:
            with urllib.request.urlopen(req, timeout=5) as resp:
                status = resp.status
        except urllib.error.HTTPError as e:
            status = e.code
        except urllib.error.URLError as e:
            print(f"ping {sent}: error {e.reason}", file=sys.stderr)
            status = 0
        print(f"ping {sent}: status={status} device={args.device_id}")
        sent += 1
        if args.count == 0 or sent < args.count:
            time.sleep(delay)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
