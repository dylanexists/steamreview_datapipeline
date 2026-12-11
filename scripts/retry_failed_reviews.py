"""Retry only failed review predictions and preserve successful results."""

from __future__ import annotations

import argparse
import json
import os
import sys
from pathlib import Path

import requests

from scripts.tag_reviews import (
    DEFAULT_MODEL,
    PREDICTION_FIELDS,
    append_checkpoint_row,
    checkpoint_metadata,
    fetch_tag_catalog,
    load_config,
    load_prediction_checkpoint,
    make_prediction_row,
    prediction_checkpoint_path,
    read_input_csv,
    write_prediction_output,
)


def retry_failed(args: argparse.Namespace) -> None:
    input_path = Path(args.input)
    output_path = Path(args.output)
    if input_path.resolve() == output_path.resolve():
        raise ValueError("Choose a separate output path to preserve the original predictions.")

    rows = read_input_csv(input_path)
    if not rows or not set(PREDICTION_FIELDS).issubset(rows[0]):
        raise ValueError("Input must be a predictions CSV produced by scripts.tag_reviews.")
    failed_rows = [row for row in rows if row.get("prediction_status") == "error"]
    if not failed_rows:
        print("No failed prediction rows found; nothing to retry.")
        return

    models = {row.get("prediction_model", "").strip() for row in failed_rows}
    models.discard("")
    if args.model:
        model = args.model
    elif len(models) == 1:
        model = next(iter(models))
    elif not models:
        model = DEFAULT_MODEL
    else:
        raise ValueError("Failed rows use different models; choose one with --model.")

    supabase_url, service_key, openai_key = load_config()
    assert openai_key is not None
    tags = fetch_tag_catalog(supabase_url, service_key)
    metadata = checkpoint_metadata(input_path, model, tags)
    checkpoint_path = prediction_checkpoint_path(output_path)
    output_path.parent.mkdir(parents=True, exist_ok=True)

    if not checkpoint_path.exists() and output_path.exists():
        raise FileExistsError(
            f"{output_path} exists without a retry checkpoint; choose a new output path."
        )
    if not checkpoint_path.exists():
        with checkpoint_path.open("w", encoding="utf-8", newline="\n") as checkpoint_file:
            checkpoint_file.write(json.dumps(metadata, sort_keys=True) + "\n")
            checkpoint_file.flush()
            os.fsync(checkpoint_file.fileno())

    rows_by_id = {row["recommendation_id"]: row for row in rows}
    retried = load_prediction_checkpoint(checkpoint_path, metadata, rows_by_id)
    merged = {row["recommendation_id"]: row for row in rows}
    merged.update(retried)
    write_prediction_output(output_path, rows, merged)

    session = requests.Session()
    try:
        for index, row in enumerate(failed_rows, start=1):
            review_id = row["recommendation_id"]
            previous_retry = retried.get(review_id)
            if previous_retry and previous_retry.get("prediction_status") in {
                "completed",
                "skipped",
            }:
                continue
            result_row = make_prediction_row(row, model, session, openai_key, tags)
            append_checkpoint_row(checkpoint_path, result_row)
            retried[review_id] = result_row
            merged[review_id] = result_row
            print(
                f"[{index}/{len(failed_rows)}] {review_id}: "
                f"{result_row['prediction_status']}"
            )
    except KeyboardInterrupt:
        write_prediction_output(output_path, rows, merged)
        print("Stopped. Completed retries are checkpointed; rerun this command to resume.")
        return

    write_prediction_output(output_path, rows, merged)
    fixed_count = sum(
        retried.get(row["recommendation_id"], {}).get("prediction_status") == "completed"
        for row in failed_rows
    )
    remaining_errors = sum(
        retried.get(row["recommendation_id"], row).get("prediction_status") == "error"
        for row in failed_rows
    )
    print(
        f"Wrote {output_path}: {fixed_count} failed rows now completed; "
        f"{remaining_errors} errors remain. Other rows were preserved."
    )
    print(f"Retry checkpoint: {checkpoint_path}")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--input",
        default="data/tagging/predictions_all.csv",
        help="predictions CSV containing rows with prediction_status=error",
    )
    parser.add_argument(
        "--output",
        default="data/tagging/predictions_all_retried.csv",
        help="new CSV to write with successful rows preserved and errors retried",
    )
    parser.add_argument("--model", help="override the model recorded on failed rows")
    args = parser.parse_args()
    try:
        retry_failed(args)
    except (FileExistsError, OSError, RuntimeError, ValueError, requests.RequestException) as error:
        print(f"Error: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
