-- Add a neutral tag for explicit feedback about developer communication and support.
insert into public.review_tags (tag_key, name, category, description)
values (
    'developer_support',
    'Developer Support',
    'developer support',
    'Feedback about developer communication, responses to player reports, fixes, updates, or ongoing support. Require explicit evidence; do not infer intent or neglect from bugs alone.'
)
on conflict (tag_key) do update
set name = excluded.name,
    category = excluded.category,
    description = excluded.description;
