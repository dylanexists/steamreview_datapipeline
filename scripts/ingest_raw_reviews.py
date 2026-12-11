"""Incrementally collect new and edited Steam reviews for Shift At Midnight."""

from __future__ import annotations

import hashlib
import argparse
import json
import os
import sys
import time
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Any

import requests
from dotenv import load_dotenv
from supabase import Client, create_client


APP_ID = 3722330  # Shift At Midnight
REVIEWS_URL = "https://api.steampowered.com/IUserReviewsService/GetAppReviews/v1/"
PAGE_SIZE = 100
OVERLAP = timedelta(days=2)
MAX_RETRIES = 6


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


def parse_timestamp(value: Any) -> datetime | None:
    if value is None:
        return None
    try:
        timestamp = int(value)
        if timestamp <= 0:
            return None
        return datetime.fromtimestamp(timestamp, tz=timezone.utc)
    except (TypeError, ValueError, OverflowError, OSError):
        return None


def timestamp_for_review(review: dict[str, Any], field: str) -> datetime | None:
    return parse_timestamp(review.get(field))


def max_timestamp(current: datetime | None, candidate: datetime | None) -> datetime | None:
    if candidate is None:
        return current
    if current is None or candidate > current:
        return candidate
    return current


def format_timestamp(value: datetime | None) -> str | None:
    return value.astimezone(timezone.utc).isoformat() if value else None


def timestamp_to_unix(value: datetime) -> int:
    return int(value.timestamp())


def load_state(client: Client) -> dict[str, Any] | None:
    response = (
        client.table("steam_review_pipeline_state")
        .select("app_id,last_created_at,last_updated_at")
        .eq("app_id", APP_ID)
        .limit(1)
        .execute()
    )
    if response.data:
        return response.data[0]

    # Bootstrap gracefully if a clean historical table exists but its state row
    # has not yet been created (for example, after adding another Steam app).
    created = (
        client.table("steam_reviews")
        .select("created_at")
        .eq("app_id", APP_ID)
        .order("created_at", desc=True)
        .limit(1)
        .execute()
    ).data
    updated = (
        client.table("steam_reviews")
        .select("updated_at,created_at")
        .eq("app_id", APP_ID)
        .order("updated_at", desc=True)
        .limit(1)
        .execute()
    ).data
    state = {
        "app_id": APP_ID,
        "last_created_at": created[0].get("created_at") if created else None,
        "last_updated_at": (
            (updated[0].get("updated_at") or updated[0].get("created_at")) if updated else None
        ),
    }
    client.table("steam_review_pipeline_state").upsert(state, on_conflict="app_id").execute()
    return state


def fetch_page(
    session: requests.Session,
    *,
    filter_type: int,
    cursor: str,
    date_range_start: int | None = None,
    date_range_end: int | None = None,
) -> dict[str, Any]:
    query: dict[str, Any] = {
        "appid": APP_ID,
        "filter": filter_type,
        "languages": ["all"],
        "purchase_type": 1,  # All purchases, including non-Steam purchases.
        "num_per_page": PAGE_SIZE,
        "cursor": cursor,
    }
    if date_range_start is not None and date_range_end is not None:
        query["date_range_start"] = date_range_start
        query["date_range_end"] = date_range_end

    params = {"input_json": json.dumps(query, separators=(",", ":")), "format": "json"}
    for attempt in range(MAX_RETRIES):
        try:
            response = session.get(REVIEWS_URL, params=params, timeout=45)
            if response.status_code == 429 or response.status_code >= 500:
                if attempt == MAX_RETRIES - 1:
                    response.raise_for_status()
                retry_after = response.headers.get("Retry-After")
                delay = (
                    float(retry_after)
                    if retry_after and retry_after.isdigit()
                    else min(2**attempt, 60)
                )
                time.sleep(delay)
                continue
            response.raise_for_status()
            return response.json()
        except requests.HTTPError as error:
            status_code = error.response.status_code if error.response is not None else 0
            if status_code and status_code < 500 and status_code != 429:
                raise
            if attempt == MAX_RETRIES - 1:
                raise
            time.sleep(min(2**attempt, 60))
        except requests.RequestException:
            if attempt == MAX_RETRIES - 1:
                raise
            time.sleep(min(2**attempt, 60))

    raise RuntimeError("Steam review request retries exhausted")


def archive_batch(client: Client, reviews: list[dict[str, Any]], run_id: str) -> None:
    unique: dict[tuple[str, str], dict[str, Any]] = {}
    for review in reviews:
        recommendation_id = str(review.get("recommendationid", ""))
        if not recommendation_id:
            continue
        raw = json.dumps(review, ensure_ascii=False, sort_keys=True, separators=(",", ":"))
        payload_hash = hashlib.sha256(raw.encode("utf-8")).hexdigest()
        unique[(recommendation_id, payload_hash)] = {
            "app_id": APP_ID,
            "recommendation_id": recommendation_id,
            "payload_sha256": payload_hash,
            "payload": review,
            "first_collection_run_id": run_id,
        }

    if not unique:
        return

    client.table("steam_review_raw_snapshots").upsert(
        list(unique.values()),
        on_conflict="app_id,recommendation_id,payload_sha256",
        ignore_duplicates=True,
    ).execute()

    # Mark all versions of each returned review as observed by this run. This
    # lets conversion process only reviews touched by the current collection,
    # including identical payloads that were deduplicated by the upsert.
    review_ids = list({review_id for review_id, _ in unique})
    for start in range(0, len(review_ids), 100):
        batch_ids = review_ids[start : start + 100]
        (
            client.table("steam_review_raw_snapshots")
            .update(
                {
                    "last_seen_run_id": run_id,
                    "last_seen_at": datetime.now(timezone.utc).isoformat(),
                }
            )
            .eq("app_id", APP_ID)
            .in_("recommendation_id", batch_ids)
            .execute()
        )


def scan_recent(
    session: requests.Session,
    client: Client,
    run_id: str,
    last_created_at: datetime | None,
    last_updated_at: datetime | None,
    full_reconcile: bool = False,
) -> dict[str, Any]:
    created_cutoff = last_created_at - OVERLAP if last_created_at and not full_reconcile else None
    end_time = datetime.now(timezone.utc)
    cursor = "*"
    seen_cursors: set[str] = set()
    pages = 0
    received = 0
    max_created = last_created_at
    max_updated = last_updated_at

    while cursor and cursor not in seen_cursors:
        seen_cursors.add(cursor)
        result = fetch_page(
            session,
            filter_type=1,  # Most recently created.
            cursor=cursor,
            date_range_start=timestamp_to_unix(created_cutoff) if created_cutoff else None,
            date_range_end=timestamp_to_unix(end_time) if created_cutoff else None,
        )
        response = result.get("response", {})
        reviews = response.get("reviews", [])
        pages += 1
        received += len(reviews)
        archive_batch(client, reviews, run_id)
        if pages % 10 == 0:
            print(f"Recent scan: {received} review records across {pages} pages.")

        for review in reviews:
            max_created = max_timestamp(max_created, timestamp_for_review(review, "timestamp_created"))
            max_updated = max_timestamp(max_updated, timestamp_for_review(review, "timestamp_updated"))

        next_cursor = response.get("cursor")
        if not reviews or not next_cursor or next_cursor == cursor:
            break
        cursor = next_cursor
        time.sleep(1)

    return {"pages": pages, "received": received, "max_created": max_created, "max_updated": max_updated}


def scan_updated(
    session: requests.Session,
    client: Client,
    run_id: str,
    updated_cutoff: datetime | None,
    max_created: datetime | None,
    max_updated: datetime | None,
) -> dict[str, Any]:
    cursor = "*"
    seen_cursors: set[str] = set()
    pages = 0
    received = 0

    while cursor and cursor not in seen_cursors:
        seen_cursors.add(cursor)
        result = fetch_page(session, filter_type=2, cursor=cursor)  # Most recently updated.
        response = result.get("response", {})
        reviews = response.get("reviews", [])
        pages += 1

        eligible: list[dict[str, Any]] = []
        update_times: list[datetime] = []
        for review in reviews:
            updated_at = timestamp_for_review(review, "timestamp_updated")
            review_created_at = timestamp_for_review(review, "timestamp_created")
            effective_updated_at = updated_at or review_created_at
            if effective_updated_at:
                update_times.append(effective_updated_at)
            if updated_cutoff is None or (effective_updated_at and effective_updated_at >= updated_cutoff):
                eligible.append(review)
                max_created = max_timestamp(max_created, review_created_at)
                max_updated = max_timestamp(max_updated, effective_updated_at)

        received += len(eligible)
        archive_batch(client, eligible, run_id)
        if pages % 10 == 0:
            print(f"Updated scan: {received} review records across {pages} pages.")

        # Steam's Updated sort is descending by update time. Process the
        # overlapping boundary page, then stop once it reaches older results.
        older_than_cutoff = bool(
            updated_cutoff and update_times and min(update_times) < updated_cutoff
        )
        next_cursor = response.get("cursor")
        if not reviews or older_than_cutoff or not next_cursor or next_cursor == cursor:
            break
        cursor = next_cursor
        time.sleep(1)

    return {"pages": pages, "received": received, "max_created": max_created, "max_updated": max_updated}


def run(full_reconcile: bool = False) -> None:
    client = get_client()
    state = load_state(client) or {}
    last_created_at = parse_state_timestamp(state.get("last_created_at"))
    last_updated_at = parse_state_timestamp(state.get("last_updated_at"))

    run_response = client.table("steam_review_collection_runs").insert({"app_id": APP_ID}).execute()
    run_id = run_response.data[0]["id"]
    session = requests.Session()
    session.headers.update({"User-Agent": "steamreview-datapipeline/0.2 (educational project)"})
    recent_stats: dict[str, Any] = {"pages": 0, "received": 0, "max_created": last_created_at, "max_updated": last_updated_at}
    updated_stats: dict[str, Any] = {"pages": 0, "received": 0, "max_created": last_created_at, "max_updated": last_updated_at}

    try:
        recent_stats = scan_recent(
            session,
            client,
            run_id,
            last_created_at=last_created_at,
            last_updated_at=last_updated_at,
            full_reconcile=full_reconcile,
        )
        max_created = max_timestamp(last_created_at, recent_stats["max_created"])
        max_updated = max_timestamp(last_updated_at, recent_stats["max_updated"])

        # On the first full backfill, Recent has already read the complete
        # history, so Updated only needs to recheck the overlap at its boundary.
        update_anchor = last_updated_at or max_updated
        updated_cutoff = update_anchor - OVERLAP if update_anchor else None
        updated_stats = scan_updated(
            session,
            client,
            run_id,
            updated_cutoff=updated_cutoff,
            max_created=max_created,
            max_updated=max_updated,
        )
        max_created = max_timestamp(max_created, updated_stats["max_created"])
        max_updated = max_timestamp(max_updated, updated_stats["max_updated"])

        # Conversion is scoped to this run's observed reviews. Advance the
        # Steam watermarks once collection and conversion succeed; tagging
        # failures remain in the global triage queue and must not replay Steam.
        from scripts.convert_raw_reviews import convert_for_run

        converted = convert_for_run(client, run_id=run_id)
        checkpoint_at = datetime.now(timezone.utc).isoformat()
        client.table("steam_review_pipeline_state").update(
            {
                "last_created_at": format_timestamp(max_created),
                "last_updated_at": format_timestamp(max_updated),
                "state_updated_at": checkpoint_at,
            },
        ).eq("app_id", APP_ID).execute()
        from scripts.tag_untriaged_reviews import tag_untriaged_reviews

        tagged = tag_untriaged_reviews(client, run_id=run_id)
        completed_at = datetime.now(timezone.utc).isoformat()
        client.table("steam_review_pipeline_state").update(
            {
                "last_successful_run_id": run_id,
                "last_successful_run_at": completed_at,
                "state_updated_at": completed_at,
            }
        ).eq("app_id", APP_ID).execute()
        client.table("steam_review_collection_runs").update(
            {
                "completed_at": completed_at,
                "status": "completed",
                "pages_fetched": recent_stats["pages"] + updated_stats["pages"],
                "reviews_received": recent_stats["received"] + updated_stats["received"],
                "recent_pages_fetched": recent_stats["pages"],
                "updated_pages_fetched": updated_stats["pages"],
                "recent_reviews_received": recent_stats["received"],
                "updated_reviews_received": updated_stats["received"],
            }
        ).eq("id", run_id).execute()
        print(
            f"{'Full reconciliation' if full_reconcile else 'Daily sync'} complete: "
            f"recent={recent_stats['received']} updated={updated_stats['received']} "
            f"converted={converted} tagged={tagged} run_id={run_id}"
        )
    except Exception as error:
        client.table("steam_review_collection_runs").update(
            {
                "completed_at": datetime.now(timezone.utc).isoformat(),
                "status": "failed",
                "pages_fetched": recent_stats["pages"] + updated_stats["pages"],
                "reviews_received": recent_stats["received"] + updated_stats["received"],
                "recent_pages_fetched": recent_stats["pages"],
                "updated_pages_fetched": updated_stats["pages"],
                "recent_reviews_received": recent_stats["received"],
                "updated_reviews_received": updated_stats["received"],
                "error_message": str(error)[:2000],
            }
        ).eq("id", run_id).execute()
        raise
    finally:
        session.close()


def parse_state_timestamp(value: Any) -> datetime | None:
    if value is None:
        return None
    try:
        parsed = datetime.fromisoformat(str(value).replace("Z", "+00:00"))
        return parsed.replace(tzinfo=timezone.utc) if parsed.tzinfo is None else parsed.astimezone(timezone.utc)
    except (TypeError, ValueError):
        return None


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--full-reconcile",
        action="store_true",
        help="Re-read the full Recent listing to refresh mutable public fields",
    )
    arguments = parser.parse_args()
    try:
        run(full_reconcile=arguments.full_reconcile)
    except Exception as exc:
        print(f"Incremental review pipeline failed: {exc}", file=sys.stderr)
        sys.exit(1)
