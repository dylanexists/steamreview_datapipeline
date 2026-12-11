-- Reviews recommended on Steam that contain at least one aspect tagged with
-- negative sentiment. Return all assigned tags so the dashboard can show the
-- negative aspects in the context of the rest of each review's feedback.

create or replace view public.positive_reviews_negative_tags
with (security_invoker = true)
as
with review_tag_rollup as (
    select
        a.app_id,
        a.recommendation_id,
        count(*) filter (where a.aspect_sentiment = 'negative')::integer
            as negative_tag_count,
        jsonb_agg(
            jsonb_build_object(
                'name', t.name,
                'sentiment', a.aspect_sentiment
            )
            order by
                case a.aspect_sentiment
                    when 'positive' then 1
                    when 'mixed' then 2
                    when 'negative' then 3
                    when 'neutral' then 4
                    when 'unclear' then 5
                    else 6
                end,
                t.name
        ) as tags
    from public.steam_review_tag_assignments a
    join public.review_tags t on t.tag_key = a.tag_key
    group by a.app_id, a.recommendation_id
    having count(*) filter (where a.aspect_sentiment = 'negative') > 0
)
select
    r.app_id,
    r.recommendation_id,
    r.review_text,
    r.created_at,
    r.playtime_at_review_minutes,
    r.language,
    rollup.negative_tag_count,
    rollup.tags
from public.steam_reviews r
join review_tag_rollup rollup
  on rollup.app_id = r.app_id
 and rollup.recommendation_id = r.recommendation_id
where r.voted_up = true;

revoke all on public.positive_reviews_negative_tags from anon, authenticated;
grant select on public.positive_reviews_negative_tags to service_role;

notify pgrst, 'reload schema';
