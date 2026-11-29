"""Run SQL integration scenarios against an explicitly selected test database.

Uses stdlib plus the PostgreSQL psql executable.
"""
import argparse
import os
from pathlib import Path
import subprocess
from urllib.parse import unquote, urlsplit


def main():
    root = Path(__file__).resolve().parents[3]
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--database", required=True, help="Isolated database after migration 020")
    parser.add_argument("--env", type=Path, default=root / "cloud-app/.env")
    parser.add_argument("--psql", default="C:/Program Files/PostgreSQL/18/bin/psql.exe")
    args = parser.parse_args()
    line = next(x for x in args.env.read_text(encoding="utf-8-sig").splitlines() if x.startswith("DATABASE_URL="))
    url = urlsplit(line.split("=", 1)[1].strip().strip("\"'"))
    if args.database == url.path.lstrip("/"):
        parser.error("Select a separate test database, not the configured application database")
    env = os.environ.copy()
    env["PGPASSWORD"] = unquote(url.password or "")
    scenario = Path(__file__).with_name("020_remove_master_history.sql")
    result = subprocess.run(
        [args.psql, "-X", "-w", "-h", url.hostname, "-p", str(url.port or 5432),
         "-U", unquote(url.username or "postgres"), "-d", args.database, "-v", "ON_ERROR_STOP=1", "-f", str(scenario)],
        capture_output=True, text=True, env=env,
    )
    if result.returncode:
        raise SystemExit("SQL verification failed:\n" + result.stderr[-3000:])
    print("PASS: master versions, session revocation, gantangan and ownership history.")


if __name__ == "__main__":
    main()
