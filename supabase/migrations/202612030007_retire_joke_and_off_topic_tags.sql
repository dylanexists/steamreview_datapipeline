-- Retire joke and off-topic as assignable tags. Keep their catalog rows so any
-- existing assignments remain valid for historical queries.
alter table public.review_tags
    add column if not exists is_active boolean not null default true;

update public.review_tags
set is_active = false
where tag_key in ('joke_meme', 'off_topic');
