-- Expand tag descriptions to match the project's intended interpretation.
update public.review_tags
set description = case tag_key
    when 'co_op' then 'Feedback about playing with friends, teammates, or other people during a play session, including the quality of that shared experience or whether the game supports it. A passing mention of friends outside the play experience does not count.'
    when 'developer_support' then 'Use for explicit criticism or a statement of what the developers should or need to do, as well as evaluation of observed developer actions or inaction such as communication, responses to player reports, fixes, or maintenance. A hope or wish alone (for example, “I hope they add X”) is not developer_support; an explicit “the devs should fix X” is. Tag the underlying game aspect when supported.'
    when 'content_length' then 'Feedback about game length, the amount or scope of content, or what the overall game package includes, such as campaign duration, modes, endings, or whether the game feels substantial enough. Use polish for refinement and price_value for whether it is worth its price or worth buying or playing.'
    when 'price_value' then 'Whether the game feels worthwhile to buy or play, including explicit “worth it” or “not worth it” judgments and whether its price is fair for the experience. A price mention without a value judgment is not enough.'
end
where tag_key in ('co_op', 'developer_support', 'content_length', 'price_value');
