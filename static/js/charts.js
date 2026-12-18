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
        return {
          text: dark ? '#8e8e88' : '#666660',
          ink: dark ? '#f2f2ee' : '#111110',
          grid: dark ? '#262623' : '#e4e4de',
          tooltipBg: dark ? '#161615' : '#ffffff',
          line: dark ? '#f2f2ee' : '#111110',
          point: dark ? '#ff5630' : '#d9381e',
          fillTop: dark ? 'rgba(242,242,238,0.08)' : 'rgba(17,17,16,0.06)',
          fillBottom: 'transparent',
          smooth: 0,
          width: 1.75,
          symbol: 'rect',
          symbolSize: 5,
          splitType: 'solid',
          shadowBlur: 0,
          shadowColor: 'transparent'
        };
      case 'tech':
        return {
          text: dark ? '#6e94b8' : '#4a6785',
          ink: dark ? '#e4f3ff' : '#091e36',
          grid: dark ? 'rgba(0,229,255,0.13)' : 'rgba(0,98,209,0.14)',
          tooltipBg: dark ? '#081526' : '#f4f9ff',
          line: dark ? '#00e5ff' : '#0062d1',
          point: dark ? '#00f59b' : '#00875a',
          fillTop: dark ? 'rgba(0,229,255,0.28)' : 'rgba(0,98,209,0.18)',
          fillBottom: dark ? 'rgba(0,245,155,0.01)' : 'transparent',
          smooth: 0.08,
          width: 2.3,
          symbol: 'diamond',
          symbolSize: 7,
          splitType: 'dashed',
          shadowBlur: dark ? 10 : 0,
          shadowColor: dark ? 'rgba(0,229,255,0.55)' : 'transparent'
        };
      case 'flat':
        return {
          text: dark ? '#94a3b8' : '#5b6b82',
          ink: dark ? '#f1f5f9' : '#1e293b',
          grid: dark ? '#2d3c52' : '#dce4ef',
          tooltipBg: dark ? '#1f293a' : '#ffffff',
          line: dark ? '#3b82f6' : '#2563eb',
          point: '#f97316',
          fillTop: dark ? 'rgba(59,130,246,0.18)' : 'rgba(37,99,235,0.14)',
          fillBottom: dark ? 'rgba(59,130,246,0.18)' : 'rgba(37,99,235,0.14)',
          smooth: 0,
          width: 3.1,
          symbol: 'circle',
          symbolSize: 7,
          splitType: 'solid',
          shadowBlur: 0,
          shadowColor: 'transparent'
        };
      case 'apple':
        return {
          text: dark ? '#98989d' : '#6e6e73',
          ink: dark ? '#f5f5f7' : '#1d1d1f',
          grid: dark ? 'rgba(255,255,255,0.09)' : 'rgba(60,60,67,0.09)',
          tooltipBg: dark ? 'rgba(36,36,38,0.95)' : 'rgba(255,255,255,0.96)',
          line: dark ? '#0a84ff' : '#007aff',
          point: dark ? '#0a84ff' : '#007aff',
          fillTop: dark ? 'rgba(10,132,255,0.30)' : 'rgba(0,122,255,0.22)',
          fillBottom: 'transparent',
          smooth: 0.38,
          width: 2.6,
          symbol: 'circle',
          symbolSize: 6,
          splitType: 'solid',
          shadowBlur: 0,
          shadowColor: 'transparent'
        };
      default:
        return {
          text: dark ? '#c4c7e4' : '#766261',
          ink: dark ? '#fff5ee' : '#362a30',
          grid: dark ? '#3b3e5b' : '#eee5dd',
          tooltipBg: dark ? '#282a46' : '#fffdf9',
          line: dark ? '#ffb278' : '#e26f32',
          point: dark ? '#ffb278' : '#e26f32',
          fillTop: dark ? '#ffac6f54' : '#ffb07764',
          fillBottom: 'transparent',
          smooth: 0.16,
          width: 2.8,
          symbol: 'circle',
          symbolSize: 6,
          splitType: 'dashed',
          shadowBlur: 0,
          shadowColor: 'transparent'
        };
    }
  };

  const ensureChart = (el) => {
    if (!el || !root.echarts) return null;
    let entry = instances.get(el);
    if (entry && !entry.chart.isDisposed()) return entry.chart;
    const chart = root.echarts.init(el);
    let ro = null;
    if (typeof ResizeObserver !== 'undefined') {
      ro = new ResizeObserver(() => {
        if (!chart.isDisposed()) chart.resize();
      });
      ro.observe(el);
    }
    instances.set(el, { chart, ro });
    return chart;
  };

  const dispose = (el) => {
    if (!el) return;
    const entry = instances.get(el);
    if (!entry) return;
    entry.ro?.disconnect();
    if (!entry.chart.isDisposed()) entry.chart.dispose();
    instances.delete(el);
  };

  const renderTrafficTrend = (el, points, mode = '24h', isDark = true, uiStyle = '') => {
    const chart = ensureChart(el);
    if (!chart) return;
    const resolvedStyle = uiStyle || root.document?.documentElement?.getAttribute('data-style') || 'classic';
    const c = stylePalette(isDark, resolvedStyle);
    const list = Array.isArray(points) ? points : [];
    const labels = list.map((p) => (mode === '24h' ? p.time : (p.date || '').slice(5)));
    const values = list.map((p) => (p.value == null ? null : Number(Number(p.value).toFixed(3))));
    const areaColor = resolvedStyle === 'flat'
      ? c.fillTop
      : {
          type: 'linear',
          x: 0, y: 0, x2: 0, y2: 1,
          colorStops: [{ offset: 0, color: c.fillTop }, { offset: 1, color: c.fillBottom }]
        };

    chart.setOption({
      animation: !root.matchMedia?.('(prefers-reduced-motion: reduce)').matches && !root.document?.querySelector('.no-motion'),
      animationDuration: 460,
      animationDurationUpdate: 320,
      animationEasing: 'cubicOut',
      grid: { left: 8, right: 14, top: 16, bottom: 5, containLabel: true },
      xAxis: {
        type: 'category',
        data: labels,
        boundaryGap: false,
        axisLine: { show: resolvedStyle === 'minimal', lineStyle: { color: c.grid } },
        axisTick: { show: false },
        axisLabel: { color: c.text, fontSize: 11, hideOverlap: true, margin: 12 }
      },
      yAxis: {
        type: 'value',
        scale: true,
        splitNumber: 4,
        axisLabel: { color: c.text, fontSize: 11, formatter: '{value} GB' },
        splitLine: { lineStyle: { color: c.grid, type: c.splitType } }
      },
      tooltip: {
        trigger: 'axis',
        confine: true,
        renderMode: 'richText',
        backgroundColor: c.tooltipBg,
        borderColor: c.grid,
        textStyle: { color: c.ink, fontSize: 12 },
        valueFormatter: (v) => (v == null ? '—' : v + ' GB')
      },
      series: [{
        name: '本月累计出站',
        type: 'line',
        data: values,
        showSymbol: values.length < 9 || resolvedStyle === 'minimal' && values.length < 13,
        smooth: c.smooth,
        symbol: c.symbol,
        symbolSize: c.symbolSize,
        lineStyle: {
          width: c.width,
          color: c.line,
          shadowBlur: c.shadowBlur,
          shadowColor: c.shadowColor
        },
        itemStyle: { color: c.point },
        areaStyle: { color: areaColor }
      }]
    }, { notMerge: false });
  };

  return { renderTrafficTrend, dispose };
});
