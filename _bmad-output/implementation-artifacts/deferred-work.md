# Deferred work

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Pacote fixado corrompido é trocado em silêncio pelo global do worker.
  evidence: Reproduzido com aprovado=true; pacotesDoProduto engole o erro de leitura. A 1.8 @AC-3 cobre pacote ausente, não corrompido.

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Erro de digitação em campo ou gate do perfil encolhe o plano e aprova.
  evidence: Reproduzido com gates_obrigatorio, comando testar_e2ee e opcional sem comando. Nenhuma história cobre.

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Componentes declarados não são conferidos contra o diff.
  evidence: CommitBase é ignorado com lista explícita. Coberto pela 1.7 @AC-2.

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Aprovar no limite integra mesmo com plano recusado.
  evidence: rodarStory vai de aprovar direto à integração. Coberto pela 1.9.

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Texto traduzido fica no payload e na pendência.
  evidence: i18n.T usa o idioma do worker; transportar código e argumentos exige mudar o contrato.

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Caminhos api e ./api passam como componentes distintos.
  evidence: Reproduzido com 12 gates na mesma pasta; perfil.Validar compara texto.
