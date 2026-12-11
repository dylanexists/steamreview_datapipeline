"""Sweep eligible English reviews that do not yet have a triage row."""

from __future__ import annotations

import argparse
import csv
import hashlib
import sys
from pathlib import Path
from typing import Any

from supabase import Client

from scripts import import_review_tags, tag_reviews
from scripts.ingest_raw_reviews import APP_ID


TAGGING_DIR = Path("data/tagging/automatic")
READ_PAGE_SIZE = 500
IN_CLAUSE_SIZE = 200
TAG_BATCH_SIZE = 100


def fetch_review_page(client: Client, after_review_id: str | None) -> list[dict[str, Any]]:
    """Read the next stable page from the eligible English review queue."""
    query = (
        client.table("steam_reviews")
        .select("app_id,recommendation_id,language,voted_up,created_at,review_text")
        .eq("app_id", APP_ID)
        .eq("language", "english")
        .not_.is_("review_text", "null")
        .not_.is_("voted_up", "null")
        .order("recommendation_id")
        .limit(READ_PAGE_SIZE)
    )
    if after_review_id is not None:
        query = query.gt("recommendation_id", after_review_id)
    response = query.execute()
    return response.data or []


def fetch_existing_triage_ids(client: Client, review_ids: list[str]) -> set[str]:
    triaged: set[str] = set()
    for start in range(0, len(review_ids), IN_CLAUSE_SIZE):
        chunk = review_ids[start : start + IN_CLAUSE_SIZE]
        response = (
            client.table("steam_review_triage")
            .select("recommendation_id")
            .eq("app_id", APP_ID)
            .in_("recommendation_id", chunk)
            .execute()
        )
        triaged.update(
            str(row["recommendation_id"])
            for row in (response.data or [])
            if row.get("recommendation_id")
        )
    return triaged


def write_input_csv(path: Path, reviews: list[dict[str, Any]]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", encoding="utf-8-sig", newline="") as output_file:
        writer = csv.DictWriter(output_file, fieldnames=tag_reviews.SAMPLE_FIELDS)
        writer.writeheader()
        for review in reviews:
            writer.writerow(
                {
                    **{field: review.get(field, "") for field in tag_reviews.SAMPLE_FIELDS[:6]},
                    "manual_reviewed": "no",
                    "manual_relevance": "",
                    "manual_tag_keys": "",
                    "manual_aspect_sentiments": "",
                    "manual_evidence": "",
                    "manual_notes": "",
                }
            )


def prediction_status_count(path: Path, status: str) -> int:
    with path.open("r", encoding="utf-8-sig", newline="") as input_file:
        return sum(row.get("prediction_status") == status for row in csv.DictReader(input_file))


def process_batch(
    client: Client,
    run_id: str,
    batch_number: int,
    reviews: list[dict[str, Any]],
) -> tuple[int, int, int]:
    review_ids = [str(review["recommendation_id"]) for review in reviews]
    batch_hash = hashlib.sha256(",".join(review_ids).encode("utf-8")).hexdigest()[:12]
    prefix = f"{run_id}_batch_{batch_number:05d}_{batch_hash}"
    input_path = TAGGING_DIR / f"{prefix}_input.csv"
    predictions_path = TAGGING_DIR / f"{prefix}_predictions.csv"
    write_input_csv(input_path, reviews)

    model = tag_reviews.os.getenv("OPENAI_MODEL", tag_reviews.DEFAULT_MODEL)
    tag_reviews.predict(
        argparse.Namespace(
            input=str(input_path),
            output=str(predictions_path),
            model=model,
            resume=True,
            limit=None,
        )
    )

    completed_count = prediction_status_count(predictions_path, "completed")
    error_count = prediction_status_count(predictions_path, "error")
    skipped_count = prediction_status_count(predictions_path, "skipped")
    if completed_count:
        import_review_tags.run_import(
            argparse.Namespace(input=str(predictions_path), dry_run=False)
        )
    return completed_count, error_count, skipped_count


def tag_untriaged_reviews(client: Client, run_id: str) -> int:
    """Tag the global untriaged English queue in batches.

    The review table is paginated by its stable recommendation ID. Importing
    results changes only the triage table, so it cannot shift the remaining
    source pages. Failed and skipped rows remain untriaged for a later run.
    """
    scanned_count = 0
    pending_count = 0
    completed_total = 0
    error_total = 0
    skipped_total = 0
    batch_number = 0
    after_review_id: str | None = None

    while True:
        page = fetch_review_page(client, after_review_id)
        if not page:
            break
        scanned_count += len(page)
        after_review_id = str(page[-1]["recommendation_id"])

        eligible = [
            review
            for review in page
            if review.get("recommendation_id")
            and str(review.get("review_text") or "").strip()
        ]
        triaged_ids = fetch_existing_triage_ids(
            client,
            [str(review["recommendation_id"]) for review in eligible],
        )
        pending = [
            review
            for review in eligible
            if str(review["recommendation_id"]) not in triaged_ids
        ]
        pending_count += len(pending)

        for start in range(0, len(pending), TAG_BATCH_SIZE):
            batch_number += 1
            batch = pending[start : start + TAG_BATCH_SIZE]
            completed, errors, skipped = process_batch(
                client, run_id, batch_number, batch
            )
            completed_total += completed
            error_total += errors
            skipped_total += skipped
            print(
                f"Automatic tagging batch {batch_number}: "
                f"{len(batch)} reviews, {completed} imported, "
                f"{errors} errors, {skipped} skipped."
            )

        if len(page) < READ_PAGE_SIZE:
            break

    print(
        "Automatic tagging sweep: "
        f"scanned={scanned_count} eligible English reviews, "
        f"untriaged={pending_count}, imported={completed_total}, "
        f"errors={error_total}, skipped={skipped_total}."
    )
    if error_total or skipped_total:
        raise RuntimeError(
            f"Tagging left {error_total} errored and {skipped_total} skipped review(s) "
            "without triage; they remain eligible for a later sweep."
        )
    return completed_total


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--run-id",
        required=True,
        help="collection run UUID used to label local tagging batch files",
    )
    args = parser.parse_args()
    try:
        from scripts.ingest_raw_reviews import get_client

        tagged = tag_untriaged_reviews(get_client(), args.run_id)
    except Exception as error:
        print(f"Automatic review tagging failed: {error}", file=sys.stderr)
        return 1
    print(f"Automatic tagging sweep finished; {tagged} review(s) imported.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
