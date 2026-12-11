-- Clarify whole-review information level and distinguish replayability from
-- the amount or total duration of playable content.
update public.review_tags
set description = case tag_key
    when 'content_length' then 'Use only for explicit feedback about game length or the amount of playable content, such as campaign duration, number of levels or modes, or wanting a longer or more substantial game. A comment about playing for one session or not wanting to replay is replayability unless it explicitly describes the game''s total duration. Do not use for bugs that block progress, reused content, lack of variety, repetitive or boring gameplay, general product quality, or value.'
    when 'low_information' then 'Use only when the relevant review as a whole gives no specific reason or aspect. It can coexist with fun when a very brief review gives only general praise or dislike, such as ''pretty cool'' or ''pretty mid.'' Do not use it because one phrase is vague when another part of the review gives specific feedback.'
end
where tag_key in ('content_length', 'low_information');
