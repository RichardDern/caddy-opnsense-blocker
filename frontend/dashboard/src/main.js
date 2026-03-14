import Chart from 'chart.js/auto'

const recentHours = 24;
const sourcePalette = ['#38bdf8', '#22c55e', '#f59e0b', '#a78bfa', '#f97316', '#14b8a6', '#ec4899', '#60a5fa', '#84cc16', '#ef4444'];
const dashboardCharts = { activity: null, methods: null, bots: null };

if (typeof Chart !== 'undefined') {
  Chart.defaults.color = '#cbd5e1';
  Chart.defaults.borderColor = '#1e293b';
  Chart.defaults.font.family = 'system-ui, sans-serif';
  Chart.defaults.animation = false;
}

function escapeHtml(value) {
  return String(value ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

function formatBytes(value) {
  const bytes = Number(value || 0);
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return '0 B';
  }
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let amount = bytes;
  let unitIndex = 0;
  while (amount >= 1024 && unitIndex < units.length - 1) {
    amount /= 1024;
    unitIndex += 1;
  }
  const digits = amount >= 10 || unitIndex === 0 ? 0 : 1;
  return amount.toFixed(digits) + ' ' + units[unitIndex];
}

function colorForSource(sourceName) {
  const input = String(sourceName || 'unknown');
  let hash = 0;
  for (let index = 0; index < input.length; index += 1) {
    hash = ((hash << 5) - hash) + input.charCodeAt(index);
    hash |= 0;
  }
  return sourcePalette[Math.abs(hash) % sourcePalette.length];
}

function destroyDashboardChart(key) {
  if (dashboardCharts[key]) {
    dashboardCharts[key].destroy();
    dashboardCharts[key] = null;
  }
}

function mountDashboardChart(key, canvasId, config) {
  destroyDashboardChart(key);
  if (typeof Chart === 'undefined') {
    return;
  }
  const canvas = document.getElementById(canvasId);
  if (!canvas) {
    return;
  }
  dashboardCharts[key] = new Chart(canvas, config);
}

function formatRequestCount(value) {
  const count = Number(value || 0);
  return count + (count === 1 ? ' request' : ' requests');
}

function formatBucketTooltipLabel(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return '—';
  }
  return date.toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}

function formatPercent(value, total) {
  const ratio = total > 0 ? (Number(value || 0) / total) * 100 : 0;
  if (!Number.isFinite(ratio)) {
    return '0%';
  }
  return (ratio >= 10 || Number.isInteger(ratio) ? ratio.toFixed(0) : ratio.toFixed(1)) + '%';
}

function showChartLoadError(host, message) {
  host.className = 'chart-placeholder';
  host.innerHTML = escapeHtml(message);
}

function botVisual(bot) {
  const candidate = String((bot || {}).provider_id || (bot || {}).name || '').toLowerCase();
  const catalog = [
    { match: ['google'], short: 'G', className: 'google' },
    { match: ['bing', 'microsoft'], short: 'B', className: 'bing' },
    { match: ['apple'], short: 'A', className: 'apple' },
    { match: ['facebook', 'meta'], short: 'M', className: 'meta' },
    { match: ['duckduckgo', 'duckduckbot'], short: 'D', className: 'duckduckgo' },
    { match: ['gptbot', 'openai'], short: 'O', className: 'openai' },
    { match: ['claudebot', 'anthropic'], short: 'C', className: 'anthropic' },
    { match: ['perplexity'], short: 'P', className: 'perplexity' },
    { match: ['semrush'], short: 'S', className: 'semrush' },
    { match: ['yandex'], short: 'Y', className: 'yandex' },
    { match: ['baidu'], short: 'B', className: 'baidu' },
    { match: ['bytespider', 'tiktok'], short: 'T', className: 'bytespider' },
  ];
  for (const entry of catalog) {
    if (entry.match.some(fragment => candidate.includes(fragment))) {
      return entry;
    }
  }
  const name = String((bot || {}).name || '').trim();
  return { short: (name[0] || '?').toUpperCase(), className: 'generic' };
}

function renderBotChip(bot) {
  if (!bot) {
    return '';
  }
  const visual = botVisual(bot);
  const statusClass = bot.verified ? 'verified' : 'hint';
  const title = (bot.name || 'Bot') + (bot.verified ? '' : ' (possible)');
  return '<span class="bot-chip ' + escapeHtml(visual.className) + ' ' + statusClass + '" title="' + escapeHtml(title) + '">' + escapeHtml(visual.short) + '</span>';
}

function buildIPDetailsHref(ip) {
  const current = window.location.pathname + window.location.search + window.location.hash;
  return '/ips/' + encodeURIComponent(ip) + '?back=' + encodeURIComponent(current);
}

function renderTopIPs(items, primaryMetric) {
  const visibleItems = Array.isArray(items) ? items : [];
  if (!visibleItems.length) {
    return '<div class="muted">No matching IP activity in the selected window.</div>';
  }
  return '<ol class="leader-list">' + visibleItems.map(item => {
    const primaryValue = primaryMetric === 'traffic' ? formatBytes(item.traffic_bytes) : String(item.events || 0);
    return [
      '<li class="leader-item">',
      '  <div class="leader-main">',
      '    <div class="ip-cell mono">' + renderBotChip(item.bot) + '<a href="' + buildIPDetailsHref(item.ip) + '">' + escapeHtml(item.ip) + '</a></div>',
      '    <span class="leader-value">' + escapeHtml(primaryValue) + '</span>',
      '  </div>',
      '</li>'
    ].join('');
  }).join('') + '</ol>';
}

function renderTopSources(items) {
  if (!Array.isArray(items) || !items.length) {
    return '<div class="muted">No source activity in the selected window.</div>';
  }
  return '<ol class="leader-list">' + items.map(item => [
    '<li class="leader-item">',
    '  <div class="leader-main">',
    '    <span class="mono">' + escapeHtml(item.source_name || '—') + '</span>',
    '    <span class="leader-value">' + escapeHtml(String(item.events || 0)) + '</span>',
    '  </div>',
    '</li>'
  ].join('')).join('') + '</ol>';
}

function renderTopURLs(items) {
  if (!Array.isArray(items) || !items.length) {
    return '<div class="muted">No URL activity in the selected window.</div>';
  }
  return '<ol class="leader-list">' + items.map(item => {
    const label = ((item.host || '') ? (item.host + item.uri) : (item.uri || '—'));
    return [
      '<li class="leader-item">',
      '  <div class="leader-main">',
      '    <span class="mono">' + escapeHtml(label) + '</span>',
      '    <span class="leader-value">' + escapeHtml(String(item.events || 0)) + '</span>',
      '  </div>',
      '</li>'
    ].join('');
  }).join('') + '</ol>';
}

function renderStats(data) {
  const cards = [
    { className: 'total', label: 'Total events', value: data.total_events },
    { className: 'tracked', label: 'Tracked IPs', value: data.total_ips },
    { className: 'blocked', label: 'Blocked', value: data.blocked_ips },
    { className: 'review', label: 'Review', value: data.review_ips },
    { className: 'allowed', label: 'Allowed', value: data.allowed_ips },
    { className: 'observed', label: 'Observed', value: data.observed_ips },
  ];
  document.getElementById('stats').innerHTML = cards.map(card => [
    '<div class="card ' + escapeHtml(card.className) + '">',
    '  <div class="muted">' + escapeHtml(card.label) + '</div>',
    '  <div class="stat-value">' + escapeHtml(card.value ?? '0') + '</div>',
    '</div>'
  ].join('')).join('');
}

function renderLeaderboards(data) {
  const cards = [
    { title: 'Top bot IPs by events', subtitle: 'Last 24 hours', body: renderTopIPs(data.top_bot_ips_by_events, 'events') },
    { title: 'Top non-bot IPs by events', subtitle: 'Last 24 hours', body: renderTopIPs(data.top_non_bot_ips_by_events, 'events') },
    { title: 'Top bot IPs by traffic', subtitle: 'Last 24 hours', body: renderTopIPs(data.top_bot_ips_by_traffic, 'traffic') },
    { title: 'Top non-bot IPs by traffic', subtitle: 'Last 24 hours', body: renderTopIPs(data.top_non_bot_ips_by_traffic, 'traffic') },
    { title: 'Top sources by events', subtitle: 'Last 24 hours', body: renderTopSources(data.top_sources) },
    { title: 'Top URLs by events', subtitle: 'Last 24 hours', body: renderTopURLs(data.top_urls) },
  ];
  document.getElementById('leaderboards').innerHTML = cards.map(card => [
    '<section class="leader-card">',
    '  <h2>' + escapeHtml(card.title) + '</h2>',
    '  <div class="muted">' + escapeHtml(card.subtitle) + '</div>',
    card.body,
    '</section>'
  ].join('')).join('');
}

function formatBucketLabel(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return '—';
  }
  return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

function renderActivity(data) {
  const buckets = Array.isArray(data.activity_buckets) ? data.activity_buckets : [];
  const chart = document.getElementById('activity-chart');
  const legend = document.getElementById('activity-legend');
  if (!buckets.length) {
    destroyDashboardChart('activity');
    chart.className = 'chart-placeholder';
    chart.innerHTML = 'No activity in the selected window.';
    legend.innerHTML = '';
    return;
  }
  const totalsBySource = new Map();
  let maxTotal = 0;
  for (const bucket of buckets) {
    maxTotal = Math.max(maxTotal, Number(bucket.total_events || 0));
    for (const source of Array.isArray(bucket.sources) ? bucket.sources : []) {
      totalsBySource.set(source.source_name, (totalsBySource.get(source.source_name) || 0) + Number(source.events || 0));
    }
  }
  const orderedSources = [...totalsBySource.entries()].sort((left, right) => right[1] - left[1] || left[0].localeCompare(right[0]));
  legend.innerHTML = orderedSources.map(entry => '<span class="legend-chip"><span class="legend-dot" style="background:' + colorForSource(entry[0]) + '"></span>' + escapeHtml(entry[0]) + '<span class="muted">' + escapeHtml(String(entry[1])) + '</span></span>').join('');
  chart.className = 'activity-shell';
  chart.innerHTML = '<div class="activity-canvas-shell"><canvas id="activity-canvas" aria-label="Activity histogram"></canvas></div>';
  if (typeof Chart === 'undefined') {
    showChartLoadError(chart, 'Chart.js failed to load.');
    return;
  }
  const labels = buckets.map(bucket => formatBucketLabel(bucket.bucket_start));
  const tooltipLabels = buckets.map(bucket => formatBucketTooltipLabel(bucket.bucket_start));
  const datasets = orderedSources.map(entry => {
    const sourceName = entry[0];
    return {
      label: sourceName,
      data: buckets.map(bucket => {
        const source = (Array.isArray(bucket.sources) ? bucket.sources : []).find(item => item.source_name === sourceName);
        return source ? Number(source.events || 0) : 0;
      }),
      backgroundColor: colorForSource(sourceName),
      borderColor: colorForSource(sourceName),
      borderWidth: 0,
      borderRadius: 3,
      borderSkipped: false,
      stack: 'activity',
      maxBarThickness: 28,
    };
  });
  mountDashboardChart('activity', 'activity-canvas', {
    type: 'bar',
    data: { labels, datasets },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      interaction: { mode: 'index', intersect: false },
      plugins: {
        legend: { display: false },
        tooltip: {
          callbacks: {
            title(items) {
              return items.length ? tooltipLabels[items[0].dataIndex] || '' : '';
            },
            label(context) {
              return String(context.dataset.label || 'unknown') + ': ' + formatRequestCount(context.parsed.y);
            },
            footer(items) {
              const total = items.reduce((sum, item) => sum + Number(item.parsed.y || 0), 0);
              return 'Total: ' + formatRequestCount(total);
            },
          },
        },
      },
      scales: {
        x: {
          stacked: true,
          grid: { display: false },
          ticks: { color: '#64748b', autoSkip: true, maxTicksLimit: 8, maxRotation: 0, minRotation: 0 },
        },
        y: {
          stacked: true,
          beginAtZero: true,
          ticks: { color: '#64748b', precision: 0 },
          grid: { color: '#1e293b' },
        },
      },
    },
  });
}

function renderDonut(targetId, chartKey, items, colors, totalLabel) {
  const host = document.getElementById(targetId);
  const visibleItems = (Array.isArray(items) ? items : []).filter(item => Number(item.events || 0) > 0);
  if (!visibleItems.length) {
    destroyDashboardChart(chartKey);
    host.className = 'donut-shell chart-placeholder';
    host.innerHTML = 'No matching requests in the selected window.';
    return;
  }
  const total = visibleItems.reduce((sum, item) => sum + Number(item.events || 0), 0);
  const canvasID = targetId + '-canvas';
  host.className = 'donut-shell';
  host.innerHTML = [
    '<div class="donut-grid">',
    '  <div class="donut-chart-shell">',
    '    <canvas id="' + escapeHtml(canvasID) + '" aria-label="' + escapeHtml(targetId) + ' chart"></canvas>',
    '    <div class="donut-hole"><strong>' + escapeHtml(total) + '</strong><span>' + escapeHtml(totalLabel) + '</span></div>',
    '  </div>',
    '  <ul class="legend-list">',
         visibleItems.map(item => '<li><span class="legend-label"><span class="legend-dot" style="background:' + (colors[item.key || item.method] || '#64748b') + '"></span><span>' + escapeHtml(item.label || item.method || item.key || 'Other') + '</span></span><span class="legend-value">' + escapeHtml(String(item.events || 0)) + '</span></li>').join(''),
    '  </ul>',
    '</div>'
  ].join('');
  if (typeof Chart === 'undefined') {
    showChartLoadError(host, 'Chart.js failed to load.');
    return;
  }
  mountDashboardChart(chartKey, canvasID, {
    type: 'doughnut',
    data: {
      labels: visibleItems.map(item => item.label || item.method || item.key || 'Other'),
      datasets: [{
        data: visibleItems.map(item => Number(item.events || 0)),
        backgroundColor: visibleItems.map(item => colors[item.key || item.method] || '#64748b'),
        borderColor: '#0b1220',
        borderWidth: 2,
        hoverOffset: 8,
      }],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      cutout: '68%',
      plugins: {
        legend: { display: false },
        tooltip: {
          callbacks: {
            label(context) {
              const value = Number(context.parsed || 0);
              return String(context.label || 'Other') + ': ' + formatRequestCount(value) + ' (' + formatPercent(value, total) + ')';
            },
          },
        },
      },
    },
  });
}

function renderMethods(data) {
  const colors = { GET: '#22c55e', POST: '#f59e0b', HEAD: '#38bdf8', PUT: '#a78bfa', DELETE: '#ef4444', PATCH: '#14b8a6', OPTIONS: '#f97316', OTHER: '#64748b' };
  const items = (Array.isArray(data.methods) ? data.methods : []).map(item => ({ method: item.method || 'OTHER', label: item.method || 'OTHER', events: item.events || 0 }));
  renderDonut('methods-chart', 'methods', items, colors, 'requests');
}

function renderBots(data) {
  const colors = { known: '#2563eb', possible: '#f59e0b', other: '#475569' };
  renderDonut('bots-chart', 'bots', Array.isArray(data.bots) ? data.bots : [], colors, 'requests');
}

async function refresh() {
  const response = await fetch('/api/overview?hours=' + recentHours + '&limit=10');
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    return;
  }
  renderStats(payload || {});
  renderActivity(payload || {});
  renderMethods(payload || {});
  renderBots(payload || {});
  renderLeaderboards(payload || {});
}
refresh();
setInterval(refresh, 5000);
