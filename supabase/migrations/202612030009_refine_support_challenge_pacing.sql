-- Tighten model guidance for developer support, challenge polarity, and pacing.
update public.review_tags
set description = case tag_key
    when 'developer_support' then 'Use only when the review evaluates an observed developer action or inaction, such as communication, responses to player reports, released fixes, or ongoing maintenance. A hope or request for a feature, update, or fix alone is not developer_support; tag the underlying game aspect when supported. Do not infer intent or neglect from a bug alone.'
    when 'difficulty' then 'Feedback about explicit high challenge, such as a game being too hard, punishing, or difficult to progress through. Use easiness for explicit low challenge or a game being too easy. Do not assign both for one complaint; use both only for distinct parts of the review.'
    when 'easiness' then 'Feedback about explicit low challenge, such as a game being too easy or not challenging enough. Use difficulty for explicit high challenge. Do not assign both for one complaint; use both only for distinct parts of the review.'
    when 'pacing' then 'Feedback about the flow and tempo of the story or gameplay, including downtime, slow or rushed sections, or repetitive tasks that make the experience drag or feel tedious. It is not a controls, performance, or optimization issue. Use boring for general lack of engagement, and replayability for willingness to return across playthroughs.'
end
where tag_key in ('developer_support', 'difficulty', 'easiness', 'pacing');
