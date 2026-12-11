-- Add review-quality descriptors and a review-level relevance decision.
-- Relevance is kept separate from tags so an empty tag list is not ambiguous:
-- no triage row means the review has not been assessed yet.

insert into public.review_tags (tag_key, name, category, description)
values
    (
        'joke_meme',
        'Joke or Meme',
        'review_quality',
        'The review uses clear joke or meme content. This can coexist with substantive feedback tags.'
    ),
    (
        'off_topic',
        'Off Topic',
        'review_quality',
        'The review content is unrelated to the game or player experience.'
    ),
    (
        'low_information',
        'Low Information',
        'review_quality',
        'The review is about the game but too vague to identify a specific reason or issue.'
    )
on conflict (tag_key) do update
set name = excluded.name,
    category = excluded.category,
    description = excluded.description;

create table if not exists public.steam_review_triage (
    app_id integer not null,
    recommendation_id text not null,
    relevance text not null
        check (relevance in ('relevant', 'not_relevant', 'unclear')),
    confidence numeric(5,4) check (confidence between 0 and 1),
    evidence_text text,
    triage_method text not null default 'human'
        check (triage_method in ('human', 'rules', 'model')),
    model_version text,
    triaged_at timestamptz not null default now(),
    primary key (app_id, recommendation_id),
    foreign key (app_id, recommendation_id)
        references public.steam_reviews(app_id, recommendation_id)
        on delete cascade
);

create index if not exists steam_review_triage_relevance_idx
    on public.steam_review_triage (app_id, relevance);

alter table public.steam_review_triage enable row level security;
revoke all on public.steam_review_triage from anon, authenticated;
grant all on public.steam_review_triage to service_role;
