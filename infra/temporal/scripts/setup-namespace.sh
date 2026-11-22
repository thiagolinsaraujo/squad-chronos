#!/bin/sh
# Cria o namespace e os search attributes do contrato de acompanhamento (ADR 0005).
# Idempotente: o que já existe é mantido.
set -eu

NS="${TEMPORAL_NAMESPACE:-chronos-dev}"
ADDR="${TEMPORAL_ADDRESS:-temporal:7233}"
RETENTION="${TEMPORAL_RETENTION:-7d}"
ATTRS="Squad Pais Projeto Componente Story Etapa"

tentativas=0
until temporal operator cluster health --address "$ADDR" >/dev/null 2>&1; do
  tentativas=$((tentativas + 1))
  if [ "$tentativas" -ge 30 ]; then
    echo "servidor Temporal não ficou saudável" >&2
    exit 1
  fi
  sleep 5
done

if temporal operator namespace describe --address "$ADDR" -n "$NS" >/dev/null 2>&1; then
  echo "namespace $NS já existe"
else
  temporal operator namespace create --address "$ADDR" -n "$NS" --retention "$RETENTION"
  echo "namespace $NS criado"
fi

existentes=$(temporal operator search-attribute list --address "$ADDR" -n "$NS")
for attr in $ATTRS; do
  if printf '%s\n' "$existentes" | grep -qw "$attr"; then
    echo "search attribute $attr já existe"
  else
    temporal operator search-attribute create --address "$ADDR" -n "$NS" --name "$attr" --type Keyword
    echo "search attribute $attr criado"
  fi
done

echo "setup concluído"
