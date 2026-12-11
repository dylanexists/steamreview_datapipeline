-- Rename the visible tag label while preserving its stable key and assignments.
-- The key remains `boring` so historical review-tag assignments stay linked.
update public.review_tags
set
    name = 'Engagement',
    description = 'Feedback about whether gameplay holds the player''s interest. Positive sentiment reflects compelling or absorbing play that keeps the player engaged. Negative sentiment reflects dull, tedious, repetitive, or unengaging play. Do not infer low engagement from low challenge alone; use easiness. Use replayability for whether a player wants to return across playthroughs.'
where tag_key = 'boring';

update public.dylan_analysis
set analysis_text = case dashboard_page
    when 'sentiment' then 'Of recommended reviews labeled Engagement, 157 of 201 have negative engagement sentiment, while all 68 not-recommended mentions are negative. Engagement concerns appear among recommenders too, so they may become decisive when combined with other shortcomings.'
    when 'informative' then 'Even after excluding Low Information reviews, 156 of 199 recommended reviews labeled Engagement have negative engagement sentiment; all 62 not-recommended mentions are negative. Negative engagement appears among recommenders too, so a useful question is what strengths lead some players to recommend the game despite it.'
    else analysis_text
end
where app_id = 3722330
  and tag_key = 'boring'
  and dashboard_page in ('sentiment', 'informative');
