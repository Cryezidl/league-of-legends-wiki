-- Sources for the demo summaries:
-- https://universe.leagueoflegends.com/en_US/region/demacia/
-- https://universe.leagueoflegends.com/en_US/region/freljord/
-- https://universe.leagueoflegends.com/en_AU/story/champion/lux/
-- https://www.leagueoflegends.com/en-gb/news/dev/origins-sylas/
-- https://www.leagueoflegends.com/en-us/champions/ashe/
INSERT INTO articles (kind, slug, title, body, status)
VALUES
    ('region', 'demacia', 'Демасия', 'Королевство, возникшее вокруг убежища от магии.', 'published'),
    ('region', 'freljord', 'Фрельйорд', 'Северный край, где за влияние соперничают несколько племён.', 'published'),
    ('character', 'lux', 'Люкс', 'Люкс из семьи Краунгард скрывает свой дар управлять светом.', 'published'),
    ('character', 'sylas', 'Сайлас', 'Маг из Демасии, которого заключили в тюрьму искатели магов.', 'published'),
    ('character', 'ashe', 'Эш', 'Предводительница аваросанцев стремится объединить Фрельйорд.', 'published'),
    ('event', 'founding-of-demacia', 'Основание столицы Демасии',
     'После Рунических войн здесь возникло убежище для тех, кто искал защиты от магии.', 'published'),
    ('event', 'sylas-escape', 'Побег Сайласа',
     'Сайлас использовал магию Люкс, чтобы вырваться на свободу.', 'published'),
    ('event', 'demo-unpublished-event', 'Черновик события',
     'Эта запись нужна для демонстрации скрытого черновика.', 'draft')
ON CONFLICT (slug) DO NOTHING;

INSERT INTO articles (kind, slug, title, body, status, region_id)
SELECT 'location', 'great-city-of-demacia', 'Великий город Демасии',
       'Столица королевства, возведённая с использованием петрицита.', 'published', id
FROM articles WHERE slug = 'demacia'
ON CONFLICT (slug) DO NOTHING;

INSERT INTO article_relations (owner_article_id, target_article_id, kind, label)
SELECT owner.id, target.id, links.kind, links.label
FROM (VALUES
    ('lux', 'demacia', 'character_region', ''),
    ('sylas', 'demacia', 'character_region', ''),
    ('ashe', 'freljord', 'character_region', ''),
    ('lux', 'sylas', 'character_relationship', 'Люкс навещала Сайласа в заключении'),
    ('founding-of-demacia', 'great-city-of-demacia', 'event_location', ''),
    ('sylas-escape', 'great-city-of-demacia', 'event_location', ''),
    ('sylas-escape', 'lux', 'event_participation', ''),
    ('sylas-escape', 'sylas', 'event_participation', ''),
    ('demo-unpublished-event', 'lux', 'event_participation', ''),
    ('demo-unpublished-event', 'great-city-of-demacia', 'event_location', '')
) AS links (owner_slug, target_slug, kind, label)
JOIN articles owner ON owner.slug = links.owner_slug
JOIN articles target ON target.slug = links.target_slug
ON CONFLICT DO NOTHING;

-- The numbers set a relative order for this demo, with no claim about exact years.
INSERT INTO event_details (article_id, time_label, timeline_order)
SELECT a.id, events.time_label, events.timeline_order
FROM (VALUES
    ('founding-of-demacia', 'После Рунических войн', 10),
    ('sylas-escape', 'Во время восстания магов', 20),
    ('demo-unpublished-event', 'Время неизвестно', NULL)
) AS events (slug, time_label, timeline_order)
JOIN articles a USING (slug)
ON CONFLICT (article_id) DO NOTHING;

-- Coordinates are illustrative positions on the planned map.
INSERT INTO map_markers (article_id, x, y)
SELECT a.id, markers.x, markers.y
FROM (VALUES
    ('demacia', 0.29, 0.55),
    ('great-city-of-demacia', 0.25, 0.57),
    ('freljord', 0.43, 0.24)
) AS markers (slug, x, y)
JOIN articles a USING (slug)
ON CONFLICT (article_id) DO NOTHING;

INSERT INTO media (kind, title, source_url, youtube_video_id)
VALUES ('youtube', 'Warriors', 'https://www.youtube.com/watch?v=aR-KAldshAE', 'aR-KAldshAE')
ON CONFLICT (youtube_video_id) DO NOTHING;

INSERT INTO article_media (article_id, media_id, caption)
SELECT a.id, m.id, 'Синематик сезона 2020'
FROM articles a CROSS JOIN media m
WHERE a.slug IN ('lux', 'sylas') AND m.youtube_video_id = 'aR-KAldshAE'
ON CONFLICT DO NOTHING;
