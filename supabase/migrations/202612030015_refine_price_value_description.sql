-- Clarify that price_value includes clear price-to-playtime value judgments.
update public.review_tags
set description = 'Whether the game feels worthwhile to buy or play, including explicit ''worth it'' or ''not worth it'' judgments and clear implied value comparisons, such as a stated price paired with very short playtime or limited content. A price mention alone is not enough.'
where tag_key = 'price_value';
