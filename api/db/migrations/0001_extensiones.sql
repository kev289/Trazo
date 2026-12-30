-- Extensiones que usa Trazo.
-- pg_trgm: búsqueda difusa por nombre o referencia ("guaya 2020" vs "gualla 2020").
-- vector: embeddings para búsqueda por significado (fase posterior).
--
-- Las dos marcas de abajo (Up y Down) las lee goose, la herramienta de
-- migraciones: lo que va después de Up se corre al aplicar la migración y lo que
-- va después de Down se corre al deshacerla.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS vector;

-- +goose Down
DROP EXTENSION IF EXISTS vector;
DROP EXTENSION IF EXISTS pg_trgm;
