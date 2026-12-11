"""Convert raw Steam review snapshots into a latest-version analysis table."""

from __future__ import annotations

import json
import os
import sys
import argparse
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from dotenv import load_dotenv
from supabase import Client, create_client


APP_ID = 3722330  # Shift At Midnight
READ_PAGE_SIZE = 1000
UPSERT_BATCH_SIZE = 500


def get_client() -> Client:
    load_dotenv()
    supabase_url = os.getenv("SUPABASE_URL")
    supabase_secret = os.getenv("SUPABASE_SECRET_KEY")

    public_config_path = Path("config.public.json")
    secret_config_path = Path("config.secret.json")
    if not supabase_url and public_config_path.exists():
        with public_config_path.open(encoding="utf-8") as config_file:
            supabase_url = json.load(config_file).get("SUPABASE_URL")
    if not supabase_secret and secret_config_path.exists():
        with secret_config_path.open(encoding="utf-8") as config_file:
            secret_config = json.load(config_file)
            supabase_secret = (
                secret_config.get("SUPABASE_SECRET_KEY")
                or secret_config.get("SUPABASE_SERVICE_KEY")
            )

    if not supabase_url or not supabase_secret:
        raise RuntimeError(
            "Provide SUPABASE_URL and SUPABASE_SECRET_KEY in .env, or configure "
            "SUPABASE_URL in config.public.json and SUPABASE_SECRET_KEY in config.secret.json"
        )
    return create_client(supabase_url, supabase_secret)


def to_int(value: Any) -> int | None:
    if value is None:
        return None
    try:
        return int(value)
    except (TypeError, ValueError):
        return None


def to_utc_timestamp(value: Any) -> str | None:
    timestamp = to_int(value)
    if timestamp is None or timestamp <= 0:
        return None
    try:
        return datetime.fromtimestamp(timestamp, tz=timezone.utc).isoformat()
    except (OverflowError, OSError, ValueError):
        return None


def observed_at_key(snapshot: dict[str, Any]) -> tuple[datetime, str]:
    value = snapshot.get("first_seen_at")
    if value:
        try:
            parsed = datetime.fromisoformat(value.replace("Z", "+00:00"))
            if parsed.tzinfo is None:
                parsed = parsed.replace(tzinfo=timezone.utc)
            return parsed.astimezone(timezone.utc), str(snapshot.get("payload_sha256", ""))
        except (TypeError, ValueError):
            pass
    return datetime.min.replace(tzinfo=timezone.utc), str(snapshot.get("payload_sha256", ""))


def clean_row(snapshot: dict[str, Any]) -> dict[str, Any] | None:
    payload = snapshot.get("payload") or {}
    review_id = str(payload.get("recommendationid") or snapshot.get("recommendation_id") or "")
    if not review_id:
        return None

    author = payload.get("author") if isinstance(payload.get("author"), dict) else {}
    return {
        "app_id": snapshot["app_id"],
        "recommendation_id": review_id,
        "source_payload_sha256": snapshot["payload_sha256"],
        "source_first_seen_at": snapshot["first_seen_at"],
        "language": payload.get("language"),
        "review_text": payload.get("review"),
        "voted_up": payload.get("voted_up"),
        "created_at": to_utc_timestamp(payload.get("timestamp_created")),
        "updated_at": to_utc_timestamp(payload.get("timestamp_updated")),
        "playtime_at_review_minutes": to_int(author.get("playtime_at_review")),
        "playtime_forever_minutes": to_int(author.get("playtime_forever")),
        "playtime_last_two_weeks_minutes": to_int(author.get("playtime_last_two_weeks")),
        "deck_playtime_at_review_minutes": to_int(author.get("deck_playtime_at_review")),
        "author_num_reviews": to_int(author.get("num_reviews")),
        "votes_up": to_int(payload.get("votes_up")),
        "votes_funny": to_int(payload.get("votes_funny")),
        "weighted_vote_score": payload.get("weighted_vote_score"),
        "comment_count": to_int(payload.get("comment_count")),
        "steam_purchase": payload.get("steam_purchase"),
        "received_for_free": payload.get("received_for_free"),
        "written_during_early_access": payload.get("written_during_early_access"),
        "developer_response": payload.get("developer_response"),
        "developer_responded_at": to_utc_timestamp(payload.get("timestamp_dev_responded")),
        "primarily_steam_deck": payload.get("primarily_steam_deck"),
        "refunded": payload.get("refunded"),
        "hardware": payload.get("hardware"),
        "converted_at": datetime.now(timezone.utc).isoformat(),
    }


def load_latest_snapshots(
    client: Client,
    run_id: str | None = None,
) -> dict[str, dict[str, Any]]:
    latest: dict[str, dict[str, Any]] = {}
    offset = 0
    raw_rows_seen = 0

    while True:
        query = (
            client.table("steam_review_raw_snapshots")
            .select("app_id,recommendation_id,payload_sha256,payload,first_seen_at")
            .eq("app_id", APP_ID)
            .order("recommendation_id")
        )
        if run_id:
            query = query.eq("last_seen_run_id", run_id)
        response = query.range(offset, offset + READ_PAGE_SIZE - 1).execute()
        rows = response.data or []
        raw_rows_seen += len(rows)
        for row in rows:
            review_id = str(row.get("recommendation_id") or "")
            if not review_id:
                continue
            previous = latest.get(review_id)
            if previous is None or observed_at_key(row) > observed_at_key(previous):
                latest[review_id] = row

        print(f"Read {raw_rows_seen} raw snapshots; selected {len(latest)} review IDs.")
        if len(rows) < READ_PAGE_SIZE:
            break
        offset += len(rows)

    return latest


def upsert_clean_rows(client: Client, rows: list[dict[str, Any]]) -> None:
    for start in range(0, len(rows), UPSERT_BATCH_SIZE):
        batch = rows[start : start + UPSERT_BATCH_SIZE]
        client.table("steam_reviews").upsert(
            batch,
            on_conflict="app_id,recommendation_id",
        ).execute()
        print(f"Upserted {min(start + len(batch), len(rows))} of {len(rows)} clean reviews.")


def convert_for_run(client: Client, run_id: str) -> int:
    latest = load_latest_snapshots(client, run_id=run_id)
    rows = [cleaned for snapshot in latest.values() if (cleaned := clean_row(snapshot))]
    upsert_clean_rows(client, rows)
    return len(rows)


def run(run_id: str | None = None) -> None:
    client = get_client()
    if run_id:
        converted = convert_for_run(client, run_id)
        print(f"Converted {converted} latest review rows for collection run {run_id}.")
        return

    latest = load_latest_snapshots(client)
    rows = [cleaned for snapshot in latest.values() if (cleaned := clean_row(snapshot))]
    upsert_clean_rows(client, rows)
    print(f"Full conversion complete: {len(rows)} latest review rows for App ID {APP_ID}.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run-id", help="Convert only raw snapshots last seen in this collection run")
    arguments = parser.parse_args()
    try:
        run(run_id=arguments.run_id)
    except Exception as exc:
        print(f"Conversion failed: {exc}", file=sys.stderr)
        sys.exit(1)
