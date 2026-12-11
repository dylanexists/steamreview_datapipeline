-- Store an editable review-tag vocabulary and per-review tag assignments.
-- Tags are separate from Steam's source review rows so ingestion can safely
-- refresh steam_reviews without overwriting analysis labels.

create table if not exists public.review_tags (
    tag_key text primary key,
    name text not null,
    category text not null,
    description text not null,
    created_at timestamptz not null default now()
);

create table if not exists public.steam_review_tag_assignments (
    app_id integer not null,
    recommendation_id text not null,
    tag_key text not null references public.review_tags(tag_key)
        on update cascade on delete restrict,
    aspect_sentiment text check (
        aspect_sentiment in ('positive', 'negative', 'mixed', 'neutral', 'unclear')
    ),
    confidence numeric(5,4) check (confidence between 0 and 1),
    evidence_text text,
    tagging_method text not null default 'human'
        check (tagging_method in ('human', 'rules', 'model')),
    model_version text,
    tagged_at timestamptz not null default now(),
    primary key (app_id, recommendation_id, tag_key),
    foreign key (app_id, recommendation_id)
        references public.steam_reviews(app_id, recommendation_id)
        on delete cascade
);

create index if not exists steam_review_tag_assignments_tag_idx
    on public.steam_review_tag_assignments (tag_key, aspect_sentiment, app_id);

-- Starter vocabulary for common technical, gameplay, presentation, and
-- value feedback. Keys are stable identifiers for queries and application code.
insert into public.review_tags (tag_key, name, category, description)
values
    ('bug', 'Bug', 'technical', 'A defect or unintended behavior.'),
    ('glitch', 'Glitch', 'technical', 'A visual, audio, or gameplay malfunction.'),
    ('crash', 'Crash', 'technical', 'The game closes, freezes, or becomes unresponsive.'),
    ('performance', 'Performance', 'technical', 'Frame rate, stutter, loading, or responsiveness.'),
    ('optimization', 'Optimization', 'technical', 'Hardware compatibility or resource usage.'),
    ('controls', 'Controls', 'gameplay', 'Input mapping, responsiveness, or control feel.'),
    ('difficulty', 'Difficulty', 'gameplay', 'Challenge level, fairness, or progression difficulty.'),
    ('puzzles', 'Puzzles', 'gameplay', 'Puzzle design, clarity, or satisfaction.'),
    ('pacing', 'Pacing', 'gameplay', 'Game flow, downtime, or how quickly events unfold.'),
    ('boring', 'Boring', 'player experience', 'The review describes the experience as dull or unengaging.'),
    ('fun', 'Fun', 'player experience', 'The review describes the experience as enjoyable.'),
    ('atmosphere', 'Atmosphere', 'horror experience', 'Mood, tension, immersion, or environmental storytelling.'),
    ('scares', 'Scares', 'horror experience', 'Fear, suspense, or effectiveness of horror moments.'),
    ('story', 'Story', 'narrative', 'Plot, characters, dialogue, or narrative clarity.'),
    ('audio', 'Audio', 'presentation', 'Music, sound effects, voice acting, or audio mix.'),
    ('visuals', 'Visuals', 'presentation', 'Art direction, graphics, animation, or visual clarity.'),
    ('content_length', 'Content Length', 'content', 'Amount of content or overall game length.'),
    ('replayability', 'Replayability', 'content', 'Reasons to replay or lack of replay value.'),
    ('price_value', 'Price and Value', 'value', 'Whether the price feels fair for the experience.')
on conflict (tag_key) do nothing;

alter table public.review_tags enable row level security;
alter table public.steam_review_tag_assignments enable row level security;

revoke all on public.review_tags from anon, authenticated;
revoke all on public.steam_review_tag_assignments from anon, authenticated;
grant all on public.review_tags to service_role;
grant all on public.steam_review_tag_assignments to service_role;
