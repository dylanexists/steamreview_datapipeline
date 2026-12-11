-- Track the last successful incremental review sync for each app.
create table if not exists public.steam_review_pipeline_state (
    app_id integer primary key,
    last_created_at timestamptz,
    last_updated_at timestamptz,
    last_successful_run_id uuid references public.steam_review_collection_runs(id),
    last_successful_run_at timestamptz,
    state_updated_at timestamptz not null default now()
);

alter table public.steam_review_raw_snapshots
    add column if not exists last_seen_run_id uuid
        references public.steam_review_collection_runs(id);

create index if not exists steam_review_raw_snapshots_last_seen_run_idx
    on public.steam_review_raw_snapshots (app_id, last_seen_run_id, recommendation_id);

alter table public.steam_review_collection_runs
    add column if not exists recent_pages_fetched integer not null default 0,
    add column if not exists updated_pages_fetched integer not null default 0,
    add column if not exists recent_reviews_received integer not null default 0,
    add column if not exists updated_reviews_received integer not null default 0;

alter table public.steam_review_pipeline_state enable row level security;
revoke all on public.steam_review_pipeline_state from anon, authenticated;
grant all on public.steam_review_pipeline_state to service_role;

-- Bootstrap watermarks from the historical clean table already loaded.
insert into public.steam_review_pipeline_state (
    app_id,
    last_created_at,
    last_updated_at,
    last_successful_run_id,
    last_successful_run_at
)
select
    reviews.app_id,
    max(reviews.created_at),
    max(coalesce(reviews.updated_at, reviews.created_at)),
    latest_run.id,
    latest_run.completed_at
from public.steam_reviews as reviews
left join lateral (
    select runs.id, runs.completed_at
    from public.steam_review_collection_runs as runs
    where runs.app_id = reviews.app_id
      and runs.status = 'completed'
    order by runs.completed_at desc nulls last
    limit 1
) as latest_run on true
group by reviews.app_id, latest_run.id, latest_run.completed_at
on conflict (app_id) do nothing;
