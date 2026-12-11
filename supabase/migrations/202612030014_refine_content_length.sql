-- Restrict content_length to explicit game duration and amount of playable content.
update public.review_tags
set description = 'Use only for explicit feedback about game length or the amount of playable content, such as campaign duration, number of levels or modes, or wanting a longer or more substantial game. Do not use for bugs that block progress, reused content, lack of variety, repetitive or boring gameplay, general product quality, or value. Use bug for blocked progress, boring for dull or repetitive play, polish for refinement, and price_value for worth.'
where tag_key = 'content_length';
