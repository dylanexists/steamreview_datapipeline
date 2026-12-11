# Steam Review Data Pipeline — Project Report

**Author:** Dylan Steenhoek  
**Project repository:** [github.com/dylanexists/steamreview_datapipeline](https://github.com/dylanexists/steamreview_datapipeline)  
**Live dashboard:** [gamereviews-da.dylansteenhoek.com](https://gamereviews-da.dylansteenhoek.com)

## Project summary

This project collects public Steam reviews for your game of choice (I used indie game *Shift at Midnight*), preserves the original payloads, converts them into queryable review records, and uses AI-assisted labels to explore player feedback. A Go dashboard presents review sentiment, recurring tag combinations, and changes around game updates so that raw comments can lead to focused questions for developers.

## Architecture diagrams

### Data flow

```mermaid
flowchart LR
    Steam[Steam Reviews API] --> Collect[Python incremental collector]
    Collect --> Raw[(Supabase raw snapshots)]
    Raw --> Convert[Python normalizer]
    Convert --> Clean[(Supabase steam_reviews)]
    Clean --> Queue[Untriaged English review queue]
    Queue --> Model[OpenAI structured review tagger]
    Model --> Triage[(Supabase triage and tag assignments)]
    Clean --> Go[Go dashboard]
    Triage --> Go
    Patches[(Game update patch timeline)] --> Go
    Analysis[(Dylan's analysis notes)] --> Go
    Go --> Browser[Public dashboard]
```

### Main data relationships

```mermaid
erDiagram
    STEAM_REVIEWS ||--o{ STEAM_REVIEW_RAW_SNAPSHOTS : "has observed payloads"
    STEAM_REVIEWS ||--o| STEAM_REVIEW_TRIAGE : "is assessed by"
    STEAM_REVIEWS ||--o{ STEAM_REVIEW_TAG_ASSIGNMENTS : "has aspects"
    REVIEW_TAGS ||--o{ STEAM_REVIEW_TAG_ASSIGNMENTS : "labels"
    GAME_UPDATE_PATCHES ||--o{ STEAM_REVIEWS : "is compared by date"
    REVIEW_TAGS ||--o{ DYLAN_ANALYSIS : "analysis by tag"
```

### Supabase schema

![Supabase schema diagram](steamreview-da_schema.png)

## Demo

- **Interactive demo:** [Open the live dashboard](https://gamereviews-da.dylansteenhoek.com)
- **Video or GIF walkthrough:** _Add a short screen recording here before final submission._ No recording is currently stored in the repository.

## What I learned

1. **Incremental ingestion needs durable state and overlap.** Steam review feeds are paginated and can return reviews that were already seen. Watermarks, a two-day overlap, run records, and idempotent writes let the collector catch changes without treating every run as a fresh backfill.
2. **AI labels need hand-crafted definitions and quality checks.** Having unmonitored AI to assign sentiment tags to review text often missed the mark of what the user was trying to say. Doing multiple sessions of hand-tuning weights and assigning tags manually gave models the right training data to automate the process in larger batches.
3. **Analytics depend on the denominator and context.** Excluding low-information reviews from informative sentiment changes what a percentage means. Looking at topic sentiment alongside Steam's overall recommendation and patch periods gives a more useful interpretation than counting tags alone.

## Does the project integrate with AI?

Yes. The Python tagging pipeline sends eligible English reviews to an OpenAI model using structured output. It asks for a whole-review relevance decision and zero or more active topic tags, each with an aspect sentiment and supporting review excerpt. Results are imported into separate triage and tag-assignment tables; the source review itself remains unchanged. Reviews with no triage row remain eligible for a later sweep, so an API or validation failure does not silently mark the review as processed.

The dashboard analyzes those stored labels; it does not ask the model to invent live dashboard results. Tagging quality was evaluated against a manually labeled sample, and model confidence is treated as a self-assessment rather than a calibrated probability.

## How I used AI to build the project

I used AI assistants as a development partner to explore the project scope, iterate on the dashboard layout and analysis ideas, draft and refine the ingestion and tagging code, troubleshoot deployment and database issues, and improve the project documentation. I reviewed the proposed changes, tested the pipeline against Supabase, manually labeled a sample of reviews, and used the evaluation results to refine the tag definitions. AI helped with implementation and iteration; I made the product and interpretation decisions.

## Why this project is interesting to me

I enjoy games and want to understand how player feedback can help a development team decide what to investigate. Reviews are messy and self-selected, but they contain concrete reports about bugs, performance, co-op, story, replayability, and value. I built this project to practice the data-platform work behind turning that unstructured feedback into traceable, appropriately qualified analysis, with a longer-term interest in applying similar methods to larger games and update cycles.

## Reliability, scaling, performance, security, and concurrency

### Failover and recovery

- Every collection attempt is recorded in `steam_review_collection_runs`, including its status and error message.
- The raw snapshot table keeps distinct observed payload versions, so a later normalization or analysis change does not require recollecting the original response.
- Collection uses a two-day overlap and deduplicated/upserted storage to make reruns safe. The clean review table represents the latest observed version of each app/review ID.
- Collection watermarks advance after collection and conversion succeed. A later tagging failure therefore does not force the Steam data to be fetched from the beginning.
- Tagging processes bounded batches and imports completed predictions as it goes. Failed or skipped reviews remain without triage and can be picked up in a later sweep; failed full-run predictions also have a retry workflow.

### Scaling and performance

The schema is keyed by app ID and review ID, so the data model can extend to additional games. Collection reads reviews incrementally; the tagging sweep pages through up to 500 reviews at a time and sends model work in batches of up to 100. The dashboard uses server-side Supabase queries and paginates review lists instead of sending the full review corpus to the browser.

The current system is sized for a single game and moderate traffic. Dashboard requests make multiple Supabase calls, there is no application cache or materialized analytics layer, and model tagging is a sequential batch job. For a larger catalog or heavier traffic, I would add database-side aggregate views/materialized summaries, caching, explicit API/model rate limiting, and a durable worker queue with controlled parallelism. Those improvements would need load testing before claiming a target scale.

## Data and interpretation limits

The current target is public Steam review data for *Shift at Midnight* (App ID `3722330`). Steam reviews are voluntary feedback from Steam users, not a representative sample of all players or a substitute for telemetry. A change in review sentiment around a patch is an association, not proof that the patch caused it. AI labels can also be wrong, so conclusions should be checked against example reviews and the tag definitions.
