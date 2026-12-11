-- Add a tag for accessibility-related player feedback.
insert into public.review_tags (tag_key, name, category, description)
values (
    'accessibility',
    'Accessibility',
    'player experience',
    'Accessibility options, including control customization and support for players with disabilities.'
)
on conflict (tag_key) do update
set name = excluded.name,
    category = excluded.category,
    description = excluded.description;
