# simulators/devices

Ownership: **Agent A6 (Infra/QA)** — load harness only.

Do not modify `simulators/camara` (Agent A4).

`load_harness.py` sends synthetic, non-secret device pings to the ingest gateway for local load checks. It never logs coordinates in cleartext beyond redacted placeholders.
