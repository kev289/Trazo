-- Extensions used by Trazo.
-- pg_trgm: fuzzy search by name or reference ("guaya 2020" vs "gualla 2020").
-- vector: embeddings for search by meaning (later phase).
--
-- goose, the migration tool, reads the two markers below (Up and Down):
-- whatever comes after Up runs when the migration is applied, and whatever
-- comes after Down runs when it is rolled back.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS vector;

-- +goose Down
DROP EXTENSION IF EXISTS vector;
DROP EXTENSION IF EXISTS pg_trgm;
