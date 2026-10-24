# Workers

Cada subpasta é um worker Temporal independente, em qualquer SDK suportado.
O layout interno segue `docs/temporal/guia-temporal.md` (seção 5).

Para criar um worker, a story de implementação deve indicar:

- nome do worker e SDK (conforme ADR 0002);
- task queue(s) atendida(s);
- workflows e activities registrados (nomes são contrato).

| Worker | SDK | Task queue | Responsabilidade |
|---|---|---|---|
| _nenhum ainda_ | | | |
