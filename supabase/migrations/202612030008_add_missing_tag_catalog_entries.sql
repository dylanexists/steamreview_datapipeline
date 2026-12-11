-- Keep the live Supabase vocabulary aligned with the manually maintained
-- catalog. These tags were present in the local catalog but had not been seeded.
insert into public.review_tags (tag_key, name, category, description)
values
    (
        'easiness',
        'Easiness',
        'gameplay',
        'Feedback that the challenge is low or the game is too easy to learn or progress through. Use for explicit comments about insufficient challenge; do not infer it just because difficulty is not mentioned. Use difficulty for high challenge.'
    ),
    (
        'polish',
        'Polish',
        'content',
        'Feedback about the game''s overall refinement or sense of completeness, such as feeling rough, raw, half-baked, or cohesive and finished. Use for broad production refinement; use bug, performance, or optimization for specific technical issues and content_length for amount of content.'
    )
on conflict (tag_key) do update
set name = excluded.name,
    category = excluded.category,
    description = excluded.description,
    is_active = true;
