-- Add a tag for feedback about cooperative play.
insert into public.review_tags (tag_key, name, category, description)
values (
    'co_op',
    'Co-op',
    'multiplayer',
    'Availability, quality, or requests for cooperative play with other players.'
)
on conflict (tag_key) do update
set name = excluded.name,
    category = excluded.category,
    description = excluded.description;
