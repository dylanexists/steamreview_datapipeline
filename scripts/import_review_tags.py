"""Import completed model predictions into the Supabase review-tag tables.

The importer validates the local CSV against the live Steam review rows and tag
catalog, preserves any existing human labels, and can be rerun safely for the
same prediction file. It imports completed rows only; skipped and errored rows
are left untriaged.
"""

from __future__ import annotations

import argparse
import csv
import json
import re
import sys
import time
from pathlib import Path
from typing import Any

import requests

from scripts.tag_reviews import (
    APP_ID,
    PREDICTION_FIELDS,
    load_config,
    matching_evidence_quote,
    supabase_headers,
)


DEFAULT_INPUT = "data/tagging/predictions_all_retried.csv"
READ_CHUNK_SIZE = 400
WRITE_CHUNK_SIZE = 300
VALID_RELEVANCE = {"relevant", "not_relevant", "unclear"}
VALID_SENTIMENTS = {"positive", "negative", "mixed", "neutral", "unclear"}
REVIEW_ID_RE = re.compile(r"^[0-9]+$")


class ImportFailure(RuntimeError):
    """Raised when preflight or a Supabase request fails."""


def read_predictions(path: Path) -> tuple[list[dict[str, str]], int, int]:
    with path.open("r", encoding="utf-8-sig", newline="") as input_file:
        reader = csv.DictReader(input_file)
        if not reader.fieldnames or not set(PREDICTION_FIELDS).issubset(reader.fieldnames):
            raise ImportFailure(
                "Input must be a predictions CSV produced by scripts.tag_reviews."
            )
        rows = list(reader)

    completed: list[dict[str, str]] = []
    seen: set[tuple[str, str]] = set()
    skipped = errors = 0
    for row in rows:
        app_id = row.get("app_id", "").strip()
        review_id = row.get("recommendation_id", "").strip()
        if app_id != str(APP_ID) or not REVIEW_ID_RE.fullmatch(review_id):
            raise ImportFailure(f"Invalid app or review ID in input row {review_id!r}.")
        key = (app_id, review_id)
        if key in seen:
            raise ImportFailure(f"Duplicate review ID in input: {review_id}.")
        seen.add(key)
        status = row.get("prediction_status", "")
        if status == "completed":
            completed.append(row)
        elif status == "skipped":
            skipped += 1
        elif status == "error":
            errors += 1
        else:
            raise ImportFailure(
                f"Unexpected prediction_status {status!r} for review {review_id}."
            )
    if not completed:
        raise ImportFailure("No completed rows found to import.")
    return completed, skipped, errors


def parse_confidence(value: str, review_id: str, field: str) -> float:
    try:
        confidence = float(value)
    except (TypeError, ValueError) as error:
        raise ImportFailure(f"Invalid {field} for review {review_id}.") from error
    if not 0 <= confidence <= 1:
        raise ImportFailure(f"Out-of-range {field} for review {review_id}.")
    return confidence


def validate_predictions(rows: list[dict[str, str]]) -> tuple[set[str], int]:
    used_tags: set[str] = set()
    assignment_count = 0
    for row in rows:
        review_id = row["recommendation_id"]
        review_text = row.get("review_text", "") or ""
        if not review_text.strip():
            raise ImportFailure(f"Completed row {review_id} has empty review text.")

        relevance = row.get("predicted_relevance", "")
        if relevance not in VALID_RELEVANCE:
            raise ImportFailure(f"Invalid relevance for review {review_id}.")
        parse_confidence(
            row.get("predicted_relevance_confidence", ""),
            review_id,
            "relevance confidence",
        )
        relevance_evidence = row.get("predicted_relevance_evidence", "") or ""
        if relevance_evidence and matching_evidence_quote(review_text, relevance_evidence) is None:
            raise ImportFailure(f"Relevance evidence does not match review {review_id}.")

        try:
            details = json.loads(row.get("predicted_details", ""))
        except json.JSONDecodeError as error:
            raise ImportFailure(f"Invalid predicted_details JSON for review {review_id}.") from error
        if not isinstance(details, list):
            raise ImportFailure(f"predicted_details is not a list for review {review_id}.")

        detail_keys: list[str] = []
        for item in details:
            if not isinstance(item, dict):
                raise ImportFailure(f"Invalid tag detail for review {review_id}.")
            tag_key = item.get("tag_key")
            sentiment = item.get("aspect_sentiment")
            evidence = item.get("evidence_text")
            if not isinstance(tag_key, str) or not tag_key:
                raise ImportFailure(f"Missing tag key for review {review_id}.")
            if sentiment not in VALID_SENTIMENTS:
                raise ImportFailure(f"Invalid sentiment for {tag_key} on review {review_id}.")
            if not isinstance(evidence, str) or matching_evidence_quote(review_text, evidence) is None:
                raise ImportFailure(f"Tag evidence does not match {tag_key} on review {review_id}.")
            parse_confidence(item.get("confidence"), review_id, f"{tag_key} confidence")
            if item.get("evidence_matches_review") is not True:
                raise ImportFailure(f"Unverified evidence for {tag_key} on review {review_id}.")
            detail_keys.append(tag_key)
            used_tags.add(tag_key)
            assignment_count += 1

        if len(detail_keys) != len(set(detail_keys)):
            raise ImportFailure(f"Duplicate tag keys for review {review_id}.")
        if row.get("predicted_tag_keys", "") != ";".join(sorted(detail_keys)):
            raise ImportFailure(f"Tag-key summary mismatch for review {review_id}.")
    return used_tags, assignment_count


def get_json(
    session: requests.Session,
    url: str,
    headers: dict[str, str],
    params: dict[str, str],
) -> list[dict[str, Any]]:
    response = session.get(url, headers=headers, params=params, timeout=60)
    if not response.ok:
        raise ImportFailure(f"Supabase read failed (HTTP {response.status_code}).")
    value = response.json()
    if not isinstance(value, list):
        raise ImportFailure("Supabase returned an unexpected response format.")
    return value


def id_filter(review_ids: list[str]) -> str:
    return "in.(" + ",".join(review_ids) + ")"


def fetch_by_review_ids(
    session: requests.Session,
    base_url: str,
    headers: dict[str, str],
    table: str,
    select: str,
    review_ids: list[str],
    extra_params: dict[str, str] | None = None,
) -> list[dict[str, Any]]:
    result: list[dict[str, Any]] = []
    for start in range(0, len(review_ids), READ_CHUNK_SIZE):
        chunk = review_ids[start : start + READ_CHUNK_SIZE]
        params = {
            "select": select,
            "app_id": f"eq.{APP_ID}",
            "recommendation_id": id_filter(chunk),
        }
        if extra_params:
            params.update(extra_params)
        result.extend(
            get_json(session, f"{base_url}/rest/v1/{table}", headers, params)
        )
    return result


def preflight(
    session: requests.Session,
    base_url: str,
    headers: dict[str, str],
    rows: list[dict[str, str]],
    used_tags: set[str],
) -> tuple[set[tuple[str, str]], set[str], int]:
    catalog_rows = get_json(
        session,
        f"{base_url}/rest/v1/review_tags",
        headers,
        {"select": "tag_key", "is_active": "eq.true"},
    )
    active_tags = {str(item["tag_key"]) for item in catalog_rows}
    unknown = used_tags - active_tags
    if unknown:
        raise ImportFailure(
            "Predictions contain tags absent from the active Supabase catalog: "
            + ", ".join(sorted(unknown))
        )

    review_ids = [row["recommendation_id"] for row in rows]
    live_reviews = fetch_by_review_ids(
        session,
        base_url,
        headers,
        "steam_reviews",
        "recommendation_id,review_text,language",
        review_ids,
        {"language": "eq.english"},
    )
    live_by_id = {str(item["recommendation_id"]): item for item in live_reviews}
    missing = sorted(set(review_ids) - set(live_by_id))
    if missing:
        raise ImportFailure(
            f"{len(missing)} completed reviews are missing from the live English review table; "
            f"first missing ID: {missing[0]}."
        )
    csv_by_id = {row["recommendation_id"]: row for row in rows}
    changed = [
        review_id
        for review_id, live in live_by_id.items()
        if (live.get("review_text") or "") != (csv_by_id[review_id].get("review_text") or "")
    ]
    if changed:
        raise ImportFailure(
            f"{len(changed)} review texts changed since prediction; regenerate predictions "
            f"before import. First changed ID: {changed[0]}."
        )

    triage_rows = fetch_by_review_ids(
        session,
        base_url,
        headers,
        "steam_review_triage",
        "recommendation_id,triage_method",
        review_ids,
    )
    assignment_rows = fetch_by_review_ids(
        session,
        base_url,
        headers,
        "steam_review_tag_assignments",
        "recommendation_id,tag_key,tagging_method",
        review_ids,
    )
    human_triage = {
        str(item["recommendation_id"])
        for item in triage_rows
        if item.get("triage_method") == "human"
    }
    human_assignments = {
        (str(item["recommendation_id"]), str(item["tag_key"]))
        for item in assignment_rows
        if item.get("tagging_method") == "human"
    }
    return human_assignments, human_triage, len(active_tags)


def upsert_rows(
    session: requests.Session,
    base_url: str,
    headers: dict[str, str],
    table: str,
    conflict_columns: str,
    rows: list[dict[str, Any]],
    dry_run: bool,
) -> int:
    if dry_run or not rows:
        return 0
    endpoint = f"{base_url}/rest/v1/{table}"
    write_headers = {
        **headers,
        "Content-Type": "application/json",
        "Prefer": "resolution=merge-duplicates,return=representation",
    }
    written = 0
    for start in range(0, len(rows), WRITE_CHUNK_SIZE):
        chunk = rows[start : start + WRITE_CHUNK_SIZE]
        last_error: str | None = None
        for attempt in range(4):
            try:
                response = session.post(
                    endpoint,
                    params={"on_conflict": conflict_columns},
                    headers=write_headers,
                    json=chunk,
                    timeout=90,
                )
                if response.ok:
                    returned = response.json()
                    if not isinstance(returned, list) or len(returned) != len(chunk):
                        raise ImportFailure(
                            f"Unexpected write response for {table}; returned row count differed."
                        )
                    written += len(returned)
                    last_error = None
                    break
                last_error = f"HTTP {response.status_code}"
                if response.status_code not in {408, 429, 500, 502, 503, 504}:
                    raise ImportFailure(f"Supabase write to {table} failed ({last_error}).")
            except requests.RequestException as error:
                last_error = type(error).__name__
            if attempt < 3:
                time.sleep(2**attempt)
        if last_error:
            raise ImportFailure(f"Supabase write to {table} failed after retries ({last_error}).")
    return written


def run_import(args: argparse.Namespace) -> None:
    input_path = Path(args.input)
    rows, skipped_count, error_count = read_predictions(input_path)
    used_tags, assignment_count = validate_predictions(rows)
    base_url, service_key, _ = load_config(require_openai=False)
    headers = supabase_headers(service_key)
    session = requests.Session()

    human_assignments, human_triage, catalog_count = preflight(
        session, base_url, headers, rows, used_tags
    )
    review_version_conflicts = sum(
        row["recommendation_id"] in human_triage for row in rows
    )
    triage_payload: list[dict[str, Any]] = []
    assignment_payload: list[dict[str, Any]] = []
    for row in rows:
        review_id = row["recommendation_id"]
        prediction_version = row.get("prediction_version", "")
        model_name = row.get("prediction_model", "")
        model_version = f"{model_name}/{prediction_version}".strip("/")
        if review_id not in human_triage:
            triage_payload.append(
                {
                    "app_id": APP_ID,
                    "recommendation_id": review_id,
                    "relevance": row["predicted_relevance"],
                    "confidence": parse_confidence(
                        row["predicted_relevance_confidence"], review_id, "relevance confidence"
                    ),
                    "evidence_text": row["predicted_relevance_evidence"],
                    "triage_method": "model",
                    "model_version": model_version,
                }
            )

        for detail in json.loads(row["predicted_details"]):
            tag_key = detail["tag_key"]
            if (review_id, tag_key) in human_assignments:
                continue
            assignment_payload.append(
                {
                    "app_id": APP_ID,
                    "recommendation_id": review_id,
                    "tag_key": tag_key,
                    "aspect_sentiment": detail["aspect_sentiment"],
                    "confidence": float(detail["confidence"]),
                    "evidence_text": detail["evidence_text"],
                    "tagging_method": "model",
                    "model_version": model_version,
                }
            )

    protected_assignment_count = assignment_count - len(assignment_payload)
    print(f"Input: {input_path}")
    print(f"Completed reviews eligible: {len(rows)}")
    print(f"Tag assignments eligible: {assignment_count}")
    print(f"Active Supabase tags: {catalog_count}; used by these predictions: {len(used_tags)}")
    print(f"Skipped blank reviews: {skipped_count}; errored reviews excluded: {error_count}")
    print(f"Existing human triage preserved: {review_version_conflicts}")
    print(f"Existing human tag assignments preserved: {protected_assignment_count}")
    print(f"Will upsert triage rows: {len(triage_payload)}")
    print(f"Will upsert tag assignments: {len(assignment_payload)}")
    if args.dry_run:
        print("Dry run only; Supabase was not modified.")
        return

    triage_written = upsert_rows(
        session,
        base_url,
        headers,
        "steam_review_triage",
        "app_id,recommendation_id",
        triage_payload,
        False,
    )
    assignments_written = upsert_rows(
        session,
        base_url,
        headers,
        "steam_review_tag_assignments",
        "app_id,recommendation_id,tag_key",
        assignment_payload,
        False,
    )
    print(f"Imported/updated triage rows: {triage_written}")
    print(f"Imported/updated tag assignments: {assignments_written}")
    print("Rows with prediction_status=skipped or error were not written.")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--input", default=DEFAULT_INPUT, help="completed predictions CSV")
    parser.add_argument("--dry-run", action="store_true", help="validate without writing")
    args = parser.parse_args()
    try:
        run_import(args)
    except (ImportFailure, OSError, requests.RequestException, ValueError) as error:
        print(f"Import failed: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
