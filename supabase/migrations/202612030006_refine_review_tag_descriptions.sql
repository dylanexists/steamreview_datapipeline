-- Clarify commonly confused gameplay tags and distinguish humorous style
-- from whether a review is relevant to the game.
update public.review_tags
set description = case tag_key
    when 'difficulty' then 'Feedback about high challenge, such as demanding mechanics, punishing encounters, or difficulty learning or progressing. Use when the player describes the game as challenging; use easiness when they say it is too easy or lacks challenge.'
    when 'easiness' then 'Feedback that the challenge is low or the game is too easy to learn or progress through. Use for explicit comments about insufficient challenge; do not infer it just because difficulty is not mentioned. Use difficulty for high challenge.'
    when 'pacing' then 'Feedback about the flow of play, including tempo, downtime, repetition within a session, or sections that feel rushed or slow. Use replayability for whether players want to return across playthroughs.'
    when 'polish' then 'Feedback about the game''s overall refinement or sense of completeness, such as feeling rough, raw, half-baked, or cohesive and finished. Use for broad production refinement; use bug, performance, or optimization for specific technical issues and content_length for amount of content.'
    when 'joke_meme' then 'The review clearly uses humor, satire, a joke, or meme content. This describes style, not relevance: it can coexist with relevant feedback and other tags. Do not infer it from a review being short, odd, or unclear.'
    when 'off_topic' then 'The review is unrelated to the game or player experience and contains no meaningful game-related feedback. Use only when the content is clearly unrelated; if its meaning or game connection is ambiguous, set relevance to unclear instead.'
end
where tag_key in ('difficulty', 'easiness', 'pacing', 'polish', 'joke_meme', 'off_topic');
