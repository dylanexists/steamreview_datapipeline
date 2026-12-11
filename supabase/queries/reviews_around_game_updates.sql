-- Inspect relevant English reviews in a 7-day window before and after each
-- Shift At Midnight release/update. The event date is treated as the start of
-- its UTC calendar day. Windows can overlap, so a review may appear for more
-- than one nearby event (especially around launch week).

with update_windows as (
    select
        p.update_id,
        p.app_id,
        p.build_id,
        p.title,
        p.release_date,
        p.event_type,
        p.source_url,
        p.release_date::timestamp at time zone 'UTC' as event_at,
        (p.release_date::timestamp at time zone 'UTC') - interval '7 days' as window_start,
        (p.release_date::timestamp at time zone 'UTC') + interval '8 days' as window_end
    from public.game_update_patches as p
    where p.app_id = 3722330
)
select
    u.update_id,
    u.title as update_title,
    u.build_id,
    u.release_date,
    r.recommendation_id,
    r.created_at,
    case when r.created_at < u.event_at then 'before' else 'after' end as update_phase,
    r.voted_up as steam_recommended,
    coalesce(t.relevance, 'untriaged') as review_relevance,
    r.review_text,
    coalesce((
        select string_agg(
            a.tag_key || '=' || coalesce(a.aspect_sentiment, 'unspecified'),
            '; ' order by a.tag_key
        )
        from public.steam_review_tag_assignments as a
        where a.app_id = r.app_id
          and a.recommendation_id = r.recommendation_id
    ), '') as model_tags,
    u.source_url
from update_windows as u
join public.steam_reviews as r
  on r.app_id = u.app_id
 and r.created_at >= u.window_start
 and r.created_at < u.window_end
left join public.steam_review_triage as t
  on t.app_id = r.app_id
 and t.recommendation_id = r.recommendation_id
where r.language = 'english'
  and (t.relevance = 'relevant' or t.relevance is null)
order by u.release_date desc, r.created_at desc, r.recommendation_id;


-- Compare review volume and Steam recommendation rates immediately before vs.
-- after each update. Restrict to reviews marked relevant when triage exists.
with update_windows as (
    select
        p.update_id,
        p.app_id,
        p.build_id,
        p.title,
        p.release_date,
        p.release_date::timestamp at time zone 'UTC' as event_at,
        (p.release_date::timestamp at time zone 'UTC') - interval '7 days' as window_start,
        (p.release_date::timestamp at time zone 'UTC') + interval '8 days' as window_end
    from public.game_update_patches as p
    where p.app_id = 3722330
), review_phases as (
    select
        u.update_id,
        u.title,
        u.build_id,
        u.release_date,
        case when r.created_at < u.event_at then 'before' else 'after' end as update_phase,
        r.recommendation_id,
        r.voted_up
    from update_windows as u
    left join public.steam_reviews as r
      on r.app_id = u.app_id
     and r.language = 'english'
     and r.created_at >= u.window_start
     and r.created_at < u.window_end
    left join public.steam_review_triage as t
      on t.app_id = r.app_id
     and t.recommendation_id = r.recommendation_id
    where t.relevance = 'relevant' or t.relevance is null
)
select
    update_id,
    title as update_title,
    build_id,
    release_date,
    update_phase,
    count(recommendation_id) as relevant_reviews,
    count(*) filter (where voted_up is true) as steam_positive_reviews,
    count(*) filter (where voted_up is false) as steam_negative_reviews,
    round(
        100.0 * count(*) filter (where voted_up is true)
        / nullif(count(*) filter (where voted_up is not null), 0),
        1
    ) as steam_positive_percent
from review_phases
group by update_id, title, build_id, release_date, update_phase
order by release_date desc, update_phase;
