UPDATE articles
SET character_profile = '{
    "full_name": "Люксанна Краунгард",
    "aliases": "Люкс",
    "titles": "Леди сияния",
    "species": "Человек",
    "origin": "Высокое Серебряное Озеро",
    "family": "Гарен, старший брат. Питер и Агата, родители. Тианна, тётя.",
    "occupation": "Демасийская волшебница",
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

-- Fill the new fields for the original demo profile without overwriting edits.
UPDATE articles
SET character_profile = '{
    "age": "21 год",
    "status": "Жива",
    "birth_region": {"name": "Демасия", "slug": "demacia"},
    "current_region": {"name": "Демасия", "slug": "demacia"},
    "nicknames": [{"name": "Огонёк", "giver": {"name": "Сайлас", "slug": "sylas"}}],
    "connections": [
        {"name": "Сайлас", "slug": "sylas", "label": "Люкс навещала его в заключении"},
        {"name": "Гарен", "slug": "garen", "label": "Брат"}
    ]
}'::jsonb || (character_profile - 'full_name') ||
    jsonb_build_object('full_name', 'Люкс Краунгард')
WHERE slug = 'lux' AND kind = 'character'
  AND character_profile->>'full_name' = 'Люксанна Краунгард'
  AND character_profile->>'aliases' = 'Люкс'
  AND NOT (character_profile ?| ARRAY['birth_region', 'current_region', 'nicknames', 'connections']);

UPDATE articles
SET character_profile = '{
    "titles": "Ледяная лучница",
    "species": "Ледорождённая",
    "equipment": "Лук из Истинного Льда",
    "origin": "Фрельйорд",
    "occupation": "Предводительница аваросанцев",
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
    "equipment": "Петрицитовые цепи",
    "origin": "Окраины Великого города Демасии",
    "occupation": "Вожак восстания магов",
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
