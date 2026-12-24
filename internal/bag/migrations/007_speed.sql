-- PhotoBag schema v7: indexes that spare reading every original's page, or
-- every tag link's image, to count them.

-- The bag's statistics (count and total size), and finding unused originals.
CREATE INDEX blobs_size ON blobs(size);

-- Counting each tag's images, and those a pipeline tagged, from the index
-- alone.
DROP INDEX image_tags_tag;
CREATE INDEX image_tags_tag ON image_tags(tag_id, image_id, source);
