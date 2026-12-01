ALTER TABLE articles
    DROP CONSTRAINT articles_kind_check,
    ADD CONSTRAINT articles_kind_check CHECK (kind IN ('region', 'location', 'character', 'event', 'item')),
    ADD COLUMN IF NOT EXISTS region_details jsonb
        CHECK (region_details IS NULL OR (kind = 'region' AND jsonb_typeof(region_details) = 'object')),
    ADD COLUMN IF NOT EXISTS item_details jsonb
        CHECK (item_details IS NULL OR (kind = 'item' AND jsonb_typeof(item_details) = 'object')),
    ADD COLUMN IF NOT EXISTS event_references jsonb
        CHECK (event_references IS NULL OR (kind = 'event' AND jsonb_typeof(event_references) = 'array'));

ALTER TABLE article_relations
    DROP CONSTRAINT article_relations_kind_check,
    ADD CONSTRAINT article_relations_kind_check CHECK (kind IN (
        'character_region', 'character_relationship', 'event_participation', 'event_location',
        'region_representative', 'region_related_character', 'region_connection', 'event_region'
    ));

CREATE OR REPLACE VIEW published_article_regions AS
SELECT id AS article_id, id AS region_id
FROM published_articles WHERE kind = 'region'
UNION
SELECT location.id, region.id
FROM published_articles location
JOIN published_articles region ON region.id = location.region_id AND region.kind = 'region'
WHERE location.kind = 'location'
UNION
SELECT from_id, to_id
FROM published_relations WHERE kind IN ('character_region', 'event_region')
UNION
SELECT to_id, from_id
FROM published_relations WHERE kind = 'region_representative'
UNION
SELECT r.from_id, region.id
FROM published_relations r
JOIN published_articles location ON location.id = r.to_id AND location.kind = 'location'
JOIN published_articles region ON region.id = location.region_id AND region.kind = 'region'
WHERE r.kind = 'event_location';
