# Steam Review Data Pipeline

A data pipeline and dashboard for exploring public Steam reviews for *Shift at Midnight* (App ID `3722330`). It collects and normalizes review data, uses AI to label eligible English reviews, and presents sentiment, issue combinations, and review trends around game updates.

- **Live dashboard:** [gamereviews-da.dylansteenhoek.com](https://gamereviews-da.dylansteenhoek.com)
- **Project report:** [project_report.md](project_report.md)

## What's included

- Python scripts for incremental collection, raw-to-clean conversion, review tagging, and retrying failed predictions.
- Supabase migrations for review storage, tags, update periods, and dashboard queries.
- A Go dashboard with sentiment, tag, issue-combination, and update-period views.

## Run locally

Requirements: Go 1.23+, Python 3.10+, and a Supabase project.

1. Apply the SQL files in `supabase/migrations/` to your Supabase database in filename order.
2. Copy `.env.example` to `.env` and set `SUPABASE_URL` and `SUPABASE_SECRET_KEY`. Add `OPENAI_API_KEY` to enable automatic review tagging. Keep `.env` and its keys out of Git.
3. Install Python dependencies:

   ```powershell
   python -m pip install -r requirements.txt
   ```

4. Start the dashboard:

   ```powershell
   go run ./web
   ```

   Open <http://localhost:8080>.

## Run the pipeline

Run a daily incremental collection and tagging sweep:

```powershell
python -m scripts.ingest_raw_reviews
```

The collector stores raw payload snapshots, updates normalized review rows, and sweeps eligible English reviews that have no triage row. Completed tagging batches are saved as they finish; failed reviews remain eligible for a later run. Use `--full-reconcile` periodically to refresh mutable fields across the review history.

The dashboard and reports are exploratory: Steam reviews are voluntary feedback, and AI-generated tags should be interpreted alongside the original reviews.

## Time invested

| Project work | Time |
| --- | ---: |
| Research and brainstorming for the pipeline and Steam API | 5 hours |
| Pipeline setup | 10 hours |
| Hand-tuning the training data | 5 hours |
| Refining tag descriptions with AI tagging batches | 5 hours |
| Dashboard design, analysis tabs, and personal interpretation of results | 10+ hours |
| Google Cloud Run research and getting the site online | 5 hours |
| **Total** | **40+ hours** |
