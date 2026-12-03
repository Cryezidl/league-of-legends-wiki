ALTER TABLE media
    DROP CONSTRAINT IF EXISTS media_kind_check,
    DROP CONSTRAINT IF EXISTS media_check,
    DROP CONSTRAINT IF EXISTS media_source_check,
    ADD CONSTRAINT media_kind_check CHECK (kind IN ('image', 'youtube', 'model')),
    ADD CONSTRAINT media_source_check CHECK (
        (kind IN ('image', 'model') AND storage_key IS NOT NULL AND btrim(storage_key) <> '' AND youtube_video_id IS NULL)
        OR
        (kind = 'youtube' AND storage_key IS NULL AND youtube_video_id IS NOT NULL
            AND youtube_video_id ~ '^[A-Za-z0-9_-]{11}$')
    );
