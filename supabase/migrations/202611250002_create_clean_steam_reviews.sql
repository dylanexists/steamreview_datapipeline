-- Normalized, latest-observed review rows for analysis.
-- Source snapshots remain available in steam_review_raw_snapshots.

create table if not exists public.steam_reviews (
    app_id integer not null,
    recommendation_id text not null,
    source_payload_sha256 text not null,
    source_first_seen_at timestamptz not null,
    language text,
    review_text text,
    voted_up boolean,
    created_at timestamptz,
    updated_at timestamptz,
    playtime_at_review_minutes integer,
    playtime_forever_minutes integer,
    playtime_last_two_weeks_minutes integer,
    deck_playtime_at_review_minutes integer,
    author_num_reviews integer,
    votes_up integer,
    votes_funny integer,
    weighted_vote_score double precision,
    comment_count integer,
    steam_purchase boolean,
    received_for_free boolean,
    written_during_early_access boolean,
    developer_response text,
    developer_responded_at timestamptz,
    primarily_steam_deck boolean,
    refunded boolean,
    hardware jsonb,
    converted_at timestamptz not null default now(),
    primary key (app_id, recommendation_id),
    foreign key (app_id, recommendation_id, source_payload_sha256)
        references public.steam_review_raw_snapshots (app_id, recommendation_id, payload_sha256)
        on delete restrict
);

create index if not exists steam_reviews_created_idx
    on public.steam_reviews (app_id, created_at desc);

create index if not exists steam_reviews_language_vote_idx
    on public.steam_reviews (app_id, language, voted_up);

alter table public.steam_reviews enable row level security;
revoke all on public.steam_reviews from anon, authenticated;
grant all on public.steam_reviews to service_role;
