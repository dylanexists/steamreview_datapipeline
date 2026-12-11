-- Narrow developer_support to reviews explicitly evaluating the dev team's
-- support of the game; retain historical tag assignments.
update public.review_tags
set description = 'Use only when the review explicitly mentions the developers or dev team and evaluates whether they are supporting the game well, such as through communication, responses to player reports, fixes, updates, or maintenance. A request or hope about what developers should do is not enough by itself. Do not infer poor developer support from a bug or missing feature unless the review connects it to the dev team''s support or inaction.'
where tag_key = 'developer_support';
