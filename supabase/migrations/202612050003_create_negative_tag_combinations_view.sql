-- Count pairs of negatively described aspects that appear in the same review.
-- Low-information reviews are excluded so the matrix reflects substantive feedback.

create or replace view public.negative_tag_combinations
with (security_invoker = true)
as
with negative_tags_by_review as (
    select distinct
        a.app_id,
        a.recommendation_id,
        a.tag_key
    from public.steam_review_tag_assignments a
    join public.steam_reviews r
      on r.app_id = a.app_id
     and r.recommendation_id = a.recommendation_id
    where a.aspect_sentiment = 'negative'
      and not exists (
          select 1
          from public.steam_review_tag_assignments low_info
          where low_info.app_id = a.app_id
            and low_info.recommendation_id = a.recommendation_id
            and low_info.tag_key = 'low_information'
      )
)
select
    first_tag.app_id,
    r.language,
    first_tag.tag_key as tag_a_key,
    first_catalog.name as tag_a_name,
    second_tag.tag_key as tag_b_key,
    second_catalog.name as tag_b_name,
    count(distinct first_tag.recommendation_id)::integer as review_count
from negative_tags_by_review first_tag
join negative_tags_by_review second_tag
  on second_tag.app_id = first_tag.app_id
 and second_tag.recommendation_id = first_tag.recommendation_id
 and first_tag.tag_key < second_tag.tag_key
join public.review_tags first_catalog on first_catalog.tag_key = first_tag.tag_key
join public.review_tags second_catalog on second_catalog.tag_key = second_tag.tag_key
join public.steam_reviews r
  on r.app_id = first_tag.app_id
 and r.recommendation_id = first_tag.recommendation_id
group by
    first_tag.app_id,
    r.language,
    first_tag.tag_key,
    first_catalog.name,
    second_tag.tag_key,
    second_catalog.name;

revoke all on public.negative_tag_combinations from anon, authenticated;
grant select on public.negative_tag_combinations to service_role;

notify pgrst, 'reload schema';
