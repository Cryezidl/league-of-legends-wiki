UPDATE articles
SET character_profile = '{
    "full_name": "Люкс Краунгард",
    "titles": "Леди сияния",
    "species": "Человек",
    "age": "21 год",
    "statuses": ["Жива"],
    "occupations": ["Демасийская волшебница"],
    "regions": [
        {"name": "Демасия", "slug": "demacia", "label": "Регион рождения"},
        {"name": "Демасия", "slug": "demacia", "label": "Текущее положение"}
    ],
    "nicknames": [{"name": "Огонёк", "giver": {"name": "Сайлас", "slug": "sylas"}}],
    "connections": [
        {"name": "Сайлас", "slug": "sylas", "label": "Люкс навещала его в заключении"},
        {"name": "Гарен", "slug": "garen", "label": "Брат"},
        {"name": "Питер и Агата", "label": "родители"},
        {"name": "Тианна", "label": "тётя"}
    ],
    "traits": "Любознательная и оптимистичная. Хочет, чтобы Демасия стала справедливее к магам.",
    "abilities": [
        {"name": "Магия света", "description": "Управляет светом и может придавать ему форму."}
    ],
    "resources": [
        {"kind": "comic", "title": "Люкс", "url": "https://universe.leagueoflegends.com/en_US/comic/lux/issue-1/0/"},
        {"kind": "biography", "title": "Леди сияния", "url": "https://universe.leagueoflegends.com/en_AU/story/champion/lux/"},
        {"kind": "story", "title": "For Demacia", "url": "https://universe.leagueoflegends.com/en_US/story/for-demacia/"}
    ]
}'::jsonb
WHERE slug = 'lux' AND kind = 'character' AND character_profile IS NULL;

UPDATE articles
SET character_profile = '{
    "titles": "Ледяная лучница",
    "species": "Ледорождённая",
    "occupations": ["Предводительница аваросанцев"],
    "traits": "Стремится объединить Фрельйорд, хотя чувствует себя неуверенно в роли вождя.",
    "abilities": [{"name": "Магия Ледорождённых", "description": "Сила предков позволяет Эш владеть луком из Истинного Льда."}],
    "resources": [
        {"kind": "comic", "title": "Ashe: Warmother", "url": "https://universe.leagueoflegends.com/en_US/comic/ashewarmother/issue-1/0/"},
        {"kind": "biography", "title": "Ледяная лучница", "url": "https://universe.leagueoflegends.com/en_US/story/champion/ashe/"}
    ]
}'::jsonb
WHERE slug = 'ashe' AND kind = 'character' AND character_profile IS NULL;

UPDATE articles
SET character_profile = '{
    "titles": "Освобождённый",
    "species": "Человек",
    "occupations": ["Вожак восстания магов"],
    "abilities": [
        {"name": "Чувство магии", "description": "Может обнаруживать скрытые магические способности у других людей."},
        {"name": "Поглощение магии", "description": "Способен обратить чужую магию себе на пользу."}
    ],
    "resources": [
        {"kind": "comic", "title": "Люкс", "url": "https://universe.leagueoflegends.com/en_US/comic/lux/issue-1/0/"},
        {"kind": "biography", "title": "Освобождённый", "url": "https://universe.leagueoflegends.com/en_US/story/champion/sylas/"}
    ]
}'::jsonb
WHERE slug = 'sylas' AND kind = 'character' AND character_profile IS NULL;

-- Keep the existing sample event as an editable biography stage.
UPDATE articles
SET character_profile = jsonb_set(character_profile, '{biography}', '[{
    "title": "Побег Сайласа",
    "body": "Сайлас использовал магию Люкс, чтобы вырваться на свободу.",
    "event_slug": "sylas-escape"
}]'::jsonb)
WHERE slug IN ('lux', 'sylas') AND character_profile IS NOT NULL AND NOT character_profile ? 'biography'
  AND EXISTS (SELECT 1 FROM published_articles WHERE slug = 'sylas-escape' AND kind = 'event');
