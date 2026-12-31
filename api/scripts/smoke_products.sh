#!/usr/bin/env bash
# Tries the products routes by hand with curl.
# Before: database up, migrations and db/seeds/dev.sql applied, and the API
# running in dev mode (TRAZO_DEV_MODE=true go run ./cmd/server).
# From api/: bash scripts/smoke_products.sh
set -euo pipefail

API="${API:-http://localhost:8080}"
ORG="00000000-0000-0000-0000-000000000001"   # the organization in db/seeds/dev.sql
CAT="00000000-0000-0000-0000-0000000000c1"   # the Fasteners category

# call METHOD PATH [BODY]: shows the HTTP status and the response.
call() {
  echo
  echo ">>> $1 $2"
  curl -s -w '\n<<< status %{http_code}\n' -X "$1" "$API$2" \
    -H "X-Org-ID: $ORG" -H "Content-Type: application/json" ${3:+-d "$3"}
}

SKU="SCR-M6-20-$RANDOM"   # a different SKU on each run so they do not collide

echo "== Create"
RESP=$(curl -s -X POST "$API/products" -H "X-Org-ID: $ORG" -H "Content-Type: application/json" -d "{
  \"category_id\": \"$CAT\",
  \"sku\": \"$SKU\",
  \"name\": \"Hex screw M6 x 20\",
  \"unit\": \"unit\",
  \"attributes\": {\"diameter_mm\": 6, \"length_mm\": 20, \"thread\": \"standard\", \"head\": \"hex\"},
  \"min_stock\": 50
}")
echo "$RESP"
ID=$(echo "$RESP" | sed -E 's/.*"id":"([^"]+)".*/\1/')

echo "== Read";        call GET "/products/$ID"
echo "== By code";     call GET "/products/code/$SKU"
echo "== List";        call GET "/products?limit=5"
echo "== Search with a typo"; call GET "/products?q=scew%20m6"
echo "== Update";      call PUT "/products/$ID" "{
  \"category_id\": \"$CAT\", \"sku\": \"$SKU\", \"name\": \"Galvanized hex screw M6 x 20\",
  \"unit\": \"unit\", \"attributes\": {\"diameter_mm\": 6, \"length_mm\": 20, \"thread\": \"reverse\"}, \"min_stock\": 80
}"

echo "== Expected errors"
call POST "/products" "{\"sku\": \"$SKU\", \"name\": \"Other\", \"unit\": \"unit\"}"          # 409 duplicate SKU
call POST "/products" "{\"category_id\": \"$CAT\", \"sku\": \"X-$RANDOM\", \"name\": \"No sizes\", \"unit\": \"unit\"}"  # 400 missing attributes
call GET  "/products/00000000-0000-0000-0000-000000000999"                                   # 404
