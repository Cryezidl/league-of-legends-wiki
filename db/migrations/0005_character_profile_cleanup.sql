-- Migrate facts still shown on the site and retain retired values for recovery.
WITH legacy AS (
    SELECT id, character_profile AS profile,
           ARRAY['aliases', 'alternate_names', 'equipment', 'origin', 'residence', 'partner',
                 'faction', 'other_names', 'pronouns', 'status', 'occupation', 'birth_region',
                 'current_region', 'family'] AS retired
    FROM articles
    WHERE kind = 'character'
), pending AS (
    SELECT *, CASE WHEN jsonb_typeof(profile->'connections') = 'array'
                   THEN profile->'connections' ELSE '[]' END AS connections
    FROM legacy WHERE profile ?| retired
), family_members AS (
    SELECT id, ord, btrim(pieces[1]) AS name,
           coalesce(nullif(btrim(array_to_string(pieces[2:], ', ')), ''), 'Семья') AS label
    FROM pending
    CROSS JOIN LATERAL regexp_split_to_table(
        coalesce(profile->>'family', ''),
        CASE WHEN strpos(coalesce(profile->>'family', ''), chr(10)) > 0
             THEN '\r?\n+' ELSE '(?<=\.)\s+(?=[A-ZА-ЯЁ])' END
    ) WITH ORDINALITY AS lines(line, ord)
    CROSS JOIN LATERAL (
        SELECT regexp_split_to_array(regexp_replace(btrim(line), '\.$', ''),
                                     '\s+[—–-]\s+|,\s+') AS pieces
    ) AS split
), new_connections AS (
    SELECT p.id, jsonb_agg(jsonb_build_object('name', f.name, 'label', f.label) ORDER BY f.ord) AS added
    FROM pending p
    JOIN family_members f ON f.id = p.id AND f.name <> ''
    WHERE NOT EXISTS (
        SELECT 1 FROM jsonb_array_elements(p.connections) AS existing
        WHERE lower((existing->>'name') COLLATE pg_catalog.pg_unicode_fast) = lower(f.name COLLATE pg_catalog.pg_unicode_fast)
    )
      AND NOT EXISTS (
        SELECT 1 FROM family_members earlier
        WHERE earlier.id = f.id AND earlier.ord < f.ord
          AND lower(earlier.name COLLATE pg_catalog.pg_unicode_fast) = lower(f.name COLLATE pg_catalog.pg_unicode_fast)
    )
    GROUP BY p.id
)
UPDATE articles a
SET character_profile =
    (p.profile - p.retired) ||
    CASE WHEN NOT p.profile ? 'statuses' AND nullif(btrim(p.profile->>'status'), '') IS NOT NULL
         THEN jsonb_build_object('statuses', jsonb_build_array(btrim(p.profile->>'status'))) ELSE '{}' END ||
    CASE WHEN NOT p.profile ? 'occupations' AND nullif(btrim(p.profile->>'occupation'), '') IS NOT NULL
         THEN jsonb_build_object('occupations', jsonb_build_array(btrim(p.profile->>'occupation'))) ELSE '{}' END ||
    CASE WHEN NOT p.profile ? 'regions' AND (p.profile ? 'birth_region' OR p.profile ? 'current_region')
         THEN jsonb_build_object('regions',
            CASE WHEN jsonb_typeof(p.profile->'birth_region') = 'object'
                 THEN jsonb_build_array(p.profile->'birth_region' || '{"label":"Регион рождения"}'::jsonb) ELSE '[]' END ||
            CASE WHEN jsonb_typeof(p.profile->'current_region') = 'object'
                 THEN jsonb_build_array(p.profile->'current_region' || '{"label":"Текущее положение"}'::jsonb) ELSE '[]' END
         ) ELSE '{}' END ||
    CASE WHEN c.added IS NOT NULL
         THEN jsonb_build_object('connections', p.connections || c.added) ELSE '{}' END ||
    jsonb_build_object('_legacy', coalesce(p.profile->'_legacy', '{}') || (
        SELECT jsonb_object_agg(old.key, old.value)
        FROM jsonb_each(p.profile) AS old
        WHERE old.key = ANY(p.retired)
    )),
    revision = a.revision + 1
FROM pending p LEFT JOIN new_connections c ON c.id = p.id
WHERE a.id = p.id AND a.character_profile = p.profile;
