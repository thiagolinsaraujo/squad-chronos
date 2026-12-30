// Painel da squad (ADR 0005). Cinco vistas sobre os dados locais:
//   Quadro: colunas por etapa (search attribute Etapa), Fluxo: indicadores calculados das execuções e métricas da fábrica,
//   Saúde: métricas do servidor Temporal e dos workers (SDK), IA e Qualidade: métricas chronos_* da fábrica.
//   Tudo o que é métrica vem do Prometheus por /api/metricas?grupo= (substitui o Grafana); o navegador nunca fala com o Prometheus.
// Sem bibliotecas: SVG e CSS. Todo texto vem de cfg.textos (catálogos em comum/i18n/locales).
(() => {
  'use strict';
  const cfg = JSON.parse(document.body.dataset.config);
  const t = (k, ...a) => { let s = cfg.textos[k] ?? k; a.forEach(v => { s = s.replace(/%[sd]/, v); }); return s; };
  const $ = id => document.getElementById(id);
  const el = (tag, cls, txt) => { const e = document.createElement(tag); if (cls) e.className = cls; if (txt !== undefined) e.textContent = txt; return e; };
  const NS = 'http://www.w3.org/2000/svg';
  const sv = (tag, attrs = {}) => { const e = document.createElementNS(NS, tag); for (const k in attrs) e.setAttribute(k, attrs[k]); return e; };
  const reduzido = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const guardar = (area, k, v) => { try { area().setItem('chronos.' + k, v); } catch { /* armazenamento indisponível */ } };
  const recuperar = (area, k, padrao) => { try { const v = area().getItem('chronos.' + k); return v === null ? padrao : v; } catch { return padrao; } };
  const sessao = () => sessionStorage, local = () => localStorage;

  // ───────── Formatação ─────────
  const nf1 = new Intl.NumberFormat(cfg.idioma, { maximumFractionDigits: 1 });
  const nf2 = new Intl.NumberFormat(cfg.idioma, { maximumFractionDigits: 2 });
  const nfc = new Intl.NumberFormat(cfg.idioma, { notation: 'compact', maximumFractionDigits: 1 });
  const pct = new Intl.NumberFormat(cfg.idioma, { style: 'percent', maximumFractionDigits: 0 });
  const usd = [2, 4].map(d => new Intl.NumberFormat(cfg.idioma, { style: 'currency', currency: 'USD', minimumFractionDigits: 2, maximumFractionDigits: d }));
  const usdc = new Intl.NumberFormat(cfg.idioma, { style: 'currency', currency: 'USD', notation: 'compact', maximumFractionDigits: 1 });
  const rtf = new Intl.RelativeTimeFormat(cfg.idioma, { numeric: 'auto' });
  function fmt(v, u) {
    if (v == null || !Number.isFinite(v)) return '—';
    if (u === 's' && Math.abs(v) >= 86400) return nf1.format(v / 86400) + ' d';
    if (u === 's' && Math.abs(v) >= 3600) return nf1.format(v / 3600) + ' h';
    if (u === 's') return v < 1 ? nf1.format(v * 1000 < 10 ? v * 1000 : Math.round(v * 1000)) + ' ms' : nf2.format(v) + ' s';
    if (u === 'rps') return (Math.abs(v) >= 1000 ? nfc.format(v) : (Math.abs(v) < 10 ? nf2 : nf1).format(v)) + '/s';
    if (u === 'usd') return Math.abs(v) >= 10000 ? usdc.format(v) : usd[v !== 0 && Math.abs(v) < 0.01 ? 1 : 0].format(v);
    if (u === 'pct') return pct.format(v);
    if (u === 'B') { const k = ['B', 'KB', 'MB', 'GB']; let i = 0, x = v; while (Math.abs(x) >= 1024 && i < k.length - 1) { x /= 1024; i++; } return nf1.format(x) + ' ' + k[i]; }
    return Math.abs(v) >= 10000 ? nfc.format(v) : nf1.format(v);
  }
  const partes = (v, u) => { const s = fmt(v, u); const m = s.match(/^(.*?)\s?(ms|s|h|d|\/s|B|KB|MB|GB|%)$/); return m ? [m[1], m[2]] : [s, '']; };
  function desde(d) {
    const s = (new Date(d) - Date.now()) / 1000, abs = Math.abs(s);
    if (abs < 60) return rtf.format(Math.round(s), 'second');
    if (abs < 3600) return rtf.format(Math.round(s / 60), 'minute');
    if (abs < 86400) return rtf.format(Math.round(s / 3600), 'hour');
    return rtf.format(Math.round(s / 86400), 'day');
  }
  function duracao(ms) {
    const m = Math.round(ms / 60000);
    if (m < 60) return [String(Math.max(m, 1)), 'min'];
    const h = m / 60;
    if (h < 48) return [nf1.format(h), 'h'];
    return [nf1.format(h / 24), 'd'];
  }
  const fData = (span, passo) => new Intl.DateTimeFormat(cfg.idioma, span > 36 * 3600 ? { day: '2-digit', month: 'short' } : (passo < 60 ? { hour: '2-digit', minute: '2-digit', second: '2-digit' } : { hour: '2-digit', minute: '2-digit' }));
  const fCompleta = passo => new Intl.DateTimeFormat(cfg.idioma, passo >= 86400 ? { dateStyle: 'medium' } : { dateStyle: 'medium', timeStyle: passo < 60 ? 'medium' : 'short' });

  // ───────── Cores: seguem a entidade, nunca a posição ─────────
  const CORES_FIXAS = {
    s_completed: '--bom', s_failed: '--critico', s_timed_out: '--serio', s_terminated: '--atencao', s_canceled: '--neutro',
    outras: '--c-outras', s_backlog: '--c1', s_p95: '--c1', s_erros: '--c1', f_concluidas: '--c1',
    s_sem_worker: '--c1', s_timeouts: '--c1', s_p99: '--c1', s_verde: '--bom', s_vermelho: '--critico',
  };
  const ORDEM_FIXA = ['s_completed', 's_failed', 's_timed_out', 's_terminated', 's_canceled'];
  const slots = new Map(); // por gráfico: chave → slot categórico, estável entre atualizações
  function cor(grafico, chave) {
    if (CORES_FIXAS[chave]) return `var(${CORES_FIXAS[chave]})`;
    if (!slots.has(grafico)) slots.set(grafico, new Map());
    const m = slots.get(grafico);
    if (!m.has(chave)) m.set(chave, m.size < 8 ? m.size + 1 : 0);
    const n = m.get(chave);
    return n ? `var(--c${n})` : 'var(--c-outras)';
  }
  // Códigos fabrica.motivo.* nos rótulos (ex.: o motivo de uma pendência) aparecem traduzidos.
  const traduzirRotulo = v => (cfg.motivos && Object.hasOwn(cfg.motivos, v)) ? cfg.motivos[v] : v;
  const nomeSerie = s => s.outras ? t('outras') : s.nome ? s.nome.split(' · ').map(traduzirRotulo).join(' · ') : t(s.chave);

  // ───────── Tooltip único ─────────
  const dica = $('dica');
  function mostrarDica(x, y, titulo, linhas) {
    dica.replaceChildren();
    if (titulo) dica.append(el('div', 'd-titulo', titulo));
    for (const l of linhas) {
      const r = el('div', 'd-linha' + (l.foco ? ' foco' : ''));
      const k = el('span', 'd-chave'); k.style.background = l.cor || 'transparent';
      r.append(k, el('span', 'd-nome', l.nome), el('span', 'd-valor', l.valor));
      dica.append(r);
    }
    dica.hidden = false;
    const w = dica.offsetWidth, h = dica.offsetHeight;
    let left = x + 14, top = y + 14;
    if (left + w > innerWidth - 8) left = x - w - 14;
    if (top + h > innerHeight - 8) top = y - h - 14;
    dica.style.left = Math.max(8, left) + 'px'; dica.style.top = Math.max(8, top) + 'px';
  }
  const esconderDica = () => { dica.hidden = true; };

  // ───────── Escalas ─────────
  // Em bytes, a escala usa potências de 1024 para que as marcas caiam em valores redondos de KB, MB e GB.
  function escalaY(max, unidade, n = 4) {
    if (!(max > 0)) max = 1;
    if (unidade === 'B' && max >= 1024) { const k = 1024 ** Math.min(3, Math.floor(Math.log(max) / Math.log(1024))); const e = escalaY(max / k, '', n); return { topo: e.topo * k, marcas: e.marcas.map(v => v * k) }; }
    const bruto = max / n, mag = 10 ** Math.floor(Math.log10(bruto)), norm = bruto / mag;
    const passo = (norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 2.5 ? 2.5 : norm <= 5 ? 5 : 10) * mag;
    const topo = Math.ceil(max / passo - 1e-9) * passo, marcas = [];
    for (let i = 0; i * passo <= topo + passo / 2; i++) marcas.push(+(i * passo).toPrecision(12));
    return { topo, marcas };
  }
  const PASSOS_X = [60, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400, 172800, 604800];
  function marcasX(inicio, fim, largura) {
    const alvo = Math.max(2, Math.floor(largura / 96)), span = fim - inicio;
    const passo = PASSOS_X.find(p => span / p <= alvo) || PASSOS_X[PASSOS_X.length - 1];
    const off = -new Date(inicio * 1000).getTimezoneOffset() * 60, out = [];
    for (let v = Math.ceil((inicio + off) / passo) * passo - off; v <= fim; v += passo) out.push(v);
    return out;
  }
  const topoArredondado = (x, y, w, h, r) => {
    r = Math.min(r, w / 2, h);
    return `M${x},${y + h}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${y + h}Z`;
  };

  // ───────── Gráfico no tempo: linhas ou colunas empilhadas ─────────
  const sincronizados = new Set();
  class GraficoTempo {
    constructor(host, { id, unidade, forma, titulo, zoom, sincronizar, aoZoom }) {
      Object.assign(this, { id, unidade, forma, titulo, zoom, aoZoom, ocultas: new Set(), dados: null, foco: null, idx: -1 });
      this.caixa = el('div', 'grafico' + (zoom ? '' : ' estatico'));
      this.svg = sv('svg', { role: 'img', tabindex: '0', 'aria-label': titulo });
      this.caixa.append(this.svg);
      this.legenda = el('div', 'legenda');
      host.append(this.caixa, this.legenda);
      if (sincronizar) sincronizados.add(this);
      new ResizeObserver(() => { cancelAnimationFrame(this.raf); this.raf = requestAnimationFrame(() => this.desenhar()); }).observe(this.caixa);
      this.eventos();
    }
    atualizar(dados) {
      const ordem = s => { const i = ORDEM_FIXA.indexOf(s.chave); return i < 0 ? 99 : i; };
      dados.series = [...dados.series].sort((a, b) => ordem(a) - ordem(b) || (a.outras - b.outras));
      dados.series.forEach(s => cor(this.id, s.chave));
      this.dados = dados;
      const tempos = new Set();
      dados.series.forEach(s => s.pontos.forEach(p => tempos.add(p[0])));
      this.tempos = [...tempos].sort((a, b) => a - b);
      this.mapas = new Map(dados.series.map(s => [s.chave, new Map(s.pontos.map(p => [p[0], p[1]]))]));
      this.desenharLegenda();
      this.desenhar();
    }
    visiveis() { return this.dados ? this.dados.series.filter(s => !this.ocultas.has(s.chave)) : []; }
    desenharLegenda() {
      const ss = this.dados.series;
      this.legenda.replaceChildren();
      this.legenda.hidden = ss.length < 2;
      for (const s of ss) {
        const b = el('button');
        b.type = 'button'; b.setAttribute('aria-pressed', String(!this.ocultas.has(s.chave)));
        const k = el('span', 'chave' + (this.forma === 'colunas' ? ' ret' : '')); k.style.background = cor(this.id, s.chave);
        b.append(k, el('span', 'nome', nomeSerie(s)));
        b.title = nomeSerie(s);
        b.addEventListener('click', ev => {
          const isolar = ev.altKey || ev.metaKey;
          if (isolar) { this.ocultas = new Set(ss.map(x => x.chave).filter(c => c !== s.chave)); }
          else if (this.ocultas.has(s.chave)) this.ocultas.delete(s.chave);
          else if (ss.length - this.ocultas.size > 1) this.ocultas.add(s.chave);
          else this.ocultas.clear();
          this.desenharLegenda(); this.desenhar();
        });
        b.addEventListener('dblclick', () => {
          const sozinha = this.ocultas.size === ss.length - 1 && !this.ocultas.has(s.chave);
          this.ocultas = sozinha ? new Set() : new Set(ss.map(x => x.chave).filter(c => c !== s.chave));
          this.desenharLegenda(); this.desenhar();
        });
        b.addEventListener('pointerenter', () => this.destacar(s.chave));
        b.addEventListener('pointerleave', () => this.destacar(null));
        this.legenda.append(b);
      }
    }
    destacar(chave) {
      this.foco = chave;
      this.caixa.classList.toggle('com-foco', !!chave);
      this.svg.querySelectorAll('[data-chave]').forEach(n => n.classList.toggle('foco', n.dataset.chave === chave));
    }
    desenhar() {
      const W = this.caixa.clientWidth, H = this.caixa.clientHeight;
      this.svg.replaceChildren();
      this.caixa.querySelector('.vazio-g')?.remove();
      if (!this.dados || !W) return;
      const { inicio, fim, passo } = this.dados, vis = this.visiveis();
      this.svg.setAttribute('viewBox', `0 0 ${W} ${H}`);
      let max = 0;
      if (this.forma === 'colunas') this.tempos.forEach(tm => { let s = 0; vis.forEach(x => { s += this.mapas.get(x.chave).get(tm) || 0; }); max = Math.max(max, s); });
      else vis.forEach(x => x.pontos.forEach(p => { max = Math.max(max, p[1]); }));
      const { topo, marcas } = escalaY(max, this.unidade);
      const rotY = marcas.map(v => fmt(v, this.unidade));
      const ml = Math.max(...rotY.map(s => s.length)) * 6.4 + 12, mr = 8, mt = 8, mb = 22;
      const pw = Math.max(10, W - ml - mr), ph = Math.max(10, H - mt - mb);
      const x = tm => ml + (tm - inicio) / Math.max(1, fim - inicio) * pw;
      const y = v => mt + ph - v / topo * ph;
      Object.assign(this, { x, y, ml, mt, pw, ph });

      const g = sv('g');
      marcas.forEach((v, i) => {
        const yy = Math.round(y(v)) + .5;
        g.append(sv('line', { class: i ? 'grade-l' : 'base-l', x1: ml, x2: ml + pw, y1: yy, y2: yy }));
        const tx = sv('text', { x: ml - 8, y: yy + 3.5, 'text-anchor': 'end' }); tx.textContent = rotY[i]; g.append(tx);
      });
      const fx = fData(fim - inicio, passo);
      marcasX(inicio, fim, pw).forEach(tm => {
        const tx = sv('text', { x: x(tm), y: H - 6, 'text-anchor': 'middle' }); tx.textContent = fx.format(tm * 1000); g.append(tx);
      });
      this.svg.append(g);

      if (!this.tempos.length) {
        const v = el('div', 'vazio-g', t('sem_dados')); this.caixa.append(v);
      } else if (this.forma === 'colunas') {
        const n = Math.max(1, (fim - inicio) / passo);
        const larg = Math.max(1.5, Math.min(24, pw / n - 2));
        const gc = sv('g');
        this.tempos.forEach(tm => {
          let base = 0;
          const pilha = vis.map(s => [s, this.mapas.get(s.chave).get(tm) || 0]).filter(p => p[1] > 0);
          pilha.forEach(([s, v], i) => {
            const y0 = y(base), y1 = y(base + v), topoSeg = i === pilha.length - 1;
            const h = Math.max(0, y0 - y1 - (i ? 2 : 0));
            const cx = x(tm) - larg / 2;
            const forma = topoSeg ? sv('path', { d: topoArredondado(cx, y1, larg, h, 4) }) : sv('rect', { x: cx, y: y1, width: larg, height: h });
            forma.setAttribute('class', 'coluna-s'); forma.dataset.chave = s.chave; forma.style.fill = cor(this.id, s.chave);
            gc.append(forma); base += v;
          });
        });
        this.svg.append(gc);
      } else {
        const gl = sv('g'), comArea = vis.length <= 2;
        vis.forEach(s => {
          let d = '', a = '', ant = null, inicioTrecho = null;
          for (const [tm, v] of s.pontos) {
            const px = x(tm).toFixed(1), py = y(v).toFixed(1);
            const quebra = ant === null || tm - ant > passo * 1.5;
            if (quebra && inicioTrecho !== null && comArea) a += `V${y(0)}H${inicioTrecho}Z`;
            if (quebra) { d += `M${px},${py}`; if (comArea) { a += `M${px},${y(0)}V${py}`; inicioTrecho = px; } }
            else { d += `L${px},${py}`; if (comArea) a += `L${px},${py}`; }
            ant = tm;
          }
          if (comArea && inicioTrecho !== null) {
            a += `V${y(0)}H${inicioTrecho}Z`;
            const ar = sv('path', { class: 'area', d: a }); ar.dataset.chave = s.chave; ar.style.fill = cor(this.id, s.chave); gl.append(ar);
          }
          const ln = sv('path', { class: 'linha', d }); ln.dataset.chave = s.chave; ln.style.stroke = cor(this.id, s.chave); gl.append(ln);
          if (s.pontos.length === 1) { const p = s.pontos[0]; const c = sv('circle', { cx: x(p[0]), cy: y(p[1]), r: 4, class: 'ponto-m' }); c.style.fill = cor(this.id, s.chave); gl.append(c); }
        });
        this.svg.append(gl);
      }
      this.camadaMira = sv('g'); this.svg.append(this.camadaMira);
      this.alvo = sv('rect', { class: 'alvo', x: ml, y: mt, width: pw, height: ph }); this.svg.append(this.alvo);
      if (this.foco) this.destacar(this.foco);
    }
    indiceEm(px) {
      if (!this.tempos?.length) return -1;
      const tm = this.dados.inicio + (px - this.ml) / this.pw * (this.dados.fim - this.dados.inicio);
      let lo = 0, hi = this.tempos.length - 1;
      while (hi - lo > 1) { const m = (lo + hi) >> 1; if (this.tempos[m] < tm) lo = m; else hi = m; }
      return Math.abs(this.tempos[lo] - tm) <= Math.abs(this.tempos[hi] - tm) ? lo : hi;
    }
    mira(idx, comPontos) {
      if (!this.camadaMira) return; // gráfico de uma vista que ainda não foi desenhada
      this.camadaMira.replaceChildren();
      if (idx < 0 || !this.tempos?.[idx]) return;
      const tm = this.tempos[idx], xx = Math.round(this.x(tm)) + .5;
      if (this.forma === 'colunas') {
        const n = Math.max(1, (this.dados.fim - this.dados.inicio) / this.dados.passo);
        const larg = Math.max(1.5, Math.min(24, this.pw / n - 2));
        let soma = 0; this.visiveis().forEach(s => { soma += this.mapas.get(s.chave).get(tm) || 0; });
        if (soma > 0) this.camadaMira.append(sv('rect', { class: 'marca-hover', x: this.x(tm) - larg / 2 - 2, y: this.y(soma) - 2, width: larg + 4, height: this.y(0) - this.y(soma) + 2, rx: 5 }));
        else this.camadaMira.append(sv('line', { class: 'mira', x1: xx, x2: xx, y1: this.mt, y2: this.mt + this.ph }));
        return;
      }
      this.camadaMira.append(sv('line', { class: 'mira', x1: xx, x2: xx, y1: this.mt, y2: this.mt + this.ph }));
      if (comPontos) this.visiveis().forEach(s => {
        const v = this.mapas.get(s.chave).get(tm);
        if (v === undefined) return;
        const c = sv('circle', { class: 'ponto-m', cx: this.x(tm), cy: this.y(v), r: 4 }); c.style.fill = cor(this.id, s.chave);
        this.camadaMira.append(c);
      });
    }
    leitura(idx, py, cx, cy) {
      const tm = this.tempos[idx];
      const linhas = this.visiveis().map(s => ({ s, v: this.mapas.get(s.chave).get(tm) })).filter(l => l.v !== undefined);
      let perto = null;
      if (py !== null && this.forma === 'linha') {
        let melhor = Infinity;
        linhas.forEach(l => { const d = Math.abs(this.y(l.v) - py); if (d < melhor && d < 24) { melhor = d; perto = l.s.chave; } });
      }
      this.destacar(perto);
      const ordenadas = this.forma === 'colunas' ? linhas.reverse() : linhas.sort((a, b) => b.v - a.v);
      if (this.forma === 'colunas' && ordenadas.length > 1) {
        const total = ordenadas.reduce((acc, l) => acc + l.v, 0);
        ordenadas.push({ s: { chave: '_total', nome: 'Σ' }, v: total, total: true });
      }
      mostrarDica(cx, cy, fCompleta(this.dados.passo).format(tm * 1000), ordenadas.map(l => ({
        cor: l.total ? '' : cor(this.id, l.s.chave), nome: l.total ? 'Σ' : nomeSerie(l.s), valor: fmt(l.v, this.unidade), foco: l.s.chave === perto,
      })));
    }
    eventos() {
      let arraste = null;
      const local = ev => { const r = this.svg.getBoundingClientRect(); return [ev.clientX - r.left, ev.clientY - r.top]; };
      this.svg.addEventListener('pointermove', ev => {
        if (!this.alvo) return;
        const [px, py] = local(ev);
        if (arraste) {
          const a = Math.max(this.ml, Math.min(arraste.x0, px)), b = Math.min(this.ml + this.pw, Math.max(arraste.x0, px));
          arraste.sel.setAttribute('x', a); arraste.sel.setAttribute('width', Math.max(0, b - a));
          esconderDica(); return;
        }
        if (px < this.ml || px > this.ml + this.pw || py < this.mt || py > this.mt + this.ph) { this.sair(); return; }
        const idx = this.indiceEm(px); this.idx = idx;
        this.mira(idx, true); this.leitura(idx, py, ev.clientX, ev.clientY);
        sincronizados.forEach(g => { if (g !== this && g.dados) g.mira(g.indicePorTempo(this.tempos[idx]), false); });
      });
      this.svg.addEventListener('pointerleave', () => { if (!arraste) this.sair(); });
      if (this.zoom) {
        this.svg.addEventListener('pointerdown', ev => {
          if (ev.button !== 0 || !this.alvo) return;
          const [px, py] = local(ev);
          if (px < this.ml || px > this.ml + this.pw || py < this.mt || py > this.mt + this.ph) return;
          const sel = sv('rect', { class: 'selecao', x: px, y: this.mt, width: 0, height: this.ph, rx: 3 });
          this.svg.append(sel); arraste = { x0: px, sel };
          this.svg.setPointerCapture(ev.pointerId);
        });
        const soltar = ev => {
          if (!arraste) return;
          const [px] = local(ev), a = Math.min(arraste.x0, px), b = Math.max(arraste.x0, px);
          arraste.sel.remove(); arraste = null;
          if (b - a > 8) {
            const tm = v => Math.round(this.dados.inicio + (Math.max(this.ml, Math.min(this.ml + this.pw, v)) - this.ml) / this.pw * (this.dados.fim - this.dados.inicio));
            this.sair(); this.aoZoom?.(tm(a), tm(b));
          }
        };
        this.svg.addEventListener('pointerup', soltar);
        this.svg.addEventListener('pointercancel', () => { arraste?.sel.remove(); arraste = null; });
      }
      this.svg.addEventListener('keydown', ev => {
        if (!this.tempos?.length) return;
        if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(ev.key)) { if (ev.key === 'Escape') this.sair(); return; }
        ev.preventDefault();
        const n = this.tempos.length;
        this.idx = ev.key === 'Home' ? 0 : ev.key === 'End' ? n - 1 : Math.max(0, Math.min(n - 1, (this.idx < 0 ? n - 1 : this.idx) + (ev.key === 'ArrowLeft' ? -1 : 1)));
        const r = this.svg.getBoundingClientRect();
        this.mira(this.idx, true); this.leitura(this.idx, null, r.left + this.x(this.tempos[this.idx]), r.top + this.mt + 8);
      });
      this.svg.addEventListener('focus', () => { if (this.tempos?.length && this.idx < 0 && this.svg.matches(':focus-visible')) this.svg.dispatchEvent(new KeyboardEvent('keydown', { key: 'End' })); });
      this.svg.addEventListener('blur', () => this.sair());
    }
    indicePorTempo(tm) {
      if (!this.tempos?.length || tm === undefined) return -1;
      return this.indiceEm(this.ml + (tm - this.dados.inicio) / Math.max(1, this.dados.fim - this.dados.inicio) * this.pw);
    }
    sair() {
      this.camadaMira?.replaceChildren(); esconderDica(); this.destacar(null); this.idx = -1;
      sincronizados.forEach(g => { if (g !== this) g.camadaMira?.replaceChildren(); });
    }
  }

  // Tabela equivalente ao gráfico (o tooltip nunca é o único caminho até um valor).
  function tabelaSeries(dados, unidade) {
    const tab = el('table'), cab = el('tr');
    cab.append(el('th', '', t('col_instante')));
    dados.series.forEach(s => cab.append(el('th', 'num', nomeSerie(s))));
    const th = el('thead'); th.append(cab); tab.append(th);
    const tempos = [...new Set(dados.series.flatMap(s => s.pontos.map(p => p[0])))].sort((a, b) => b - a);
    const mapas = dados.series.map(s => new Map(s.pontos.map(p => [p[0], p[1]])));
    const f = fCompleta(dados.passo), tb = el('tbody');
    tempos.forEach(tm => {
      const tr = el('tr'); tr.append(el('td', '', f.format(tm * 1000)));
      mapas.forEach(m => tr.append(el('td', 'num', m.has(tm) ? fmt(m.get(tm), unidade) : '—')));
      tb.append(tr);
    });
    tab.append(tb);
    return tab;
  }

  // ───────── Cartão de gráfico ─────────
  const ICONES = {
    expandir: 'M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5',
    recolher: 'M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5',
    atualizar: 'M20 11a8 8 0 1 0-2.3 5.7M20 5v6h-6',
    auto: 'M12 3a9 9 0 1 0 0 18zM12 3a9 9 0 0 1 0 18',
    claro: 'M12 4V2M12 22v-2M4 12H2M22 12h-2M5.6 5.6 4.2 4.2M19.8 19.8l-1.4-1.4M5.6 18.4l-1.4 1.4M19.8 4.2l-1.4 1.4M12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8z',
    escuro: 'M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z',
    externo: 'M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5',
    teclado: 'M3 7h18v10H3zM7 11h.01M11 11h.01M15 11h.01M8 14h8',
  };
  function icone(nome) { const s = sv('svg', { viewBox: '0 0 24 24', 'aria-hidden': 'true' }); s.append(sv('path', { d: ICONES[nome] })); return s; }
  function botao(cls, rotulo, nomeIcone, aoClicar) {
    const b = el('button', 'btn ' + cls); b.type = 'button';
    if (nomeIcone) b.append(icone(nomeIcone));
    if (cls.includes('icone')) { b.setAttribute('aria-label', rotulo); b.title = rotulo; } else b.append(document.createTextNode(rotulo));
    if (aoClicar) b.addEventListener('click', aoClicar);
    return b;
  }
  function cartao(id, titulo, desc, { tabela } = {}) {
    const c = el('article', 'card'); c.id = 'card-' + id;
    const topo = el('div', 'card-topo'), txt = el('div');
    txt.append(el('h3', '', titulo)); if (desc) txt.append(el('p', '', desc));
    const acoes = el('div', 'card-acoes');
    const selo = el('span', 'chip demo', t('dados_exemplo')); selo.hidden = true;
    const exp = botao('icone', t('expandir'), 'expandir', () => {
      const cheio = c.classList.toggle('cheio');
      exp.replaceChildren(icone(cheio ? 'recolher' : 'expandir'));
      exp.title = t(cheio ? 'recolher' : 'expandir'); exp.setAttribute('aria-label', exp.title);
      guardar(sessao, 'cheio.' + id, cheio ? '1' : '0');
      if (cheio && !reduzido) c.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    });
    acoes.append(selo, exp);
    topo.append(txt, acoes);
    const corpo = el('div', 'card-corpo');
    const erro = el('div', 'card-erro'); erro.hidden = true;
    c.append(topo, corpo, erro);
    let det = null, wrap = null;
    if (tabela) {
      det = el('details'); const sum = el('summary', '', t('ver_tabela')); wrap = el('div', 'tabela-wrap');
      det.append(sum, wrap); c.append(det);
      det.addEventListener('toggle', () => { if (det.open) wrap.replaceChildren(tabela()); });
    }
    if (recuperar(sessao, 'cheio.' + id, '0') === '1') { c.classList.add('cheio'); exp.replaceChildren(icone('recolher')); }
    return { c, corpo, erro, renovarTabela: () => { if (det?.open) wrap.replaceChildren(tabela()); },
      marcarDemo: demo => { selo.hidden = !demo; c.classList.toggle('demo', demo); } };
  }

  // Barras horizontais em CSS: um segmento por parte, rótulo à esquerda e total à direita.
  function barras(host, linhas, { aoClicar } = {}) {
    host.replaceChildren();
    const max = Math.max(1, ...linhas.map(l => l.partes.reduce((a, p) => a + p.v, 0)));
    const lista = el('div', 'barras');
    for (const l of linhas) {
      const total = l.partes.reduce((a, p) => a + p.v, 0);
      const r = el(aoClicar ? 'button' : 'div', 'barra' + (total ? '' : ' zero'));
      if (aoClicar) { r.type = 'button'; r.addEventListener('click', () => aoClicar(l)); }
      const trilho = el('div', 'b-trilho');
      l.partes.filter(p => p.v > 0).forEach(p => {
        const seg = el('span', 'b-seg'); seg.style.width = `calc(${(p.v / max) * 100}% - 2px)`; seg.style.background = p.cor;
        seg.addEventListener('pointermove', ev => mostrarDica(ev.clientX, ev.clientY, l.rotulo, [{ cor: p.cor, nome: p.nome, valor: `${nf1.format(p.v)} · ${pct.format(p.v / total)}` }]));
        seg.addEventListener('pointerleave', esconderDica);
        trilho.append(seg);
      });
      r.setAttribute('aria-label', `${l.rotulo}: ${l.partes.map(p => `${p.nome} ${p.v}`).join(', ')}`);
      r.append(el('span', 'b-rot', l.rotulo), trilho, el('span', 'b-val', nf1.format(total)));
      lista.append(r);
    }
    host.append(lista);
  }
  function legendaFixa(itens) {
    const lg = el('div', 'legenda');
    itens.forEach(([nome, c]) => { const s = el('span', 'item'); const k = el('span', 'chave ret'); k.style.background = c; s.append(k, el('span', 'nome', nome)); lg.append(s); });
    return lg;
  }
  function sparkline(pontos) {
    const s = sv('svg', { class: 'spark', viewBox: '0 0 100 38', preserveAspectRatio: 'none', 'aria-hidden': 'true' });
    if (!pontos || pontos.length < 2) return s;
    const t0 = pontos[0][0], t1 = pontos[pontos.length - 1][0], max = Math.max(...pontos.map(p => p[1])) || 1;
    const xy = p => [((p[0] - t0) / Math.max(1, t1 - t0) * 100).toFixed(2), (34 - p[1] / max * 28).toFixed(2)];
    const d = pontos.map((p, i) => (i ? 'L' : 'M') + xy(p).join(',')).join('');
    const a = sv('path', { d: d + 'V38H0Z', fill: 'var(--acento)', opacity: '.10' });
    const l = sv('path', { d, fill: 'none', stroke: 'var(--acento)', 'stroke-width': '1.5', 'vector-effect': 'non-scaling-stroke' });
    s.append(a, l); return s;
  }
  function tile(rotulo, valor, unidade, { cls = '', nota, estado, spark, aoClicar } = {}) {
    const d = el(aoClicar ? 'button' : 'div', 'tile' + (cls ? ' ' + cls : ''));
    if (aoClicar) { d.type = 'button'; d.addEventListener('click', aoClicar); }
    const r = el('span', 'rot');
    if (estado) { const q = el('span', 'estado'); q.style.background = estado; r.append(q); }
    r.append(document.createTextNode(rotulo));
    const v = el('span', 'val', valor); if (unidade) v.append(el('small', '', unidade));
    d.append(r, v);
    if (nota) d.append(el('span', 'nota', nota));
    if (spark) d.append(sparkline(spark));
    return d;
  }

  // ───────── Estado ─────────
  const etapasNome = Object.fromEntries(cfg.etapas.map(e => [e.id, e.nome]));
  const TERMINAIS = ['concluida', 'devolvida', 'falhou'];
  const estado = {
    dados: [], pendencias: null, ultimo: null, erro: false,
    filtros: { squad: recuperar(sessao, 'squad', cfg.squad || ''), pais: recuperar(sessao, 'pais', ''), projeto: recuperar(sessao, 'projeto', ''), busca: '' },
    demo: recuperar(sessao, 'demo', '1') === '1',
    vista: 'quadro',
    saude: { preset: recuperar(sessao, 'preset', '3600'), zoom: null }, // período das vistas de métricas
    intervalo: +recuperar(local, 'auto', '10000'),
    tema: recuperar(local, 'tema', 'auto'),
  };
  const urlExecucao = e => cfg.urlUI + '/namespaces/' + encodeURIComponent(cfg.namespace) + '/workflows/' + encodeURIComponent(e.workflowId) + '/' + encodeURIComponent(e.runId) + '/history';

  // ───────── Cabeçalho: título, abas e ações ─────────
  document.title = t('titulo');
  $('titulo').textContent = t('titulo');
  $('pular').textContent = t('pular');
  const VISTAS = [['quadro', 'aba_quadro'], ['fluxo', 'aba_fluxo'], ['saude', 'aba_saude'], ['ia', 'aba_ia'], ['qualidade', 'aba_qualidade']];
  // Os filtros de squad, país e projeto só valem para as execuções (Quadro e a parte de cima do Fluxo).
  const comFiltros = v => v === 'quadro' || v === 'fluxo';
  const abas = {};
  VISTAS.forEach(([id, k], i) => {
    const b = el('button', 'aba'); b.type = 'button'; b.id = 'aba-' + id; b.setAttribute('role', 'tab'); b.setAttribute('aria-controls', 'v-' + id);
    const n = el('span', 'n'); n.hidden = true;
    b.append(el('span', '', t(k)), n); b.title = `${t(k)} (${i + 1})`;
    b.addEventListener('click', () => irPara(id));
    b.addEventListener('keydown', ev => {
      const d = ev.key === 'ArrowRight' ? 1 : ev.key === 'ArrowLeft' ? -1 : 0;
      if (d) { const prox = VISTAS[(i + d + VISTAS.length) % VISTAS.length][0]; irPara(prox); abas[prox].focus(); }
    });
    abas[id] = b; $('abas').append(b);
  });
  const acoes = $('acoes');
  const auto = el('select', 'campo'); auto.setAttribute('aria-label', t('auto_atualizar')); auto.title = t('auto_atualizar');
  [[0, t('desligado')], [10000, '10 s'], [30000, '30 s'], [60000, '1 min']].forEach(([v, n]) => auto.append(new Option('↻ ' + n, v)));
  auto.value = String(estado.intervalo);
  auto.addEventListener('change', () => { estado.intervalo = +auto.value; guardar(local, 'auto', auto.value); agendar(); });
  const btnAtualizar = botao('icone', t('atualizar_agora') + ' (R)', 'atualizar', () => atualizar(true));
  const btnTema = botao('icone', '', 'auto', () => { const ordem = ['auto', 'claro', 'escuro']; aplicarTema(ordem[(ordem.indexOf(estado.tema) + 1) % 3]); });
  const linkUI = el('a', 'btn'); linkUI.href = cfg.urlUI + '/namespaces/' + encodeURIComponent(cfg.namespace) + '/workflows'; linkUI.target = '_blank'; linkUI.rel = 'noopener';
  linkUI.append(icone('externo'), el('span', 'txt', 'Temporal UI')); linkUI.setAttribute('aria-label', t('abrir_temporal')); linkUI.title = t('abrir_temporal');
  const btnAtalhos = botao('icone', t('atalhos') + ' (?)', 'teclado', () => abrirAtalhos());
  acoes.append(auto, btnAtualizar, btnTema, linkUI, btnAtalhos);

  function aplicarTema(tema) {
    estado.tema = tema; guardar(local, 'tema', tema);
    if (tema === 'auto') delete document.documentElement.dataset.theme;
    else document.documentElement.dataset.theme = tema === 'escuro' ? 'dark' : 'light';
    btnTema.replaceChildren(icone(tema));
    const rot = `${t('tema')}: ${t('tema_' + tema)} (T)`; btnTema.title = rot; btnTema.setAttribute('aria-label', rot);
  }
  aplicarTema(estado.tema);

  function abrirAtalhos() {
    const d = $('atalhos'); d.replaceChildren();
    d.append(el('h2', '', t('atalhos')));
    const dl = el('dl');
    const linhas = [[VISTAS.map((_, i) => i + 1).join(' · '), VISTAS.map(([, k]) => t(k)).join(' · ')], ['R', t('atualizar_agora')], ['T', t('tema')], ['/', t('filtro_busca')], ['Esc', t('redefinir_zoom')], ['?', t('atalhos')]];
    linhas.forEach(([k, v]) => { const dt = el('dt'); dt.append(el('kbd', '', k)); dl.append(dt, el('dd', '', v)); });
    d.append(dl, el('p', 'nota', t('atalhos_texto')));
    const f = botao('', t('fechar'), null, () => d.close()); f.style.marginTop = '14px'; d.append(f);
    d.showModal();
  }

  // ───────── Filtros (escopo: Quadro e Fluxo) ─────────
  const filtros = $('filtros'), selects = {};
  for (const [campo, rotulo] of [['squad', 'filtro_squad'], ['pais', 'filtro_pais'], ['projeto', 'filtro_projeto']]) {
    const l = el('label', 'rotulo-campo', t(rotulo)); const s = el('select', 'campo'); s.id = 'f-' + campo;
    s.addEventListener('change', () => { estado.filtros[campo] = s.value; guardar(sessao, campo, s.value); desenharDados(); });
    l.append(s); filtros.append(l); selects[campo] = s;
  }
  const lb = el('label', 'rotulo-campo', t('filtro_busca')); const busca = el('input', 'campo'); busca.type = 'search'; busca.id = 'f-busca';
  busca.placeholder = '/'; busca.addEventListener('input', () => { estado.filtros.busca = busca.value.trim().toLowerCase(); desenharDados(); });
  lb.append(busca); filtros.append(lb);
  const lc = el('label', 'rotulo-campo check'); const cb = el('input'); cb.type = 'checkbox'; cb.checked = estado.demo;
  cb.addEventListener('change', () => { estado.demo = cb.checked; guardar(sessao, 'demo', cb.checked ? '1' : '0'); desenharDados(); });
  lc.append(cb, document.createTextNode(t('mostrar_demo'))); filtros.append(lc);

  function opcoes(s, valores, atual) {
    s.replaceChildren(new Option(t('todos'), ''));
    [...valores].sort().forEach(v => s.append(new Option(v, v)));
    s.value = valores.has(atual) ? atual : '';
  }
  function combina(e) {
    const f = estado.filtros;
    return (estado.demo || !e.demo) && (!f.squad || e.squad === f.squad) && (!f.pais || e.pais === f.pais)
      && (!f.projeto || e.projeto === f.projeto)
      && (!f.busca || [e.story, e.workflowId, e.componente, e.projeto].join(' ').toLowerCase().includes(f.busca));
  }
  const visiveis = () => estado.dados.filter(combina);
  const ativa = e => e.status === 'running' && !TERMINAIS.includes(e.etapa);
  const falha = e => e.etapa === 'falhou' || ['failed', 'timed_out'].includes(e.status);

  // ───────── Vista Quadro ─────────
  function desenharQuadro(lista) {
    const r = $('resumo'); r.replaceChildren();
    const conta = fn => lista.filter(fn).length;
    const nAg = conta(e => e.etapa === 'aguardando-humano'), nF = conta(falha);
    r.append(
      tile(t('ativas'), nf1.format(conta(ativa))),
      tile(t('aguardando'), nf1.format(nAg), '', { cls: nAg ? 'atencao' : '', estado: nAg ? 'var(--atencao)' : '', aoClicar: nAg ? () => realcarColuna('aguardando-humano') : null }),
      tile(t('falhas'), nf1.format(nF), '', { cls: nF ? 'critico' : '', estado: nF ? 'var(--critico)' : '', aoClicar: nF ? () => realcarColuna('falhou') : null }),
      tile(t('concluidas'), nf1.format(conta(e => e.etapa === 'concluida')), '', { estado: 'var(--bom)' }),
    );
    const vazio = $('vazio'), quadro = $('quadro');
    if (!estado.dados.length) {
      vazio.replaceChildren(el('h2', '', t('vazio_titulo')), el('p', '', t('vazio_texto')));
      const p = el('p'); p.append(document.createTextNode(t('vazio_demo') + ' '), el('code', '', 'chronos painel --demo')); vazio.append(p);
      vazio.hidden = false;
    } else vazio.hidden = true;
    quadro.replaceChildren();
    const conhecidas = new Set(cfg.etapas.map(e => e.id));
    const colunas = [...cfg.etapas];
    if (lista.some(e => !conhecidas.has(e.etapa))) colunas.push({ id: '_outra', nome: t('outra_etapa') });
    for (const c of colunas) {
      const itens = lista.filter(e => c.id === '_outra' ? !conhecidas.has(e.etapa) : e.etapa === c.id).sort((a, b) => new Date(a.inicio) - new Date(b.inicio));
      const col = el('section', 'coluna ' + c.id + (itens.length ? '' : ' vazia-col')); col.id = 'col-' + c.id; col.setAttribute('aria-label', c.nome);
      const h = el('h2'), nome = el('span'); nome.append(el('span', 'marca-etapa'), document.createTextNode(c.nome));
      h.append(nome, el('span', 'n', String(itens.length))); col.append(h);
      const cards = el('div', 'cards');
      if (!itens.length) cards.append(el('div', 'vazia', t('coluna_vazia')));
      itens.forEach(e => cards.append(cartaoExecucao(e)));
      col.append(cards); quadro.append(col);
    }
  }
  function cartaoExecucao(e) {
    const a = el('a', 'kcard'); a.href = urlExecucao(e); a.target = '_blank'; a.rel = 'noopener'; a.title = t('abrir_temporal');
    const topo = el('div', 'k-topo');
    topo.append(el('span', 'story', e.story ? 'Story ' + e.story : t('sem_story')));
    if (e.componente) topo.append(el('span', 'chip', e.componente));
    a.append(topo, el('div', 'proj', [e.projeto, [e.squad, e.pais].filter(Boolean).join(' · ')].filter(Boolean).join(' — ')));
    const rodape = el('div', 'rodape'); rodape.append(el('span', '', t('iniciada', desde(e.inicio))));
    const chips = el('span');
    if (e.status !== 'running') {
      const cls = e.status === 'completed' ? 'ok' : ['failed', 'timed_out', 'terminated'].includes(e.status) ? 'bad' : 'neutro';
      chips.append(el('span', 'chip ' + cls, t('status_' + e.status)));
    }
    if (e.demo) { chips.append(document.createTextNode(' ')); chips.append(el('span', 'chip demo', t('demo'))); }
    rodape.append(chips); a.append(rodape);
    if (!e.story) a.append(el('span', 'id', e.workflowId));
    return a;
  }
  function realcarColuna(id) {
    irPara('quadro');
    requestAnimationFrame(() => {
      const c = $('col-' + id); if (!c) return;
      c.scrollIntoView({ inline: 'center', block: 'nearest', behavior: reduzido ? 'auto' : 'smooth' });
      c.animate?.([{ outline: '2px solid var(--acento)', outlineOffset: '2px' }, { outline: '2px solid transparent', outlineOffset: '6px' }], { duration: 1400, easing: 'ease-out' });
    });
  }

  // ───────── O que espera uma pessoa (Quadro) e a operação (Saúde) ─────────
  // Só redesenha quando algo muda: assim a atualização automática não fecha um detalhe aberto nem perde a seleção de texto.
  const abertas = new Set(), desenhado = {};
  const mudou = (chave, valor) => { const v = JSON.stringify(valor); if (desenhado[chave] === v) return false; desenhado[chave] = v; return true; };
  const relativo = (cls, chave, d) => { const s = el('span', cls, t(chave, desde(d))); s.dataset.chave = chave; s.dataset.desde = d; s.title = fCompleta(60).format(new Date(d)); return s; };
  const renovarTempos = () => document.querySelectorAll('[data-desde]').forEach(n => { n.textContent = t(n.dataset.chave, desde(n.dataset.desde)); });
  const rodou = d => d && !d.startsWith('0001-');

  function comando(texto) {
    const l = el('div', 'comando'), c = el('code', '', texto);
    const b = botao('', t('a_copiar'), null, async () => {
      try { await navigator.clipboard.writeText(texto); } catch { getSelection().selectAllChildren(c); return; }
      b.textContent = t('a_copiado'); setTimeout(() => { b.textContent = t('a_copiar'); }, 1500);
    });
    b.setAttribute('aria-label', t('a_copiar') + ': ' + texto);
    l.append(c, b); return l;
  }
  function cartaoPendencia(p) {
    const e = p.execucao, c = el('article', 'pendencia');
    const topo = el('div', 'p-topo'), a = el('a', 'story', e.story ? 'Story ' + e.story : e.workflowId);
    a.href = urlExecucao(e); a.target = '_blank'; a.rel = 'noopener'; a.title = t('abrir_temporal');
    topo.append(a, el('span', 'proj', [e.projeto, e.componente, e.squad, e.pais].filter(Boolean).join(' · ')), relativo('nota', 'a_ha', p.desde));
    c.append(topo, el('p', 'motivo', p.semResposta ? t('a_sem_resposta') : traduzirRotulo(p.motivo)));
    const textos = [p.detalhe, p.proposta].filter(Boolean);
    if (textos.length) {
      const d = el('details'); d.append(el('summary', '', t('a_detalhe'))); textos.forEach(x => d.append(el('pre', '', x)));
      d.open = abertas.has(e.workflowId);
      d.addEventListener('toggle', () => { if (d.open) abertas.add(e.workflowId); else abertas.delete(e.workflowId); });
      c.append(d);
    }
    if (p.opcoes?.length) {
      c.append(el('p', 'nota', t('a_decidir')));
      p.opcoes.forEach(o => c.append(comando(`chronos fabrica decidir ${e.workflowId} ${o}`)));
    }
    return c;
  }
  const falhasOperacao = () => {
    const p = estado.pendencias?.operacao?.progresso;
    return p ? [['o_backup_falhou', p.falhaBackup], ['o_logs_falhou', p.falhaLogs]].filter(f => f[1]) : [];
  };
  function desenharPendencias() {
    const d = estado.pendencias; if (!d) return;
    const todas = d.pendencias, falhas = falhasOperacao(), mais = d.mais || 0;
    const total = todas.length + mais + falhas.length;
    document.title = (total ? `(${total}) ` : '') + t('titulo'); // chama a atenção mesmo com a aba do navegador em segundo plano
    const lista = todas.filter(p => combina(p.execucao)), caixa = $('pendencias');
    caixa.hidden = !lista.length && !falhas.length && !mais;
    if (!mudou('pendencias', [lista, falhas, mais])) { renovarTempos(); return; }
    caixa.replaceChildren(el('h2', '', t('a_titulo')));
    falhas.forEach(([k, erro]) => { const c = el('article', 'pendencia critica'); c.append(el('p', 'motivo', t(k)), el('pre', '', erro)); caixa.append(c); });
    lista.forEach(p => caixa.append(cartaoPendencia(p)));
    if (mais) caixa.append(el('p', 'nota', t('a_mais', mais)));
  }
  function desenharOperacao() {
    const o = estado.pendencias?.operacao; if (!o || !mudou('operacao', o)) return;
    const caixa = $('operacao'); caixa.hidden = false;
    caixa.replaceChildren(el('h2', '', t('o_titulo')));
    if (!o.ligada) { caixa.append(el('p', 'nota', t('o_desligada')), comando('chronos fabrica operar')); return; }
    const p = o.progresso;
    if (!p) { caixa.append(el('p', 'nota', t('o_sem_resposta'))); return; }
    const linha = (rotulo, quando, erro, arquivo, extra) => {
      const c = el('article', 'pendencia' + (erro ? ' critica' : '')), topo = el('div', 'p-topo');
      topo.append(el('span', 'story', t(rotulo)));
      if (rodou(quando)) topo.append(relativo('nota', '%s', quando)); else topo.append(el('span', 'nota', t('o_nunca')));
      if (erro) topo.append(el('span', 'chip bad', t('o_falhou')));
      c.append(topo);
      if (extra) c.append(el('p', '', extra));
      if (arquivo) c.append(el('code', 'arquivo', arquivo));
      if (erro) c.append(el('pre', '', erro));
      return c;
    };
    const g = el('div', 'op-grade');
    g.append(linha('o_backup', p.ultimoBackup, p.falhaBackup, p.arquivoBackup, ''),
      linha('o_logs', p.ultimosLogs, p.falhaLogs, p.relatorio, p.relatorio ? t('o_contagem', p.erros, p.avisos) : ''));
    caixa.append(g);
  }
  async function carregarPendencias() {
    try {
      const d = await (await fetch('/api/pendencias', { cache: 'no-store' })).json();
      if (d.erro) return; // o Temporal fora do ar já aparece no aviso geral; mantém o último estado conhecido
      estado.pendencias = d;
    } catch { return; }
    desenharPendencias(); desenharOperacao();
  }

  // ───────── Vista Fluxo (indicadores das execuções filtradas) ─────────
  const fluxo = {};
  function montarFluxo() {
    const g = $('fluxo-grade');
    fluxo.funil = cartao('funil', t('f_funil'), t('f_funil_desc'));
    fluxo.squads = cartao('squads', t('f_squads'), t('f_squads_desc'));
    fluxo.vazao = cartao('vazao', t('f_vazao'), t('f_vazao_desc'), { tabela: () => tabelaSeries(fluxo.vazaoDados, 'n') });
    fluxo.vazaoG = new GraficoTempo(fluxo.vazao.corpo, { id: 'vazao', unidade: 'n', forma: 'colunas', titulo: t('f_vazao') });
    fluxo.idade = cartao('idade', t('f_idade'), t('f_idade_desc'));
    fluxo.espera = cartao('espera', t('f_espera'), t('f_espera_desc'));
    g.append(fluxo.funil.c, fluxo.squads.c, fluxo.idade.c, fluxo.vazao.c, fluxo.espera.c);
  }
  function corEtapa(id) {
    return { 'aguardando-humano': 'var(--atencao)', falhou: 'var(--critico)', concluida: 'var(--bom)', devolvida: 'var(--serio)' }[id] || 'var(--c1)';
  }
  function desenharFluxo(lista) {
    if (!fluxo.funil) montarFluxo();
    const agora = Date.now();
    const emFluxo = lista.filter(ativa), aguardando = lista.filter(e => e.etapa === 'aguardando-humano');
    const fechadas = lista.filter(e => e.fim && (e.etapa === 'concluida' || e.status === 'completed'));
    const leads = fechadas.map(e => new Date(e.fim) - new Date(e.inicio)).filter(v => v > 0).sort((a, b) => a - b);
    const mediana = leads.length ? leads[Math.floor(leads.length / 2)] : null;
    const maisAntiga = aguardando.length ? Math.max(...aguardando.map(e => agora - new Date(e.inicio))) : null;
    const r = $('fluxo-resumo'); r.replaceChildren();
    const [lv, lu] = mediana ? duracao(mediana) : ['—', ''];
    const [av, au] = maisAntiga ? duracao(maisAntiga) : ['—', ''];
    r.append(
      tile(t('f_em_fluxo'), nf1.format(emFluxo.length), '', { nota: t('concluidas') + ': ' + nf1.format(lista.filter(e => e.etapa === 'concluida').length) }),
      tile(t('aguardando'), nf1.format(aguardando.length), '', { cls: aguardando.length ? 'atencao' : '', estado: aguardando.length ? 'var(--atencao)' : '', nota: maisAntiga ? `${t('col_espera')}: ${av} ${au}` : t('f_sem_espera'), aoClicar: aguardando.length ? () => realcarColuna('aguardando-humano') : null }),
      tile(t('f_lead'), lv, lu, { nota: leads.length ? `n = ${leads.length}` : t('f_lead_vazio') }),
      tile(t('falhas'), nf1.format(lista.filter(falha).length), '', { cls: lista.some(falha) ? 'critico' : '', estado: lista.some(falha) ? 'var(--critico)' : '' }),
    );

    barras(fluxo.funil.corpo, cfg.etapas.map(e => ({ id: e.id, rotulo: e.nome, partes: [{ nome: e.nome, v: lista.filter(x => x.etapa === e.id).length, cor: corEtapa(e.id) }] })),
      { aoClicar: l => realcarColuna(l.id) });

    const grupos = [[t('ativas'), 'var(--c1)', ativa], [t('aguardando'), 'var(--atencao)', e => e.etapa === 'aguardando-humano'], [t('falhas'), 'var(--critico)', falha], [t('concluidas'), 'var(--bom)', e => e.etapa === 'concluida']];
    const squads = [...new Set(lista.map(e => e.squad || '—'))].sort();
    barras(fluxo.squads.corpo, squads.map(s => {
      const daSquad = lista.filter(e => (e.squad || '—') === s);
      // "ativas" exclui quem está aguardando decisão, para as partes somarem sem dupla contagem.
      return { rotulo: s, partes: grupos.map(([nome, c, fn], i) => ({ nome, cor: c, v: daSquad.filter(e => fn(e) && !(i === 0 && e.etapa === 'aguardando-humano')).length })) };
    }));
    fluxo.squads.corpo.append(legendaFixa(grupos.map(([n, c]) => [n, c])));

    const dia = 86400, off = -new Date().getTimezoneOffset() * 60;
    const hoje = Math.floor((agora / 1000 + off) / dia) * dia - off, inicio = hoje - 13 * dia;
    const porDia = new Map();
    for (let d = inicio; d <= hoje; d += dia) porDia.set(d, 0);
    fechadas.forEach(e => { const d = Math.floor((new Date(e.fim) / 1000 + off) / dia) * dia - off; if (porDia.has(d)) porDia.set(d, porDia.get(d) + 1); });
    const pontos = [...porDia].filter(p => p[1] > 0);
    fluxo.vazaoDados = { inicio: inicio - dia / 2, fim: hoje + dia / 2, passo: dia, series: pontos.length ? [{ chave: 'f_concluidas', nome: t('concluidas'), pontos }] : [] };
    fluxo.vazaoG.atualizar(fluxo.vazaoDados); fluxo.vazao.renovarTabela();

    const faixas = [['< 1 h', 0, 3600e3], ['1–6 h', 3600e3, 6 * 3600e3], ['6–24 h', 6 * 3600e3, 864e5], ['1–3 d', 864e5, 3 * 864e5], ['3–7 d', 3 * 864e5, 7 * 864e5], ['> 7 d', 7 * 864e5, Infinity]];
    barras(fluxo.idade.corpo, faixas.map(([rot, a, b]) => ({ rotulo: rot, partes: [{ nome: t('ativas'), cor: 'var(--c1)', v: emFluxo.filter(e => { const d = agora - new Date(e.inicio); return d >= a && d < b; }).length }] })));

    const corpo = fluxo.espera.corpo; corpo.replaceChildren();
    if (!aguardando.length) corpo.append(el('p', 'nota', t('f_sem_espera')));
    else {
      const tab = el('table', 'tabela-espera'), cab = el('tr');
      [['col_story', ''], ['col_projeto', ''], ['filtro_squad', ''], ['col_espera', 'num']].forEach(([k, c]) => cab.append(el('th', c, t(k))));
      const th = el('thead'); th.append(cab); tab.append(th);
      const tb = el('tbody');
      [...aguardando].sort((a, b) => new Date(a.inicio) - new Date(b.inicio)).slice(0, 10).forEach(e => {
        const tr = el('tr'), td = el('td'), a = el('a', '', e.story ? 'Story ' + e.story : e.workflowId);
        a.href = urlExecucao(e); a.target = '_blank'; a.rel = 'noopener'; td.append(a);
        const [v, u] = duracao(agora - new Date(e.inicio));
        tr.append(td, el('td', '', [e.projeto, e.componente].filter(Boolean).join(' · ')), el('td', '', [e.squad, e.pais].filter(Boolean).join(' · ')), el('td', 'num', `${v} ${u}`));
        tb.append(tr);
      });
      tab.append(tb); corpo.append(tab);
    }
  }

  // ───────── Vistas de métricas (Prometheus): Saúde, IA, Qualidade e a seção da fábrica no Fluxo ─────────
  const PRESETS = [[900, '15 min'], [3600, '1 h'], [21600, '6 h'], [86400, '24 h'], [604800, '7 d']];
  const STATS = [['concluidos', 'm_concluidos'], ['falhas', 'm_falhas'], ['backlog', 'm_backlog'], ['latencia', 'm_latencia'], ['erros', 'm_erros'], ['sem_worker', 'm_sem_worker'], ['timeouts', 'm_timeouts']];
  const SERIES = ['resultados', 'continue_as_new', 'duracao_workflow', 'backlog_fila', 'espera_fila', 'entregas_fila', 'polls_vazios', 'timeouts_atividade', 'requisicoes', 'latencia_op', 'erros_tipo', 'persistencia', 'historico', 'historico_eventos'];
  // Seção Workers: métricas do SDK que o chronos-worker expõe em /metrics (job chronos-worker no Prometheus).
  const STATS_W = [['w_workers', 'm_w_workers'], ['w_falhas', 'm_w_falhas']];
  const SERIES_W = ['w_duracao_activity', 'w_falhas_activity', 'w_vagas', 'w_pollers'];
  // Métricas da fábrica (chronos_*): seção do Fluxo e abas IA e Qualidade.
  const STATS_F = [['fl_lead', 'm_fl_lead'], ['fl_espera', 'm_fl_espera'], ['fl_pendencias', 'm_fl_pendencias'], ['fl_decisoes', 'm_fl_decisoes']];
  const SERIES_F = ['fl_lead_workflow', 'fl_etapa_duracao', 'fl_espera_motivo', 'fl_pendencias_motivo', 'fl_encerramentos'];
  const STATS_IA = [['ia_custo', 'm_ia_custo'], ['ia_tokens', 'm_ia_tokens'], ['ia_execucoes', 'm_ia_execucoes'], ['ia_erros', 'm_ia_erros']];
  const SERIES_IA = ['ia_custo_modelo', 'ia_custo_etapa', 'ia_tokens_tipo', 'ia_tokens_cli', 'ia_execucoes_status', 'ia_duracao'];
  const STATS_Q = [['q_primeira_verde', 'm_q_primeira_verde'], ['q_gates_falhos', 'm_q_gates_falhos'], ['q_achados', 'm_q_achados'], ['q_iteracoes', 'm_q_iteracoes']];
  const SERIES_Q = ['q_gates', 'q_gates_componente', 'q_achados_categoria', 'q_primeira_passada'];
  const ALERTA = { falhas: 'critico', sem_worker: 'serio', timeouts: 'serio', w_falhas: 'serio', ia_erros: 'critico', q_gates_falhos: 'serio' };
  // Cada vista pede só os seus grupos em /api/metricas. `fabrica`: métricas chronos_*, que têm exemplos no modo demo.
  const METRICAS = {
    saude: { grupo: 'saude,workers', erro: 'saude-erro', vazio: 'saude-vazio', desligado: 'm_desligado_texto', selo: true,
      stats: [['saude-stats', STATS], ['saude-stats-workers', STATS_W]], grades: [['saude-grade', SERIES], ['saude-grade-workers', SERIES_W]],
      ocultar: ['saude-grade', 'saude-stats', 'saude-secao-workers', 'saude-stats-workers', 'saude-grade-workers'],
      montar: () => $('saude-secao-workers').replaceChildren(el('h2', '', t('w_secao')), el('p', 'nota', t('w_secao_desc'))) },
    fluxo: { grupo: 'fluxo', erro: 'fluxo-erro-m', vazio: 'fluxo-vazio-m', desligado: 'm_desligado_fabrica', fabrica: true,
      stats: [['fluxo-stats', STATS_F]], grades: [['fluxo-grade-m', SERIES_F]], ocultar: ['fluxo-stats', 'fluxo-grade-m'],
      montar: () => $('fluxo-secao').replaceChildren(el('h2', '', t('fl_secao')), el('p', 'nota', t('fl_secao_desc'))) },
    ia: { grupo: 'ia', erro: 'ia-erro', vazio: 'ia-vazio', desligado: 'm_desligado_fabrica', fabrica: true, selo: true,
      stats: [['ia-stats', STATS_IA]], grades: [['ia-grade', SERIES_IA]], ocultar: ['ia-stats', 'ia-grade'],
      montar: () => { $('ia-intro').textContent = t('ia_secao_desc'); } },
    qualidade: { grupo: 'qualidade', erro: 'qualidade-erro', vazio: 'qualidade-vazio', desligado: 'm_desligado_fabrica', fabrica: true, selo: true,
      stats: [['qualidade-stats', STATS_Q]], grades: [['qualidade-grade', SERIES_Q]], ocultar: ['qualidade-stats', 'qualidade-grade'],
      montar: () => { $('qualidade-intro').textContent = t('q_secao_desc'); } },
  };
  const vm = {}; // por vista: cartões, gráficos, última resposta e contador de pedidos
  const periodo = {};
  // A barra de período é uma só, compartilhada pelas vistas de métricas; vai para a vista ativa.
  function montarPeriodo() {
    const barra = el('div', 'barra-periodo'); barra.id = 'periodo';
    const seg = el('div', 'segmentos'); seg.setAttribute('role', 'group'); seg.setAttribute('aria-label', t('periodo'));
    PRESETS.forEach(([s, n]) => {
      const b = el('button', '', n); b.type = 'button'; b.dataset.s = s;
      b.addEventListener('click', () => { estado.saude.preset = String(s); estado.saude.zoom = null; guardar(sessao, 'preset', String(s)); carregarMetricas(); });
      seg.append(b);
    });
    periodo.faixa = el('span', 'faixa');
    periodo.reset = botao('', t('redefinir_zoom') + ' (Esc)', null, () => { estado.saude.zoom = null; carregarMetricas(); }); periodo.reset.hidden = true;
    barra.append(seg, periodo.faixa, periodo.reset, el('span', 'dica-zoom', t('zoom_dica')));
    Object.assign(periodo, { barra, seg });
  }
  function montarMetricas(v) {
    const m = METRICAS[v], s = { cards: {}, graficos: {}, resp: null, pedido: 0 };
    vm[v] = s;
    m.montar?.();
    m.grades.forEach(([grade, lista]) => lista.forEach(id => {
      const c = cartao(id, t('p_' + id), t('p_' + id + '_desc'), { tabela: () => s.graficos[id]?.dados ? tabelaSeries(s.graficos[id].dados, s.graficos[id].unidade) : el('p', 'nota', t('sem_dados')) });
      s.cards[id] = c; $(grade).append(c.c);
    }));
  }
  function rotuloFaixa(resp) {
    const z = estado.saude.zoom;
    periodo.seg.querySelectorAll('button').forEach(b => b.setAttribute('aria-pressed', String(!z && b.dataset.s === estado.saude.preset)));
    periodo.reset.hidden = !z;
    if (!resp?.inicio) { periodo.faixa.textContent = ''; return; }
    const f = new Intl.DateTimeFormat(cfg.idioma, { dateStyle: 'short', timeStyle: 'short' });
    periodo.faixa.textContent = (z ? t('personalizado') + ': ' : '') + f.formatRange(resp.inicio * 1000, resp.fim * 1000);
  }
  async function carregarMetricas(v = estado.vista) {
    const m = METRICAS[v]; if (!m) return;
    if (!periodo.barra) montarPeriodo();
    if (!vm[v]) montarMetricas(v);
    const s = vm[v], host = $('v-' + v).querySelector('.host-periodo');
    if (!cfg.metricas && !(cfg.demo && m.fabrica)) {
      const caixa = $(m.vazio); caixa.replaceChildren(el('h2', '', t('m_desligado_titulo')), el('p', '', t(m.desligado)));
      const p = el('p'); p.append(el('code', '', 'chronos install --observabilidade=true')); caixa.append(p);
      caixa.hidden = false; host.hidden = true;
      m.ocultar.forEach(id => { $(id).hidden = true; });
      return;
    }
    if (periodo.barra.parentNode !== host) host.append(periodo.barra);
    const agora = Math.floor(Date.now() / 1000), z = estado.saude.zoom;
    const fim = z ? z[1] : agora, inicio = z ? z[0] : agora - +estado.saude.preset;
    const n = ++s.pedido;
    rotuloFaixa(s.resp);
    Object.values(s.cards).forEach(c => c.c.classList.add('carregando'));
    btnAtualizar.classList.add('girando');
    let resp;
    try {
      const r = await fetch(`/api/metricas?grupo=${encodeURIComponent(m.grupo)}&inicio=${inicio}&fim=${fim}`, { cache: 'no-store' });
      resp = await r.json();
    } catch (err) { resp = { erro: err.message, paineis: [] }; }
    if (n !== s.pedido) return;
    if (estado.vista === v) btnAtualizar.classList.remove('girando'); // um pedido antigo de outra aba não para o giro da atual
    Object.values(s.cards).forEach(c => c.c.classList.remove('carregando'));
    const caixa = $(m.erro);
    if (resp.erro) { caixa.textContent = t('m_erro') + ' ' + resp.erro; caixa.hidden = false; } else caixa.hidden = true;
    s.resp = resp; if (estado.vista === v) rotuloFaixa(resp);
    const por = Object.fromEntries((resp.paineis || []).map(p => [p.id, p]));
    m.stats.forEach(([caixaStats, lista]) => {
      const st = $(caixaStats); st.replaceChildren();
      lista.forEach(([id, k]) => {
        const p = por[id]; if (!p) return;
        const [val, u] = partes(p.valor, p.unidade);
        // w_workers acende ao contrário: zero alvos coletados deixa toda a seção Workers vazia.
        const ruim = id === 'w_workers' ? (p.valor === 0 ? 'serio' : '') : (ALERTA[id] && p.valor > 0 ? ALERTA[id] : '');
        st.append(tile(t(k), val, u, { cls: [ruim, p.demo ? 'demo' : ''].filter(Boolean).join(' '), estado: ruim ? `var(--${ruim})` : '', nota: p.demo ? t('dados_exemplo') : '', spark: p.series?.[0]?.pontos }));
      });
    });
    m.grades.forEach(([, lista]) => lista.forEach(id => {
      const p = por[id], c = s.cards[id]; if (!p) return;
      if (!s.graficos[id]) s.graficos[id] = new GraficoTempo(c.corpo, { id, unidade: p.unidade, forma: p.forma, titulo: t('p_' + id), zoom: true, sincronizar: true, aoZoom: (a, b) => { estado.saude.zoom = [a, b]; carregarMetricas(); } });
      c.erro.hidden = !p.erro || !!resp.erro; c.erro.textContent = p.erro || '';
      c.marcarDemo(!!p.demo);
      s.graficos[id].atualizar({ inicio: resp.inicio, fim: resp.fim, passo: resp.passo, series: p.series || [] });
      c.renovarTabela();
    }));
    // O selo da aba soma tudo o que acende alerta (falhas, tarefas sem worker, timeouts, erros de IA), para ser visto das outras abas.
    // Dados de exemplo não acendem o selo.
    if (m.selo) {
      const falhasN = Object.keys(ALERTA).reduce((acc, id) => acc + (por[id] && !por[id].demo ? por[id].valor || 0 : 0), 0);
      const nS = abas[v].querySelector('.n'); nS.textContent = falhasN > 0 ? fmt(falhasN, 'n') : ''; nS.hidden = !(falhasN > 0); nS.classList.toggle('alerta-n', falhasN > 0);
    }
  }

  // ───────── Navegação entre vistas ─────────
  function irPara(v, semTransicao) {
    if (!VISTAS.some(x => x[0] === v)) v = 'quadro';
    const trocar = () => {
      estado.vista = v;
      VISTAS.forEach(([id]) => { $('v-' + id).hidden = id !== v; abas[id].setAttribute('aria-selected', String(id === v)); abas[id].tabIndex = id === v ? 0 : -1; });
      filtros.hidden = !comFiltros(v); $('erro').hidden = !comFiltros(v) || !estado.erro;
      if (location.hash !== '#' + v) history.replaceState(null, '', '#' + v);
      if (v === 'fluxo') desenharFluxo(visiveis());
    };
    if (!semTransicao && !reduzido && document.startViewTransition && estado.vista !== v) document.startViewTransition(trocar); else trocar();
    if (METRICAS[v]) carregarMetricas(v);
  }
  addEventListener('hashchange', () => irPara(location.hash.slice(1)));

  // ───────── Dados das execuções ─────────
  function desenharDados() {
    for (const campo of ['squad', 'pais', 'projeto']) {
      opcoes(selects[campo], new Set(estado.dados.filter(e => estado.demo || !e.demo).map(e => e[campo]).filter(Boolean)), estado.filtros[campo]);
      estado.filtros[campo] = selects[campo].value;
    }
    const lista = visiveis();
    desenharPendencias();
    desenharQuadro(lista);
    if (estado.vista === 'fluxo') desenharFluxo(lista);
    const nQ = abas.quadro.querySelector('.n'); nQ.textContent = String(lista.filter(ativa).length); nQ.hidden = false;
    const nAg = lista.filter(e => e.etapa === 'aguardando-humano').length;
    const nF = abas.fluxo.querySelector('.n'); nF.textContent = String(nAg); nF.hidden = !nAg; nF.classList.add('alerta-n');
  }
  function cabecalho() {
    $('ponto').className = 'ponto' + (estado.erro ? ' erro' : estado.intervalo ? ' vivo' : '');
    $('subtitulo').textContent = cfg.namespace + ' · ' + (estado.ultimo ? t('atualizado', desde(estado.ultimo)) : t('atualizando'));
  }
  async function carregarExecucoes() {
    const caixa = $('erro');
    try {
      const r = await fetch('/api/execucoes', { cache: 'no-store' });
      const d = await r.json();
      if (d.erro) throw new Error(d.erro);
      estado.dados = d.execucoes || []; estado.ultimo = d.atualizado; estado.erro = false; caixa.hidden = true;
    } catch (err) {
      estado.erro = true; caixa.textContent = t('erro') + ' ' + err.message; caixa.hidden = !comFiltros(estado.vista);
    }
    cabecalho(); desenharDados();
  }

  // ───────── Atualização automática (pausa com a aba do navegador oculta) ─────────
  let relogio = null;
  async function atualizar(manual) {
    btnAtualizar.classList.add('girando');
    const tarefas = [carregarExecucoes(), carregarPendencias()];
    if (METRICAS[estado.vista] && (manual || !estado.saude.zoom)) tarefas.push(carregarMetricas(estado.vista));
    await Promise.all(tarefas);
    btnAtualizar.classList.remove('girando');
  }
  function agendar() {
    clearTimeout(relogio); cabecalho();
    if (!estado.intervalo || document.hidden) return;
    relogio = setTimeout(async () => { await atualizar(false); agendar(); }, estado.intervalo);
  }
  document.addEventListener('visibilitychange', () => { if (!document.hidden) { atualizar(false); } agendar(); });
  setInterval(() => { cabecalho(); renovarTempos(); }, 15000);

  // ───────── Atalhos de teclado ─────────
  document.addEventListener('keydown', ev => {
    if (ev.metaKey || ev.ctrlKey || ev.altKey || $('atalhos').open) return;
    const alvo = ev.target;
    if (alvo.matches?.('input, select, textarea')) { if (ev.key === 'Escape') alvo.blur(); return; }
    const k = ev.key;
    if (/^[1-9]$/.test(k) && VISTAS[+k - 1]) irPara(VISTAS[+k - 1][0]);
    else if (k === 'r' || k === 'R') atualizar(true);
    else if (k === 't' || k === 'T') btnTema.click();
    else if (k === '?') abrirAtalhos();
    else if (k === '/') { ev.preventDefault(); if (!comFiltros(estado.vista)) irPara('quadro'); busca.focus(); }
    else if (k === 'Escape' && estado.saude.zoom) { estado.saude.zoom = null; carregarMetricas(); }
    else return;
  });

  irPara(location.hash.slice(1) || 'quadro', true);
  Promise.all([carregarExecucoes(), carregarPendencias()]).then(agendar);
})();
