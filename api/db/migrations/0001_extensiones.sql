-- Extensiones que usa Trazo.
-- pg_trgm: búsqueda difusa por nombre o referencia ("guaya 2020" vs "gualla 2020").
-- vector: embeddings para búsqueda por significado (fase posterior).
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS vector;
