#!/bin/sh
# Cria e atualiza o schema do Temporal no Postgres. Idempotente: em bancos já
# criados, `create` e `setup-schema` são ignorados e `update-schema` aplica só o que falta.
set -eu

: "${POSTGRES_SEEDS:?POSTGRES_SEEDS é obrigatório}"
: "${POSTGRES_USER:?POSTGRES_USER é obrigatório}"
: "${SQL_PASSWORD:?SQL_PASSWORD é obrigatório}"
PORT="${DB_PORT:-5432}"

nc -z -w 10 "$POSTGRES_SEEDS" "$PORT"

sql() {
  temporal-sql-tool --plugin postgres12 --ep "$POSTGRES_SEEDS" -u "$POSTGRES_USER" -p "$PORT" "$@"
}

for db in temporal temporal_visibility; do
  case "$db" in
    temporal) dir=/etc/temporal/schema/postgresql/v12/temporal/versioned ;;
    temporal_visibility) dir=/etc/temporal/schema/postgresql/v12/visibility/versioned ;;
  esac
  sql --db "$db" create 2>/dev/null || echo "banco $db já existe"
  sql --db "$db" setup-schema -v 0.0 2>/dev/null || echo "schema de $db já inicializado"
  sql --db "$db" update-schema -d "$dir"
done

echo "schema pronto"
