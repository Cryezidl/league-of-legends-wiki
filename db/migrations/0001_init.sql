CREATE TABLE articles (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind text NOT NULL CHECK (kind IN ('region', 'location', 'character', 'event')),
    slug text NOT NULL UNIQUE CHECK (btrim(slug) <> ''),
    title text NOT NULL CHECK (btrim(title) <> ''),
    body text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'in_review', 'published')),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    review_note text NOT NULL DEFAULT '',
    region_id bigint REFERENCES articles (id),
    search_document tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('pg_catalog.russian', lower(title COLLATE pg_catalog.pg_unicode_fast)), 'A') ||
        setweight(to_tsvector('pg_catalog.russian', lower(replace(slug, '-', ' '))), 'B') ||
        setweight(to_tsvector('pg_catalog.russian', lower(body COLLATE pg_catalog.pg_unicode_fast)), 'C')
    ) STORED,
    CHECK (region_id IS NULL OR (kind = 'location' AND region_id <> id))
);

CREATE INDEX articles_published_search_idx ON articles USING gin (search_document)
    WHERE status = 'published';
CREATE INDEX articles_status_idx ON articles (status, id);
CREATE INDEX articles_region_idx ON articles (region_id) WHERE region_id IS NOT NULL;

CREATE TABLE article_relations (
    owner_article_id bigint NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
    target_article_id bigint NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN (
        'character_region', 'character_relationship', 'event_participation', 'event_location'
    )),
    label text NOT NULL DEFAULT '',
    PRIMARY KEY (owner_article_id, target_article_id, kind),
    CHECK (owner_article_id <> target_article_id)
);

CREATE INDEX article_relations_target_idx ON article_relations (target_article_id, kind);

CREATE TABLE event_details (
    article_id bigint PRIMARY KEY REFERENCES articles (id) ON DELETE CASCADE,
    time_label text NOT NULL DEFAULT '',
    timeline_order integer
);

CREATE TABLE map_markers (
    article_id bigint PRIMARY KEY REFERENCES articles (id) ON DELETE CASCADE,
    x double precision NOT NULL CHECK (x BETWEEN 0 AND 1),
    y double precision NOT NULL CHECK (y BETWEEN 0 AND 1)
);

CREATE TABLE media (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind text NOT NULL CHECK (kind IN ('image', 'youtube')),
    title text NOT NULL DEFAULT '',
    source_url text NOT NULL DEFAULT '',
    storage_key text UNIQUE,
    youtube_video_id text UNIQUE,
    CHECK (
        (kind = 'image' AND storage_key IS NOT NULL AND btrim(storage_key) <> '' AND youtube_video_id IS NULL)
        OR
        (kind = 'youtube' AND storage_key IS NULL AND youtube_video_id IS NOT NULL
            AND youtube_video_id ~ '^[A-Za-z0-9_-]{11}$')
    )
);

CREATE TABLE article_media (
    article_id bigint NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
    media_id bigint NOT NULL REFERENCES media (id),
    caption text NOT NULL DEFAULT '',
    position integer NOT NULL DEFAULT 0 CHECK (position >= 0),
    PRIMARY KEY (article_id, media_id)
);

CREATE VIEW published_articles AS
SELECT id, kind, slug, title, body, region_id, search_document
FROM articles
WHERE status = 'published';

-- Editors manage participation from the event. Readers see a character-to-event link.
CREATE VIEW published_relations AS
SELECT
    CASE WHEN r.kind = 'event_participation' THEN target.id ELSE owner.id END AS from_id,
    CASE WHEN r.kind = 'event_participation' THEN owner.id ELSE target.id END AS to_id,
    r.kind,
    r.label
FROM article_relations r
JOIN published_articles owner ON owner.id = r.owner_article_id
JOIN published_articles target ON target.id = r.target_article_id;

CREATE VIEW published_article_regions AS
SELECT id AS article_id, id AS region_id
FROM published_articles WHERE kind = 'region'
UNION
SELECT location.id, region.id
FROM published_articles location
JOIN published_articles region ON region.id = location.region_id AND region.kind = 'region'
WHERE location.kind = 'location'
UNION
SELECT from_id, to_id
FROM published_relations WHERE kind = 'character_region'
UNION
SELECT r.from_id, region.id
FROM published_relations r
JOIN published_articles location ON location.id = r.to_id AND location.kind = 'location'
JOIN published_articles region ON region.id = location.region_id AND region.kind = 'region'
WHERE r.kind = 'event_location';
