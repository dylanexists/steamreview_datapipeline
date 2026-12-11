-- Raw Steam review archive for Shift At Midnight (App ID 3722330).
-- Apply this migration to the Supabase project before running the collector.

create table if not exists public.steam_review_collection_runs (
    id uuid primary key default gen_random_uuid(),
    app_id integer not null,
    started_at timestamptz not null default now(),
    completed_at timestamptz,
    status text not null default 'running'
        check (status in ('running', 'completed', 'failed')),
    pages_fetched integer not null default 0,
    reviews_received integer not null default 0,
    error_message text
);

create table if not exists public.steam_review_raw_snapshots (
    app_id integer not null,
    recommendation_id text not null,
    payload_sha256 text not null,
    payload jsonb not null,
    first_seen_at timestamptz not null default now(),
    last_seen_at timestamptz not null default now(),
    first_collection_run_id uuid references public.steam_review_collection_runs(id),
    primary key (app_id, recommendation_id, payload_sha256)
);

create index if not exists steam_review_raw_snapshots_app_review_idx
    on public.steam_review_raw_snapshots (app_id, recommendation_id);

create index if not exists steam_review_raw_snapshots_seen_idx
    on public.steam_review_raw_snapshots (app_id, first_seen_at desc);

-- The browser should not access the raw archive. The ingestion job uses a
-- Supabase secret/service-role key in its local backend environment.
alter table public.steam_review_collection_runs enable row level security;
alter table public.steam_review_raw_snapshots enable row level security;

revoke all on public.steam_review_collection_runs from anon, authenticated;
revoke all on public.steam_review_raw_snapshots from anon, authenticated;
grant all on public.steam_review_collection_runs to service_role;
grant all on public.steam_review_raw_snapshots to service_role;
