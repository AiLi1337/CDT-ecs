(function (root, factory) {
  const api = factory(root);
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.ECSCharts = api;
})(typeof globalThis !== 'undefined' ? globalThis : this, function (root) {
  'use strict';

  const instances = new WeakMap();

  const stylePalette = (dark, style) => {
    switch (style) {
      case 'minimal':
        return { text: dark ? '#8e8e86' : '#666660', ink: dark ? '#f2f2ee' : '#111110', grid: dark ? '#262623' : '#e4e4de', tooltipBg: dark ? '#161615' : '#ffffff', line: dark ? '#f2f2ee' : '#111110', point: dark ? '#ff5630' : '#d9381e', fillTop: dark ? 'rgba(242,242,238,0.08)' : 'rgba(17,17,16,0.06)', fillBottom: 'transparent', smooth: 0, width: 1.75, symbol: 'rect', symbolSize: 5, splitType: 'solid', shadowBlur: 0 };
      case 'tech':
        return { text: dark ? '#6e94b8' : '#4a6785', ink: dark ? '#e4f3ff' : '#091e36', grid: dark ? 'rgba(0,229,255,0.13)' : 'rgba(0,98,209,0.14)', tooltipBg: dark ? '#081526' : '#f4f9ff', line: dark ? '#00e5ff' : '#0062d1', point: dark ? '#00f59b' : '#00875a', fillTop: dark ? 'rgba(0,229,255,0.28)' : 'rgba(0,98,209,0.18)', fillBottom: 'transparent', smooth: 0.08, width: 2.3, symbol: 'diamond', symbolSize: 7, splitType: 'dashed', shadowBlur: dark ? 10 : 0, shadowColor: 'rgba(0,229,255,0.55)' };
      case 'flat':
        return { text: dark ? '#94a3b8' : '#5b6b82', ink: dark ? '#f1f5f9' : '#1e293b', grid: dark ? '#2d3c52' : '#dce4ef', tooltipBg: dark ? '#1f293a' : '#ffffff', line: dark ? '#3b82f6' : '#2563eb', point: '#f97316', fillTop: dark ? 'rgba(59,130,246,0.18)' : 'rgba(37,99,235,0.14)', fillBottom: 'flat', smooth: 0, width: 3.1, symbol: 'circle', symbolSize: 7, splitType: 'solid', shadowBlur: 0 };
      case 'apple':
        return { text: dark ? '#98989d' : '#6e6e73', ink: dark ? '#f5f5f7' : '#1d1d1f', grid: dark ? 'rgba(255,255,255,0.09)' : 'rgba(60,60,67,0.09)', tooltipBg: dark ? 'rgba(36,36,38,0.95)' : 'rgba(255,255,255,0.96)', line: dark ? '#0a84ff' : '#007aff', point: dark ? '#0a84ff' : '#007aff', fillTop: dark ? 'rgba(10,132,255,0.30)' : 'rgba(0,122,255,0.22)', fillBottom: 'transparent', smooth: 0.38, width: 2.6, symbol: 'circle', symbolSize: 6, splitType: 'solid', shadowBlur: 0 };
      case 'aurora':
        return { text: dark ? '#9ca3c7' : '#635c85', ink: dark ? '#f3f0ff' : '#1f1938', grid: dark ? 'rgba(139,92,246,0.16)' : 'rgba(124,58,237,0.12)', tooltipBg: dark ? '#151329' : '#ffffff', line: dark ? '#a855f7' : '#7c3aed', point: '#ec4899', fillTop: dark ? 'rgba(168,85,247,0.32)' : 'rgba(124,58,237,0.20)', fillBottom: dark ? 'rgba(6,182,212,0.02)' : 'transparent', smooth: 0.42, width: 2.7, symbol: 'circle', symbolSize: 6, splitType: 'dashed', shadowBlur: dark ? 12 : 0, shadowColor: 'rgba(236,72,153,0.45)' };
      case 'cyber':
        return { text: dark ? '#9e9ab0' : '#57534e', ink: dark ? '#fcee0a' : '#141218', grid: dark ? 'rgba(255,0,85,0.18)' : 'rgba(20,18,24,0.12)', tooltipBg: dark ? '#110e1a' : '#fffef5', line: dark ? '#fcee0a' : '#e11d48', point: '#00f0ff', fillTop: dark ? 'rgba(252,238,10,0.24)' : 'rgba(225,29,72,0.16)', fillBottom: 'transparent', smooth: 0, width: 2.5, symbol: 'triangle', symbolSize: 7, splitType: 'dashed', shadowBlur: dark ? 8 : 0, shadowColor: 'rgba(252,238,10,0.5)' };
      case 'inkgold':
        return { text: dark ? '#9c9282' : '#736857', ink: dark ? '#f5efe4' : '#211c15', grid: dark ? 'rgba(212,175,55,0.14)' : 'rgba(158,119,34,0.14)', tooltipBg: dark ? '#171410' : '#fdfbf7', line: dark ? '#d4af37' : '#9e7722', point: dark ? '#f3e5ab' : '#b8860b', fillTop: dark ? 'rgba(212,175,55,0.25)' : 'rgba(158,119,34,0.16)', fillBottom: 'transparent', smooth: 0.28, width: 2.2, symbol: 'diamond', symbolSize: 6, splitType: 'solid', shadowBlur: 0 };
      case 'botanical':
        return { text: dark ? '#8bb39d' : '#516d5d', ink: dark ? '#ecf6ef' : '#162d21', grid: dark ? 'rgba(82,183,136,0.14)' : 'rgba(45,106,79,0.13)', tooltipBg: dark ? '#111d17' : '#ffffff', line: dark ? '#52b788' : '#2d6a4f', point: dark ? '#e09f6d' : '#c97b4b', fillTop: dark ? 'rgba(82,183,136,0.26)' : 'rgba(45,106,79,0.16)', fillBottom: 'transparent', smooth: 0.32, width: 2.4, symbol: 'circle', symbolSize: 6, splitType: 'solid', shadowBlur: 0 };
      case 'oceanic':
        return { text: dark ? '#7fa7c4' : '#4a6b82', ink: dark ? '#e8f7ff' : '#08263a', grid: dark ? 'rgba(34,211,238,0.14)' : 'rgba(3,105,161,0.13)', tooltipBg: dark ? '#081829' : '#f8fcff', line: dark ? '#22d3ee' : '#0369a1', point: '#fb7185', fillTop: dark ? 'rgba(34,211,238,0.28)' : 'rgba(14,165,233,0.18)', fillBottom: 'transparent', smooth: 0.36, width: 2.5, symbol: 'diamond', symbolSize: 6, splitType: 'dashed', shadowBlur: dark ? 10 : 0, shadowColor: 'rgba(34,211,238,0.4)' };
      case 'sakura':
        return { text: dark ? '#b89ab0' : '#7a5c6e', ink: dark ? '#fdf0f5' : '#2b1b24', grid: dark ? 'rgba(244,114,182,0.15)' : 'rgba(214,69,113,0.13)', tooltipBg: dark ? '#1d1321' : '#fffafc', line: dark ? '#f472b6' : '#d64571', point: dark ? '#e6b86a' : '#c58a2d', fillTop: dark ? 'rgba(244,114,182,0.27)' : 'rgba(214,69,113,0.16)', fillBottom: 'transparent', smooth: 0.34, width: 2.4, symbol: 'circle', symbolSize: 6, splitType: 'dashed', shadowBlur: 0 };
      default:
        return { text: dark ? '#c4c7e4' : '#766261', ink: dark ? '#fff5ee' : '#362a30', grid: dark ? '#3b3e5b' : '#eee5dd', tooltipBg: dark ? '#282a46' : '#fffdf9', line: dark ? '#ffb278' : '#e26f32', point: dark ? '#ffb278' : '#e26f32', fillTop: dark ? '#ffac6f54' : '#ffb07764', fillBottom: 'transparent', smooth: 0.16, width: 2.8, symbol: 'circle', symbolSize: 6, splitType: 'dashed', shadowBlur: 0 };
    }
  };

  const ensureChart = (el) => {
    if (!el || !root.echarts) return null;
    const entry = instances.get(el);
    if (entry && !entry.chart.isDisposed()) return entry.chart;
    const chart = root.echarts.init(el);
    const ro = typeof ResizeObserver !== 'undefined' ? new ResizeObserver(() => { if (!chart.isDisposed()) chart.resize(); }) : null;
    ro?.observe(el);
    instances.set(el, { chart, ro });
    return chart;
  };

  const dispose = (el) => {
    const entry = el && instances.get(el);
    if (!entry) return;
    entry.ro?.disconnect();
    if (!entry.chart.isDisposed()) entry.chart.dispose();
    instances.delete(el);
  };

  const renderTrafficTrend = (el, points, mode = '24h', isDark = true, uiStyle = '') => {
    const chart = ensureChart(el);
    if (!chart) return;
    const resolved = uiStyle || root.document?.documentElement?.getAttribute('data-style') || 'classic';
    const c = stylePalette(isDark, resolved);
    const list = Array.isArray(points) ? points : [];
    const labels = list.map((p) => (mode === '24h' ? p.time : (p.date || '').slice(5)));
    const values = list.map((p) => (p.value == null ? null : Number(Number(p.value).toFixed(3))));
    const areaColor = c.fillBottom === 'flat'
      ? c.fillTop
      : { type: 'linear', x: 0, y: 0, x2: 0, y2: 1, colorStops: [{ offset: 0, color: c.fillTop }, { offset: 1, color: c.fillBottom }] };

    chart.setOption({
      animation: !root.matchMedia?.('(prefers-reduced-motion: reduce)').matches && !root.document?.querySelector('.no-motion'),
      animationDuration: 420,
      animationDurationUpdate: 280,
      animationEasing: 'cubicOut',
      grid: { left: 8, right: 14, top: 16, bottom: 5, containLabel: true },
      xAxis: { type: 'category', data: labels, boundaryGap: false, axisLine: { show: resolved === 'minimal', lineStyle: { color: c.grid } }, axisTick: { show: false }, axisLabel: { color: c.text, fontSize: 11, hideOverlap: true, margin: 12 } },
      yAxis: { type: 'value', scale: true, splitNumber: 4, axisLabel: { color: c.text, fontSize: 11, formatter: '{value} GB' }, splitLine: { lineStyle: { color: c.grid, type: c.splitType } } },
      tooltip: {
        trigger: 'axis', confine: true, renderMode: 'richText',
        backgroundColor: c.tooltipBg, borderColor: c.grid,
        axisPointer: { type: 'line', lineStyle: { color: c.point, width: 1, opacity: 0.55, type: resolved === 'minimal' ? 'solid' : 'dashed' } },
        textStyle: { color: c.ink, fontSize: 12 },
        valueFormatter: (v) => (v == null ? '—' : v + ' GB')
      },
      series: [{
        name: '本月累计出站', type: 'line', data: values, showSymbol: values.length < 9,
        smooth: c.smooth, symbol: c.symbol, symbolSize: c.symbolSize,
        emphasis: { scale: 1.35 },
        lineStyle: { width: c.width, color: c.line, shadowBlur: c.shadowBlur || 0, shadowColor: c.shadowColor || 'transparent' },
        itemStyle: { color: c.point },
        areaStyle: { color: areaColor }
      }]
    }, { notMerge: true });
  };

  return { renderTrafficTrend, dispose };
});
