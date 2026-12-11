'use strict';

(() => {
  const $ = id => document.getElementById(id);

  const state = {
    studies: [],
    studyId: 'momentum',
    report: null,
    vault: null,
    screen: 'overview',
    series: { gross: true, net: true, overlay: true, bench: true },
    costBps: 15,
    lag: 0,
    params: {},
    tradeFilter: '',
  };

  function appAPI() {
    if (window.go && window.go.main && window.go.main.App) {
      return window.go.main.App;
    }
    return null;
  }

  function showToast(msg) {
    const el = $('toast');
    el.textContent = msg;
    el.classList.remove('hidden');
    $('status-msg').textContent = msg;
    clearTimeout(showToast._t);
    showToast._t = setTimeout(() => el.classList.add('hidden'), 3600);
  }

  function badgeClass(status) {
    if (status === 'PASS' || status === 'SURVIVED' || status === 'OK') return 'pass';
    if (status === 'WARN' || status === 'FRAGILE') return 'warn';
    return 'fail';
  }

  function statusColor(status) {
    if (status === 'PASS' || status === 'SURVIVED' || status === 'OK') return 'var(--success)';
    if (status === 'WARN' || status === 'FRAGILE') return 'var(--warning)';
    return 'var(--error)';
  }

  function switchScreen(name) {
    state.screen = name;
    document.querySelectorAll('.screen').forEach(s => s.classList.toggle('hidden', s.id !== 'screen-' + name));
    document.querySelectorAll('.nav-btn').forEach(b => b.classList.toggle('active', b.dataset.screen === name));
  }

  function buildRequest() {
    const study = state.studies.find(s => s.id === state.studyId) || state.studies[0];
    return {
      study_id: state.studyId,
      params: { ...state.params },
      cost: {
        round_trip_bps: state.costBps,
        comm_share: 0.20,
        borrow_annual: 0.015,
        extra_lag_bars: state.lag,
      },
      risk: {
        vol_target_enabled: $('toggle-vol').checked,
        target_vol_annual: 0.10,
        dd_breaker_enabled: $('toggle-dd').checked,
        dd_trigger: -0.10,
        turnover_buf_on: $('toggle-buf').checked,
        turnover_buffer: 0.02,
        max_gross: 1.25,
      },
      kills: {
        min_net_sharpe: parseFloat($('kill-min-sharpe').value) || 0.50,
        min_oos_ratio: study ? study.default_kills.min_oos_ratio : 0.50,
        min_breakeven_bps: parseFloat($('kill-min-bps').value) || 15.0,
        min_plateau_pct: study ? study.default_kills.min_plateau_pct : 55.0,
        max_drawdown_pct: parseFloat($('kill-max-dd').value) || 18.0,
        min_dsr: study ? study.default_kills.min_dsr : 0.50,
        num_trials: parseInt($('kill-trials').value, 10) || 12,
      },
    };
  }

  async function runActiveStudy(notify = false) {
    const api = appAPI();
    if (!api) return;
    $('btn-run').disabled = true;
    $('btn-run-label').textContent = 'Running…';
    $('status-msg').textContent = 'Running 7-audit Go gauntlet across worker pool…';
    try {
      const rep = await api.RunStudy(buildRequest());
      state.report = rep;
      renderReport(rep);
      if (notify) {
        showToast(`${rep.study_name}: ${rep.verdict} (${rep.elapsed_ms.toFixed(1)} ms)`);
      } else {
        $('status-msg').textContent = `Completed ${rep.study_name} in ${rep.elapsed_ms.toFixed(1)} ms`;
      }
    } catch (err) {
      showToast('Engine error: ' + err);
    } finally {
      $('btn-run').disabled = false;
      $('btn-run-label').textContent = 'Run Gauntlet';
    }
  }

  function renderEquityCharts(rep) {
    const pts = rep.equity_series || [];
    if (pts.length < 2) return;
    const W = 740, H = 225, padL = 50, padR = 16, padT = 16, padB = 26;
    const plotW = W - padL - padR, plotH = H - padT - padB;
    const keys = Object.keys(state.series).filter(k => state.series[k]);
    const vals = [];
    pts.forEach(p => keys.forEach(k => vals.push(p[k])));
    const minV = Math.min(90, ...vals);
    const maxV = Math.max(115, ...vals) * 1.04;
    const xOf = i => padL + (i / (pts.length - 1)) * plotW;
    const yOf = v => padT + plotH - ((v - minV) / (maxV - minV)) * plotH;
    const pathOf = k => pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${xOf(i).toFixed(1)},${yOf(p[k]).toFixed(1)}`).join(' ');

    const holdX = xOf(Math.min(pts.length - 1, rep.holdout_start_idx || Math.floor(pts.length * 0.8)));
    const palette = {
      gross:   { c: 'var(--chart-2)', dash: '5 4', w: 1.9 },
      net:     { c: 'var(--chart-1)', dash: '', w: 2.3 },
      overlay: { c: 'var(--success)', dash: '', w: 2.3 },
      bench:   { c: 'var(--muted)', dash: '2 4', w: 1.5 },
    };

    let grid = '';
    for (let g = 0; g <= 4; g++) {
      const val = minV + ((maxV - minV) * g) / 4;
      const y = yOf(val);
      grid += `<line x1="${padL}" y1="${y.toFixed(1)}" x2="${W - padR}" y2="${y.toFixed(1)}" stroke="var(--border)" stroke-dasharray="2 3"/>`;
      grid += `<text x="${padL - 8}" y="${(y + 4).toFixed(1)}" text-anchor="end" fill="var(--muted)" font-size="11.5" font-family="monospace">${Math.round(val)}</text>`;
    }
    const tickIdx = [0, Math.floor(pts.length * 0.25), Math.floor(pts.length * 0.5), Math.floor(pts.length * 0.75), pts.length - 1];
    const xTicks = tickIdx.map(i => `<text x="${xOf(i).toFixed(1)}" y="${H - 6}" text-anchor="middle" fill="var(--muted)" font-size="11.5" font-family="monospace">${pts[i].date.slice(0, 4)}</text>`).join('');
    const lines = keys.map(k => `<path d="${pathOf(k)}" fill="none" stroke="${palette[k].c}" stroke-width="${palette[k].w}" ${palette[k].dash ? `stroke-dasharray="${palette[k].dash}"` : ''} stroke-linecap="round"/>`).join('');

    $('equity-chart').innerHTML = `
      <svg viewBox="0 0 ${W} ${H}" style="width:100%;height:auto;display:block">
        <rect x="${holdX.toFixed(1)}" y="${padT}" width="${(W - padR - holdX).toFixed(1)}" height="${plotH}" fill="var(--primary)" opacity="0.09"/>
        <line x1="${holdX.toFixed(1)}" y1="${padT}" x2="${holdX.toFixed(1)}" y2="${padT + plotH}" stroke="var(--primary)" stroke-dasharray="4 4" opacity="0.7"/>
        <text x="${(holdX + 6).toFixed(1)}" y="${padT + 14}" fill="var(--primary)" font-size="11.5" font-weight="700">Locked Holdout</text>
        ${grid}${lines}${xTicks}
      </svg>`;

    const DH = 104, dPadT = 8, dPadB = 22, dPlotH = DH - dPadT - dPadB;
    const minDD = Math.min(-10, ...pts.map(p => Math.min(p.dd_net, p.dd_overlay))) * 1.12;
    const dyOf = v => dPadT + ((0 - v) / (0 - minDD)) * dPlotH;
    const ddArea = `M${xOf(0).toFixed(1)},${dPadT} ` + pts.map((p, i) => `L${xOf(i).toFixed(1)},${dyOf(p.dd_net).toFixed(1)}`).join(' ') + ` L${xOf(pts.length - 1).toFixed(1)},${dPadT} Z`;
    const ddNetLine = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${xOf(i).toFixed(1)},${dyOf(p.dd_net).toFixed(1)}`).join(' ');
    const ddOvLine = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${xOf(i).toFixed(1)},${dyOf(p.dd_overlay).toFixed(1)}`).join(' ');

    $('drawdown-chart').innerHTML = `
      <svg viewBox="0 0 ${W} ${DH}" style="width:100%;height:auto;display:block">
        <rect x="${holdX.toFixed(1)}" y="${dPadT}" width="${(W - padR - holdX).toFixed(1)}" height="${dPlotH}" fill="var(--primary)" opacity="0.09"/>
        <line x1="${padL}" y1="${dPadT}" x2="${W - padR}" y2="${dPadT}" stroke="var(--border)"/>
        <line x1="${padL}" y1="${(dPadT + dPlotH).toFixed(1)}" x2="${W - padR}" y2="${(dPadT + dPlotH).toFixed(1)}" stroke="var(--border)" stroke-dasharray="2 3"/>
        <text x="${padL - 8}" y="${dPadT + 10}" text-anchor="end" fill="var(--muted)" font-size="11.5" font-family="monospace">0%</text>
        <text x="${padL - 8}" y="${(dPadT + dPlotH).toFixed(1)}" text-anchor="end" fill="var(--muted)" font-size="11.5" font-family="monospace">${Math.round(minDD)}%</text>
        <path d="${ddArea}" fill="var(--error)" opacity="0.18"/>
        <path d="${ddNetLine}" fill="none" stroke="var(--error)" stroke-width="1.6"/>
        ${state.series.overlay ? `<path d="${ddOvLine}" fill="none" stroke="var(--success)" stroke-width="1.8" stroke-dasharray="4 3"/>` : ''}
        <text x="${padL + 4}" y="${DH - 5}" fill="var(--muted)" font-size="11.5">Underwater Drawdown (Red = Raw Net, Green dashed = Risk Overlay)</text>
      </svg>`;
  }

  function renderCostSweep(rep) {
    const cs = rep.cost_sweep;
    const bps = cs.bps_points;
    const curve = cs['lag' + state.lag];
    const W = 540, H = 200, padL = 44, padR = 16, padT = 16, padB = 28;
    const plotW = W - padL - padR, plotH = H - padT - padB;
    const minY = Math.min(-0.5, ...curve) - 0.2;
    const maxY = Math.max(1.2, ...curve) + 0.2;
    const xOf = b => padL + (b / 50) * plotW;
    const yOf = v => padT + plotH - ((v - minY) / (maxY - minY)) * plotH;

    let curSharpe = curve[curve.length - 1];
    for (let i = 0; i < bps.length - 1; i++) {
      if (state.costBps >= bps[i] && state.costBps <= bps[i + 1]) {
        const t = (state.costBps - bps[i]) / (bps[i + 1] - bps[i]);
        curSharpe = curve[i] + t * (curve[i + 1] - curve[i]);
        break;
      }
    }

    const d = bps.map((b, i) => `${i === 0 ? 'M' : 'L'}${xOf(b).toFixed(1)},${yOf(curve[i]).toFixed(1)}`).join(' ');
    const y0 = yOf(0), yKill = yOf(parseFloat($('kill-min-sharpe').value) || 0.5);
    const curX = xOf(state.costBps), curY = yOf(curSharpe);

    $('cost-chart').innerHTML = `
      <svg viewBox="0 0 ${W} ${H}" style="width:100%;height:auto;display:block">
        <line x1="${padL}" y1="${y0.toFixed(1)}" x2="${W - padR}" y2="${y0.toFixed(1)}" stroke="var(--error)" stroke-dasharray="4 4"/>
        <text x="${W - padR - 4}" y="${(y0 - 4).toFixed(1)}" text-anchor="end" fill="var(--error)" font-size="11.5">Sharpe 0.0 (Breakeven)</text>
        <line x1="${padL}" y1="${yKill.toFixed(1)}" x2="${W - padR}" y2="${yKill.toFixed(1)}" stroke="var(--warning)" stroke-dasharray="3 3"/>
        <text x="${W - padR - 4}" y="${(yKill - 4).toFixed(1)}" text-anchor="end" fill="var(--warning)" font-size="11.5">Kill Floor</text>
        <path d="${d}" fill="none" stroke="var(--chart-1)" stroke-width="2.6" stroke-linecap="round"/>
        <line x1="${curX.toFixed(1)}" y1="${padT}" x2="${curX.toFixed(1)}" y2="${padT + plotH}" stroke="var(--primary)" stroke-dasharray="2 3"/>
        <circle cx="${curX.toFixed(1)}" cy="${curY.toFixed(1)}" r="5.5" fill="var(--primary)" stroke="var(--card)" stroke-width="2"/>
        ${[0,10,20,30,40,50].map(b => `<text x="${xOf(b).toFixed(1)}" y="${H - 6}" text-anchor="middle" fill="var(--muted)" font-size="11.5" font-family="monospace">${b} bps</text>`).join('')}
        <text x="${padL - 8}" y="${(padT + 10).toFixed(1)}" text-anchor="end" fill="var(--muted)" font-size="11.5" font-family="monospace">${maxY.toFixed(1)}</text>
        <text x="${padL - 8}" y="${(padT + plotH).toFixed(1)}" text-anchor="end" fill="var(--muted)" font-size="11.5" font-family="monospace">${minY.toFixed(1)}</text>
      </svg>`;

    const pass = curSharpe >= (parseFloat($('kill-min-sharpe').value) || 0.5);
    $('cost-summary').innerHTML = `
      <div style="display:flex;justify-content:space-between;align-items:center">
        <span class="muted">At ${state.costBps} bps (+${state.lag} bar)</span>
        <span class="badge ${pass ? 'pass' : 'fail'}">${pass ? 'PASS' : 'FAIL'}</span>
      </div>
      <div class="mono" style="font-size:24px;font-weight:800;color:${pass ? 'var(--success)' : 'var(--error)'}">Sharpe ${curSharpe.toFixed(2)}</div>
      <div style="border-top:1px solid var(--border);padding-top:10px;display:flex;flex-direction:column;gap:6px;font-size:12.5px">
        <div class="sb-kv"><span class="muted">Exact Breakeven</span><span class="mono" style="font-weight:700">${cs.breakeven_bps.toFixed(1)} bps</span></div>
        <div class="sb-kv"><span class="muted">Annual Turnover</span><span class="mono">${cs.annual_turnover.toFixed(0)}% / yr</span></div>
        <div class="sb-kv"><span class="muted">Signal Half-Life</span><span class="mono">${cs.half_life_label}</span></div>
      </div>`;
  }

  function renderWalkForward(rep) {
    const wf = rep.walk_forward;
    const W = 340, H = 160, padL = 34, padR = 8, padT = 14, padB = 26;
    const plotW = W - padL - padR, plotH = H - padT - padB;
    const vals = wf.folds.flatMap(f => [f.is_sharpe, f.oos_sharpe]);
    const minY = Math.min(0, ...vals) - 0.15;
    const maxY = Math.max(1.2, ...vals) + 0.2;
    const yOf = v => padT + plotH - ((v - minY) / (maxY - minY)) * plotH;
    const zY = yOf(0);
    const gW = plotW / wf.folds.length, bW = Math.min(18, gW * 0.32);

    const bars = wf.folds.map((f, idx) => {
      const cx = padL + idx * gW + gW / 2;
      const isY = Math.min(yOf(f.is_sharpe), zY), isH = Math.max(2, Math.abs(yOf(f.is_sharpe) - zY));
      const oosY = Math.min(yOf(f.oos_sharpe), zY), oosH = Math.max(2, Math.abs(yOf(f.oos_sharpe) - zY));
      return `
        <rect x="${(cx - bW - 2).toFixed(1)}" y="${isY.toFixed(1)}" width="${bW}" height="${isH.toFixed(1)}" rx="3" fill="var(--chart-2)" opacity="0.65"/>
        <rect x="${(cx + 2).toFixed(1)}" y="${oosY.toFixed(1)}" width="${bW}" height="${oosH.toFixed(1)}" rx="3" fill="${f.oos_sharpe >= 0.45 ? 'var(--success)' : 'var(--error)'}"/>
        <text x="${cx.toFixed(1)}" y="${H - 6}" text-anchor="middle" fill="var(--muted)" font-size="11.5" font-family="monospace">${f.label}</text>`;
    }).join('');

    $('wf-badge').className = 'badge ' + badgeClass(wf.status);
    $('wf-badge').textContent = `${wf.status} · ${wf.oos_is_ratio.toFixed(2)}`;
    $('wf-note').textContent = wf.note;
    $('wf-chart').innerHTML = `
      <svg viewBox="0 0 ${W} ${H}" style="width:100%;height:auto;display:block">
        <line x1="${padL}" y1="${zY.toFixed(1)}" x2="${W - padR}" y2="${zY.toFixed(1)}" stroke="var(--border)"/>
        <text x="${padL - 5}" y="${(zY + 4).toFixed(1)}" text-anchor="end" fill="var(--muted)" font-size="11.5" font-family="monospace">0</text>
        <text x="${padL - 5}" y="${(padT + 10).toFixed(1)}" text-anchor="end" fill="var(--muted)" font-size="11.5" font-family="monospace">${maxY.toFixed(1)}</text>
        ${bars}
      </svg>`;
  }

  function renderTrades(rep) {
    const q = state.tradeFilter.trim().toLowerCase();
    const list = (rep.trades || []).filter(t => !q || t.symbol.toLowerCase().includes(q) || t.side.toLowerCase().includes(q));
    $('trade-tbody').innerHTML = list.length ? list.map(t => {
      const sideCls = t.side === 'BUY' ? 'pass' : 'warn';
      const pnlCol = t.est_pnl_usd > 0 ? 'var(--success)' : t.est_pnl_usd < 0 ? 'var(--error)' : 'var(--muted)';
      const pnlTxt = `${t.est_pnl_usd >= 0 ? '+' : '-'}$${Math.abs(t.est_pnl_usd).toLocaleString()}`;
      return `<tr>
        <td class="muted">${t.date}</td>
        <td style="font-weight:700">${t.symbol}</td>
        <td><span class="badge ${sideCls}">${t.side}</span></td>
        <td class="num">${t.target_wt.toFixed(1)}%</td>
        <td class="num">$${t.fill_price.toFixed(2)}</td>
        <td class="num muted">-$${t.friction_usd.toFixed(2)}</td>
        <td class="num" style="font-weight:700;color:${pnlCol}">${pnlTxt}</td>
      </tr>`;
    }).join('') : `<tr><td colspan="7" class="muted" style="text-align:center;padding:18px">No trades match filter.</td></tr>`;
  }

  function renderReport(rep) {
    $('engine-timing').textContent = `${rep.elapsed_ms.toFixed(1)} ms · ${rep.workers_used} goroutines`;
    $('sb-study-name').textContent = rep.study_name;
    $('sb-cost').textContent = `${rep.cost_bps.toFixed(0)} bps`;
    $('sb-dot').style.background = statusColor(rep.verdict);

    const passN = rep.audits.filter(a => a.status === 'PASS').length;
    const warnN = rep.audits.filter(a => a.status === 'WARN').length;
    const failN = rep.audits.filter(a => a.status === 'FAIL').length;
    $('sb-pass').textContent = `${passN}/7`;

    // Verdict banner
    $('verdict-pill').className = 'badge ' + badgeClass(rep.verdict);
    $('verdict-pill').textContent = rep.verdict;
    $('verdict-banner').style.borderColor = `color-mix(in srgb, ${statusColor(rep.verdict)} 45%, var(--border))`;
    $('ov-title').textContent = rep.study_name;
    $('ov-universe').textContent = rep.universe_desc;
    $('ov-ruling').textContent = rep.ruling;

    // KPIs
    const kpis = [
      { l: `Net Sharpe (${rep.cost_bps.toFixed(0)} bps)`, v: rep.net_metrics.sharpe.toFixed(2), s: `Gross: ${rep.gross_metrics.sharpe.toFixed(2)}`, c: rep.net_metrics.sharpe >= 0.5 ? 'var(--success)' : 'var(--error)' },
      { l: 'Net CAGR', v: `${rep.net_metrics.cagr >= 0 ? '+' : ''}${rep.net_metrics.cagr.toFixed(1)}%`, s: `Gross: ${rep.gross_metrics.cagr >= 0 ? '+' : ''}${rep.gross_metrics.cagr.toFixed(1)}%`, c: rep.net_metrics.cagr > 0 ? 'var(--success)' : 'var(--error)' },
      { l: 'Max Drawdown', v: `${rep.net_metrics.max_drawdown.toFixed(1)}%`, s: `Raw: ${rep.raw_metrics.max_drawdown.toFixed(1)}%`, c: Math.abs(rep.net_metrics.max_drawdown) <= 18 ? 'var(--fg)' : 'var(--error)' },
      { l: 'Cost Breakeven', v: `${rep.cost_sweep.breakeven_bps.toFixed(1)} bps`, s: `Turnover: ${rep.cost_sweep.annual_turnover.toFixed(0)}%/yr`, c: rep.cost_sweep.breakeven_bps >= 15 ? 'var(--success)' : 'var(--error)' },
      { l: 'Deflated Sharpe', v: rep.stats.dsr.toFixed(2), s: `p = ${rep.stats.placebo_pval.toFixed(3)} (${rep.stats.num_trials} trials)`, c: rep.stats.dsr >= 0.5 ? 'var(--success)' : 'var(--error)' },
    ];
    $('kpi-strip').innerHTML = kpis.map(k => `
      <div class="card">
        <div class="muted" style="font-size:12px">${k.l}</div>
        <div class="kpi-val mono" style="color:${k.c}">${k.v}</div>
        <div class="kpi-sub mono">${k.s}</div>
      </div>`).join('');

    renderEquityCharts(rep);

    $('scorecard-ratio').textContent = `${passN} PASS · ${warnN} WARN · ${failN} FAIL`;
    $('scorecard-list').innerHTML = rep.audits.map(a => `
      <button type="button" data-jump="${a.screen}" class="audit-row jump-btn">
        <div>
          <div style="font-weight:600;font-size:12.5px">${a.name}</div>
          <div class="mono muted" style="font-size:11.5px">${a.metric}</div>
        </div>
        <span class="badge ${badgeClass(a.status)}">${a.status}</span>
      </button>`).join('');

    // Screen 2: Hypothesis
    $('hyp-thesis').textContent = rep.thesis;
    $('param-controls').innerHTML = rep.param_defs.map(p => `
      <div class="control-row">
        <label>
          <span style="font-weight:600">${p.label}</span>
          <span id="pval-${p.key}" class="mono" style="color:var(--primary);font-weight:700">${p.value}${p.unit}</span>
        </label>
        <input type="range" data-param="${p.key}" data-unit="${p.unit}" min="${p.min}" max="${p.max}" step="${p.step}" value="${p.value}" />
      </div>`).join('');
    $('param-controls').querySelectorAll('input[data-param]').forEach(inp => {
      inp.addEventListener('input', e => {
        const key = e.target.dataset.param;
        const val = parseFloat(e.target.value);
        state.params[key] = val;
        $('pval-' + key).textContent = val + (e.target.dataset.unit || '');
      });
    });

    $('kill-criteria-list').innerHTML = rep.kill_checks.map(k => `
      <div class="audit-row" style="cursor:default">
        <span style="font-weight:600;font-size:12.5px">${k.rule}</span>
        <div style="display:flex;align-items:center;gap:8px">
          <span class="mono muted">${k.actual}</span>
          <span class="badge ${badgeClass(k.status)}">${k.status}</span>
        </div>
      </div>`).join('');

    // Screen 3: Gauntlet
    renderCostSweep(rep);
    renderWalkForward(rep);

    $('canary-badge').className = 'badge ' + badgeClass(rep.leakage.status);
    $('canary-badge').textContent = rep.leakage.status === 'PASS' ? 'PASS · 0 LEAKS' : 'FAIL · LEAK FOUND';
    $('canary-table').innerHTML = rep.leakage.rows.map(r => `
      <div class="audit-row mono" style="cursor:default;padding:7px 10px;font-size:12px">
        <span>${r.cutoff_date}</span>
        <span class="muted">${r.shock}</span>
        <span style="font-weight:700;color:${r.passed ? 'var(--success)' : 'var(--error)'}">Δ ${r.max_delta.toExponential(2)}</span>
      </div>`).join('');

    const st = rep.stats;
    $('stats-badge').className = 'badge ' + badgeClass(st.status);
    $('stats-badge').textContent = st.status;
    $('stats-panel').innerHTML = `
      <div style="padding:12px;border-radius:8px;background:var(--bg);border:1px solid var(--border);display:flex;flex-direction:column;gap:8px">
        <div class="sb-kv"><span class="muted">Deflated Sharpe Ratio</span><span class="mono" style="font-weight:800;color:${statusColor(st.status)}">${st.dsr.toFixed(2)}</span></div>
        <div class="bar-track"><div class="bar-fill" style="width:${Math.max(4, Math.min(100, st.dsr * 100))}%;background:${statusColor(st.status)}"></div></div>
        <div class="muted" style="font-size:11.5px">Adjusted for ${st.num_trials} trials · Skew ${st.skewness.toFixed(2)} · Kurtosis ${st.kurtosis.toFixed(1)}</div>
      </div>
      <div style="padding:12px;border-radius:8px;background:var(--bg);border:1px solid var(--border);display:flex;flex-direction:column;gap:6px">
        <div class="sb-kv"><span class="muted">Block Bootstrap 95% CI</span><span class="mono">[${st.ci_low.toFixed(2)}, ${st.ci_high.toFixed(2)}]</span></div>
        <div class="sb-kv"><span class="muted">Placebo Signal p-value</span><span class="mono" style="font-weight:700">p = ${st.placebo_pval.toFixed(3)}</span></div>
      </div>`;

    // Screen 4: Heatmap & Regimes
    const hm = rep.heatmap;
    $('heat-axes').textContent = `${hm.row_axis} (rows) vs ${hm.col_axis} (cols) · Outlined = active`;
    $('plateau-score').textContent = `Plateau: ${hm.plateau_pct.toFixed(0)}% (${hm.passing_cells}/${hm.total_cells})`;
    let gridHtml = `<div class="heatmap mono" style="grid-template-columns:56px repeat(${hm.col_labels.length}, minmax(48px, 1fr))"><div></div>`;
    gridHtml += hm.col_labels.map(c => `<div class="muted" style="text-align:center;padding:4px 0">${c}</div>`).join('');
    hm.values.forEach((row, r) => {
      gridHtml += `<div class="muted" style="display:flex;align-items:center;justify-content:flex-end;padding-right:8px">${hm.row_labels[r]}</div>`;
      row.forEach((val, c) => {
        const isSel = r === hm.selected_row && c === hm.selected_col;
        const col = val >= 0.7 ? 'var(--success)' : val >= 0.5 ? 'var(--chart-1)' : val >= 0.15 ? 'var(--warning)' : 'var(--error)';
        gridHtml += `<div class="heat-cell ${isSel ? 'selected' : ''}" data-r="${hm.row_labels[r]}" data-c="${hm.col_labels[c]}" data-v="${val.toFixed(2)}" data-sel="${isSel ? '1' : '0'}" style="background:color-mix(in srgb, ${col} 22%, transparent);color:${col}">${val.toFixed(2)}</div>`;
      });
    });
    gridHtml += '</div>';
    $('heatmap-container').innerHTML = gridHtml;
    $('heatmap-container').querySelectorAll('.heat-cell').forEach(cell => {
      cell.addEventListener('mouseenter', () => {
        const v = parseFloat(cell.dataset.v);
        $('heat-hover-info').textContent = `Cell (${cell.dataset.r}, ${cell.dataset.c}) → Net Sharpe ${v.toFixed(2)} · ${v >= 0.5 ? 'Passes kill floor' : 'Below kill floor'}${cell.dataset.sel === '1' ? ' [SELECTED]' : ''}`;
      });
    });

    $('loo-bars').innerHTML = rep.regimes.loo.map(item => {
      const pct = Math.max(4, Math.min(100, ((item.sharpe + 0.8) / 2.2) * 100));
      const col = item.sharpe >= 0.5 ? 'var(--success)' : item.sharpe >= 0 ? 'var(--warning)' : 'var(--error)';
      return `
        <div style="display:flex;flex-direction:column;gap:5px">
          <div class="sb-kv"><span style="font-weight:600">${item.label}</span><span class="mono" style="font-weight:700;color:${col}">Sharpe ${item.sharpe.toFixed(2)}</span></div>
          <div class="bar-track"><div class="bar-fill" style="width:${pct.toFixed(1)}%;background:${col}"></div></div>
        </div>`;
    }).join('');

    $('regime-tbody').innerHTML = rep.regimes.regimes.map(r => `
      <tr>
        <td style="font-family:inherit;font-weight:600">${r.name}</td>
        <td class="muted">${r.period}</td>
        <td class="num">${r.net_ret >= 0 ? '+' : ''}${r.net_ret.toFixed(1)}%</td>
        <td class="num" style="font-weight:700;color:${r.sharpe >= 0 ? 'var(--success)' : 'var(--error)'}">${r.sharpe.toFixed(2)}</td>
        <td class="num muted">${r.max_dd.toFixed(1)}%</td>
        <td class="num">${r.hit_rate.toFixed(1)}%</td>
      </tr>`).join('');

    // Screen 5: Overlay & Waterfall
    const r = rep.raw_metrics, o = rep.overlay_metrics;
    const ovRows = [
      ['Net Sharpe', r.sharpe.toFixed(2), o.sharpe.toFixed(2), (o.sharpe - r.sharpe >= 0 ? '+' : '') + (o.sharpe - r.sharpe).toFixed(2), o.sharpe >= r.sharpe],
      ['Max Drawdown', r.max_drawdown.toFixed(1) + '%', o.max_drawdown.toFixed(1) + '%', (o.max_drawdown - r.max_drawdown >= 0 ? '+' : '') + (o.max_drawdown - r.max_drawdown).toFixed(1) + '%', o.max_drawdown >= r.max_drawdown],
      ['Annualized Vol', r.ann_vol.toFixed(1) + '%', o.ann_vol.toFixed(1) + '%', (o.ann_vol - r.ann_vol).toFixed(1) + '%', o.ann_vol <= r.ann_vol],
      ['Net CAGR', r.cagr.toFixed(1) + '%', o.cagr.toFixed(1) + '%', (o.cagr - r.cagr >= 0 ? '+' : '') + (o.cagr - r.cagr).toFixed(1) + '%', o.cagr >= r.cagr],
      ['Annual Turnover', r.annual_turnover.toFixed(0) + '%', o.annual_turnover.toFixed(0) + '%', (o.annual_turnover - r.annual_turnover).toFixed(0) + '%', o.annual_turnover <= r.annual_turnover],
      ['95% Daily CVaR', r.cvar_95.toFixed(2) + '%', o.cvar_95.toFixed(2) + '%', (o.cvar_95 - r.cvar_95 >= 0 ? '+' : '') + (o.cvar_95 - r.cvar_95).toFixed(2) + '%', o.cvar_95 >= r.cvar_95],
    ];
    $('overlay-tbody').innerHTML = ovRows.map(([m, rv, ov, dv, good]) => `
      <tr>
        <td style="font-family:inherit;font-weight:600">${m}</td>
        <td class="num muted">${rv}</td>
        <td class="num" style="font-weight:700">${ov}</td>
        <td class="num" style="font-weight:700;color:${good ? 'var(--success)' : 'var(--warning)'}">${dv}</td>
      </tr>`).join('');

    const maxAbs = Math.max(1, ...rep.waterfall.map(w => Math.abs(w.value)));
    $('waterfall-chart').innerHTML = rep.waterfall.map(w => {
      const col = w.type === 'pos' ? 'var(--success)' : w.type === 'neg' ? 'var(--error)' : 'var(--primary)';
      const pct = Math.max(3, (Math.abs(w.value) / maxAbs) * 100);
      return `
        <div style="display:flex;flex-direction:column;gap:4px">
          <div class="sb-kv"><span style="${w.type === 'net' ? 'font-weight:700' : 'color:var(--muted)'}">${w.label}</span><span class="mono" style="font-weight:700;color:${col}">${w.value >= 0 ? '+' : ''}${w.value.toFixed(2)}%</span></div>
          <div class="bar-track"><div class="bar-fill" style="width:${pct.toFixed(1)}%;background:${col}"></div></div>
        </div>`;
    }).join('');

    renderTrades(rep);

    document.querySelectorAll('.jump-btn').forEach(btn => {
      btn.onclick = () => switchScreen(btn.dataset.jump);
    });
  }

  function renderVault(v) {
    state.vault = v;
    $('sb-seed').textContent = `Seed: 0x${v.seed.toString(16).toUpperCase()} · ${v.instruments.length} Instruments · ${v.total_bars.toLocaleString()} Trading Days`;
    $('vault-meta').textContent = `${v.instruments.length} instruments · ${(v.instruments.length * v.total_bars).toLocaleString()} bars · ${v.issues.length} hygiene issues`;
    $('data-tbody').innerHTML = v.instruments.map(inst => `
      <tr>
        <td style="font-weight:700">${inst.symbol}</td>
        <td style="font-family:inherit" class="muted">${inst.asset_class}</td>
        <td class="muted">${inst.start_date} → ${inst.end_date}</td>
        <td class="num">${inst.bars.toLocaleString()}</td>
        <td style="font-family:inherit">${inst.corp_actions}</td>
        <td style="font-family:inherit" class="muted">${inst.source}</td>
        <td class="num"><span class="badge pass">${inst.health}</span></td>
      </tr>`).join('');
  }

  function selectStudy(id) {
    state.studyId = id;
    const study = state.studies.find(s => s.id === id);
    if (study) {
      state.params = {};
      study.params.forEach(p => { state.params[p.key] = p.value; });
      $('kill-min-sharpe').value = study.default_kills.min_net_sharpe.toFixed(2);
      $('kill-min-bps').value = study.default_kills.min_breakeven_bps;
      $('kill-max-dd').value = study.default_kills.max_drawdown_pct;
      $('kill-trials').value = study.default_kills.num_trials;
    }
    runActiveStudy(false);
  }

  async function bootstrap() {
    const api = appAPI();
    if (!api) {
      $('engine-timing').textContent = 'Run inside falsify.exe';
      return;
    }
    state.studies = await api.ListStudies();
    $('study-select').innerHTML = state.studies.map((s, idx) => `<option value="${s.id}">0${idx + 1} · ${s.name}</option>`).join('');
    const v = await api.ListVault();
    renderVault(v);
    selectStudy(state.studies[0].id);
  }

  // Wire UI Events
  document.querySelectorAll('.nav-btn').forEach(btn => btn.addEventListener('click', () => switchScreen(btn.dataset.screen)));
  $('study-select').addEventListener('change', e => selectStudy(e.target.value));
  $('btn-run').addEventListener('click', () => runActiveStudy(true));
  $('btn-apply-params').addEventListener('click', () => { switchScreen('overview'); runActiveStudy(true); });

  $('btn-theme').addEventListener('click', () => {
    const light = document.body.classList.toggle('light');
    $('btn-theme').textContent = light ? 'Dark Mode' : 'Light Mode';
  });

  $('btn-export').addEventListener('click', async () => {
    const api = appAPI();
    if (!api) return;
    try {
      const path = await api.ExportDossier(state.studyId);
      showToast('Exported dossier → ' + path);
    } catch (err) {
      showToast('Export failed: ' + err);
    }
  });

  document.querySelectorAll('.series-toggle').forEach(btn => btn.addEventListener('click', () => {
    const k = btn.dataset.series;
    state.series[k] = !state.series[k];
    if (!Object.values(state.series).some(Boolean)) state.series[k] = true;
    document.querySelectorAll('.series-toggle').forEach(b => b.classList.toggle('active', state.series[b.dataset.series]));
    if (state.report) renderEquityCharts(state.report);
  }));

  $('cost-slider').addEventListener('input', e => {
    state.costBps = Number(e.target.value);
    $('cost-slider-val').textContent = state.costBps + ' bps';
    $('sb-cost').textContent = state.costBps + ' bps';
    if (state.report) renderCostSweep(state.report);
  });
  $('cost-slider').addEventListener('change', () => runActiveStudy(false));

  document.querySelectorAll('.lag-btn').forEach(btn => btn.addEventListener('click', () => {
    state.lag = Number(btn.dataset.lag);
    document.querySelectorAll('.lag-btn').forEach(b => b.classList.toggle('active', Number(b.dataset.lag) === state.lag));
    if (state.report) renderCostSweep(state.report);
  }));

  ['toggle-vol', 'toggle-dd', 'toggle-buf'].forEach(id => $(id).addEventListener('change', () => runActiveStudy(false)));
  $('trade-filter').addEventListener('input', e => {
    state.tradeFilter = e.target.value;
    if (state.report) renderTrades(state.report);
  });

  $('btn-import-csv').addEventListener('click', async () => {
    const api = appAPI();
    if (!api) return;
    try {
      const v = await api.ImportCSVDialog();
      renderVault(v);
      showToast(`Vault updated: ${v.instruments.length} instruments loaded.`);
      runActiveStudy(false);
    } catch (err) {
      showToast('CSV import error: ' + err);
    }
  });

  $('btn-hygiene').addEventListener('click', async () => {
    const api = appAPI();
    if (!api) return;
    const issues = await api.RunDataHygiene();
    showToast(issues && issues.length ? `Hygiene flagged ${issues.length} issue(s): ${issues[0]}` : 'Data hygiene passed: 0 gaps, 0 NaNs, strictly monotonic dates.');
  });

  $('btn-regen-synth').addEventListener('click', async () => {
    const api = appAPI();
    if (!api) return;
    const nextSeed = Math.floor(Math.random() * 0xFFFFFF) + 1;
    const v = await api.RegenerateSynthetic(nextSeed);
    renderVault(v);
    showToast(`Generated new synthetic market vault (seed 0x${nextSeed.toString(16).toUpperCase()})`);
    runActiveStudy(false);
  });

  window.addEventListener('DOMContentLoaded', bootstrap);
})();
