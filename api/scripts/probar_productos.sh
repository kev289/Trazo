#!/usr/bin/env bash
# Prueba a mano las rutas de productos con curl.
# Antes: base arriba, migraciones y db/seeds/dev.sql corridos, y la API
# corriendo (go run ./cmd/server). Desde api/: bash scripts/probar_productos.sh
set -euo pipefail

API="${API:-http://localhost:8080}"
ORG="00000000-0000-0000-0000-000000000001"   # la organización de db/seeds/dev.sql
CAT="00000000-0000-0000-0000-0000000000c1"   # la categoría Tornillería

# pedir MÉTODO RUTA [CUERPO]: muestra el estado HTTP y la respuesta.
pedir() {
  echo
  echo ">>> $1 $2"
  curl -s -w '\n<<< estado %{http_code}\n' -X "$1" "$API$2" \
    -H "X-Org-ID: $ORG" -H "Content-Type: application/json" ${3:+-d "$3"}
}

SKU="TOR-M6-20-$RANDOM"   # SKU distinto en cada corrida para no chocar

echo "== Crear"
RESP=$(curl -s -X POST "$API/productos" -H "X-Org-ID: $ORG" -H "Content-Type: application/json" -d "{
  \"categoria_id\": \"$CAT\",
  \"sku\": \"$SKU\",
  \"nombre\": \"Tornillo hexagonal M6 x 20\",
  \"unidad\": \"und\",
  \"atributos\": {\"diametro_mm\": 6, \"largo_mm\": 20, \"rosca\": \"normal\", \"cabeza\": \"hexagonal\"},
  \"stock_minimo\": 50
}")
echo "$RESP"
ID=$(echo "$RESP" | sed -E 's/.*"id":"([^"]+)".*/\1/')

echo "== Leer";        pedir GET "/productos/$ID"
echo "== Por código";  pedir GET "/productos/codigo/$SKU"
echo "== Listar";      pedir GET "/productos?limite=5"
echo "== Buscar con error de escritura"; pedir GET "/productos?q=tornilo%20m6"
echo "== Actualizar";  pedir PUT "/productos/$ID" "{
  \"categoria_id\": \"$CAT\", \"sku\": \"$SKU\", \"nombre\": \"Tornillo hexagonal M6 x 20 galvanizado\",
  \"unidad\": \"und\", \"atributos\": {\"diametro_mm\": 6, \"largo_mm\": 20, \"rosca\": \"inversa\"}, \"stock_minimo\": 80
}"

echo "== Errores esperados"
pedir POST "/productos" "{\"sku\": \"$SKU\", \"nombre\": \"Otro\", \"unidad\": \"und\"}"          # 409 SKU repetido
pedir POST "/productos" "{\"categoria_id\": \"$CAT\", \"sku\": \"X-$RANDOM\", \"nombre\": \"Sin medidas\", \"unidad\": \"und\"}"  # 400 faltan atributos
pedir GET  "/productos/00000000-0000-0000-0000-000000000999"                                      # 404
