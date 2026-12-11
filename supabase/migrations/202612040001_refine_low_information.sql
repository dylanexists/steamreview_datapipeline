-- Keep low_information for generic judgments only. A concrete game detail,
-- mechanic, character, event, sequence, outcome, or reason rules it out.
update public.review_tags
set description = 'Use only when the review gives a general judgment without naming any concrete game element, mechanic, character, event, sequence, outcome, or reason. If it mentions a specific part of the game or describes something that happened, do not use low_information, even if the explanation is brief or no other tag fits. It may coexist with fun only for a short general judgment without a concrete subject, such as ''pretty cool'' or ''pretty mid.'''
where tag_key = 'low_information';
