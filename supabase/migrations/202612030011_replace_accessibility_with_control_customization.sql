-- Replace broad accessibility tagging with the narrower, actionable
-- control-customization aspect while preserving historical assignments.
alter table public.review_tags
    add column if not exists is_active boolean not null default true;

update public.review_tags
set is_active = false
where tag_key = 'accessibility';

update public.review_tags
set description = 'Feedback about how input feels or functions, such as responsiveness, clunky handling, or inputs that fail or register incorrectly. Use control_customization for options to remap keys or buttons, change layouts, or choose toggle versus hold behavior.'
where tag_key = 'controls';

insert into public.review_tags (tag_key, name, category, description, is_active)
values (
    'control_customization',
    'Control Customization',
    'gameplay',
    'Feedback about options for players to configure their controls, including remapping keys or buttons, changing input layouts, and choosing toggle versus hold behavior. Use controls for input feel, responsiveness, or controls that do not work as intended.',
    true
)
on conflict (tag_key) do update
set name = excluded.name,
    category = excluded.category,
    description = excluded.description,
    is_active = true;
