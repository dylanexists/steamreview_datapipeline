-- Store Dylan's written interpretation for a selected dashboard view and tag.
-- The same tag can have separate notes on the standard and informative views.

create table if not exists public.dylan_analysis (
    app_id integer not null check (app_id > 0),
    dashboard_page text not null
        check (dashboard_page in ('sentiment', 'informative')),
    tag_key text not null references public.review_tags(tag_key)
        on update cascade on delete restrict,
    analysis_text text not null check (length(btrim(analysis_text)) > 0),
    primary key (app_id, dashboard_page, tag_key)
);

alter table public.dylan_analysis enable row level security;
revoke all on public.dylan_analysis from anon, authenticated;
grant all on public.dylan_analysis to service_role;
