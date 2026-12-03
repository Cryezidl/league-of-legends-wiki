\set ON_ERROR_STOP on
BEGIN;

\ir migrations/0001_init.sql
\ir migrations/0002_article_media_lookup.sql
\ir migrations/0003_auth.sql
\ir migrations/0004_character_profile.sql
\ir migrations/0005_character_profile_cleanup.sql
\ir migrations/0006_wiki_article_details.sql
\ir migrations/0007_model_media.sql
\ir catalog_demo.sql

COMMIT;
