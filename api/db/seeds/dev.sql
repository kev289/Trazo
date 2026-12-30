-- Datos de ejemplo para desarrollo local (inventados, no son de ninguna empresa).
-- Se pueden correr varias veces: ON CONFLICT DO NOTHING no duplica nada.
--
--   psql "postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable" -f db/seeds/dev.sql
--
-- Mientras no exista el login, la API toma la organización del header X-Org-ID.
-- Usa este id: 00000000-0000-0000-0000-000000000001

INSERT INTO organizaciones (id, nombre)
VALUES ('00000000-0000-0000-0000-000000000001', 'Ferretería Demo')
ON CONFLICT DO NOTHING;

INSERT INTO sedes (id, org_id, nombre)
VALUES ('00000000-0000-0000-0000-0000000000a1', '00000000-0000-0000-0000-000000000001', 'Bodega principal')
ON CONFLICT DO NOTHING;

INSERT INTO categorias (id, org_id, nombre, esquema)
VALUES (
    '00000000-0000-0000-0000-0000000000c1',
    '00000000-0000-0000-0000-000000000001',
    'Tornillería',
    '[
      {"clave": "diametro_mm", "etiqueta": "Diámetro", "tipo": "numero", "requerido": true},
      {"clave": "largo_mm",    "etiqueta": "Largo",    "tipo": "numero", "requerido": true},
      {"clave": "rosca",       "etiqueta": "Rosca",    "tipo": "opcion", "opciones": ["normal", "inversa"]},
      {"clave": "cabeza",      "etiqueta": "Cabeza",   "tipo": "opcion", "opciones": ["hexagonal", "allen", "phillips", "plana"]}
    ]'
)
ON CONFLICT DO NOTHING;
