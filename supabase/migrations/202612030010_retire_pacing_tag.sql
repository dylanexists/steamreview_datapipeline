-- Retire pacing as a separate tag and define boring to include explicit
-- tedious or repetitive gameplay. Preserve historical assignments.
alter table public.review_tags
    add column if not exists is_active boolean not null default true;

update public.review_tags
set is_active = false
where tag_key = 'pacing';

update public.review_tags
set description = 'Use when gameplay is explicitly described as tedious, repetitive, dull, or unengaging. Tag story as well when the review separately criticizes plot, characters, or narrative. Do not use for controls, performance, or optimization complaints alone.'
where tag_key = 'boring';
