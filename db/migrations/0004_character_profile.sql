ALTER TABLE articles
ADD COLUMN IF NOT EXISTS character_profile jsonb
    CHECK (character_profile IS NULL OR (kind = 'character' AND jsonb_typeof(character_profile) = 'object'));
