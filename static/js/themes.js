(function (root, factory) {
  const api = factory(root);
  if (typeof module === 'object' && module.exports) module.exports = api;
  else root.ECSThemes = api;
})(typeof globalThis !== 'undefined' ? globalThis : this, function (root) {
  'use strict';

  const THEMES = [
    {
      id: 'classic',
      name: '经典暖系',
      short: '经典',
      tag: 'Cozy Warm',
      desc: '暖杏手账质感、插画导航与晶砂徽章',
      logo: 'static/img/umaru-avatar.webp',
      hero: 'static/img/umaru-day.webp',
      swatches: ['#FFF8F1', '#FFB36B', '#AC461E', '#157055']
    },
    {
      id: 'minimal',
      name: '极简风',
      short: '极简',
      tag: 'Swiss Minimal',
      desc: '瑞士建筑网格、1px 极细线框与朱砂刻度',
      logo: 'static/img/themes/minimal/logo.webp',
      hero: 'static/img/themes/minimal/hero.webp',
      swatches: ['#F7F7F4', '#FFFFFF', '#111110', '#D9381E']
    },
    {
      id: 'tech',
      name: '科技风',
      short: '科技',
      tag: 'Orbital HUD',
      desc: '深空全息网格、四角战术准星与脉冲光柱',
      logo: 'static/img/themes/tech/logo.webp',
      hero: 'static/img/themes/tech/hero.webp',
      swatches: ['#050A12', '#0A1628', '#00E5FF', '#00F59B']
    },
    {
      id: 'flat',
      name: '扁平风',
      short: '扁平',
      tag: 'Pure Bauhaus',
      desc: '零阴影零渐变、包豪斯高饱和几何色块',
      logo: 'static/img/themes/flat/logo.webp',
      hero: 'static/img/themes/flat/hero.webp',
      swatches: ['#EEF2F7', '#2563EB', '#F97316', '#10B981']
    },
    {
      id: 'apple',
      name: '苹果风',
      short: '苹果',
      tag: 'Liquid Glass',
      desc: 'macOS 液态毛玻璃、超椭圆卡片与灵动光感',
      logo: 'static/img/themes/apple/logo.webp',
      hero: 'static/img/themes/apple/hero.webp',
      swatches: ['#F5F5F7', '#007AFF', '#34C759', '#5856D6']
    }
  ];

  const VALID_IDS = new Set(THEMES.map((t) => t.id));
  const normalizeStyle = (val) => (VALID_IDS.has(val) ? val : 'classic');
  const getThemeMeta = (val) => THEMES.find((t) => t.id === normalizeStyle(val)) || THEMES[0];

  /* =========================================================================
   * 1. MINIMALIST ICON ENGINE — 1.2px Swiss Architectural Drafting Geometry
   *    Square caps, miter joins, razor hairlines + vermilion calibration pips
   * ========================================================================= */
  const MINIMAL_ICONS = {
    dashboard: { p: 'M3 3h8v8H3zM13 3h8v5h-8zM13 10h8v11h-8zM3 13h8v8H3z', dot: [7, 7] },
    instances: { p: 'M3 4h18v6H3zM3 14h18v6H3zM6 7h2M6 17h2', dot: [18, 7] },
    accounts:  { p: 'M3 5h18v14H3zM3 9h18M7 14h5', dot: [17, 14] },
    rotation:  { p: 'M4 7h14l-3-3M20 17H6l3 3M4 12h2M18 12h2', dot: [12, 12] },
    logs:      { p: 'M4 4h16v16H4zM7 8h10M7 12h10M7 16h6', dot: [17, 16] },
    settings:  { p: 'M3 6h18M3 12h18M3 18h18M8 4v4M16 10v4M10 16v4', dot: [16, 12] },
    list:      { p: 'M3 6h18M3 12h18M3 18h18', dot: [5, 6] },
    pool:      { p: 'M3 5h18v14H3zM3 12h18M12 5v14', dot: [16.5, 8.5] },
    about:     { p: 'M4 4h16v16H4zM12 11v6', dot: [12, 8] },
    trend:     { p: 'M3 19V5M3 19h18M6 15l4-4 4 2 5-6', dot: [19, 7] },
    today:     { p: 'M4 5h16v15H4zM4 9h16M8 3v4M16 3v4', dot: [12, 14] },
    yesterday: { p: 'M4 5h16v15H4zM4 9h16M9 14l-2-2 2-2M7 12h8' },
    protect:   { p: 'M5 4h14v9l-7 7-7-7zM9 11l2 2 4-4', dot: [12, 6.5] },
    cup:       { p: 'M5 5h11v9H5zM16 7h3v4h-3M4 18h13' },
    cost:      { p: 'M4 4h16v16H4zM9 8l3 4 3-4M8 13h8M8 16h8M12 12v6', dot: [17, 7] },
    balance:   { p: 'M12 4v16M5 8h14M5 8l-2 5h4zM19 8l-2 5h4zM8 20h8' },
    automation:{ p: 'M12 3v3M12 18v3M3 12h3M18 12h3M6 6h12v12H6z', dot: [12, 12] },
    ddns:      { p: 'M3 12h18M12 3v18M5 5h14v14H5z', dot: [12, 12] },
    notify:    { p: 'M5 17h14M7 17V9h10v8M10 20h4', dot: [12, 5] },
    apikeys:   { p: 'M4 9h7v6H4zM11 12h9M17 12v3M20 12v2', dot: [7.5, 12] },
    security:  { p: 'M5 10h14v10H5zM8 10V6h8v4M12 14v3' },
    brand:     { p: 'M4 4h16v16H4zM4 15l5-5 4 4 3-3 4 4', dot: [15, 8] },
    privacy:   { p: 'M3 12l4-5h10l4 5-4 5H7zM4 4l16 16' },
    reveal:    { p: 'M3 12l4-5h10l4 5-4 5H7zM10 10h4v4h-4z', dot: [12, 12] },
    sun:       { p: 'M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M19 5l-2 2M7 17l-2 2M8 8h8v8H8z' },
    moon:      { p: 'M15 4h-5v16h5M10 4L5 9v6l5 5' },
    system:    { p: 'M3 4h18v12H3zM8 20h8M12 16v4' },
    search:    { p: 'M4 4h12v12H4zM16 16l4 4' },
    logout:    { p: 'M10 4H4v16h6M9 12h11M16 8l4 4-4 4' },
    add:       { p: 'M12 4v16M4 12h16' },
    create:    { p: 'M12 4v16M4 12h16', dot: [12, 12] },
    edit:      { p: 'M15 4l5 5L8 21H3v-5zM13 6l5 5' },
    save:      { p: 'M4 12l5 5L20 6' },
    remove:    { p: 'M4 6h16M9 6V4h6v2M6 6v14h12V6M10 10v6M14 10v6' },
    copy:      { p: 'M8 4h12v12H8zM4 8v12h12' },
    close:     { p: 'M5 5l14 14M19 5L5 19' },
    up:        { p: 'M12 19V5M6 11l6-6 6 6' },
    down:      { p: 'M12 5v14M6 13l6 6 6-6' },
    back:      { p: 'M20 12H5M11 6l-6 6 6 6' },
    sync:      { p: 'M4 10V5h15M19 5l-3-2M20 14v5H5M5 19l3 2' },
    swap:      { p: 'M4 8h15l-3-3M20 16H5l3 3' },
    send:      { p: 'M3 11l18-7-7 18-3-8z' },
    power:     { p: 'M12 3v9M6 6v13h12V6', dot: [12, 3] },
    stop:      { p: 'M6 6h12v12H6z' },
    download:  { p: 'M12 4v12M7 11l5 5 5-5M4 20h16' },
    upload:    { p: 'M12 16V4M7 9l5-5 5 5M4 20h16' },
    next:      { p: 'M5 12h14M13 6l6 6-6 6' },
    help:      { p: 'M4 4h16v16H4zM9 9h6v3h-3v2', dot: [12, 17] },
    label:     { p: 'M4 4h9l7 7-9 9-7-7z', dot: [8, 8] },
    speed:     { p: 'M4 18h16M5 18l3-9h8l3 9M12 18l4-7', dot: [16, 11] },
    star:      { p: 'M12 3v18M3 12h18M6 6l12 12M18 6L6 18', dot: [12, 12] },
    theme:     { p: 'M4 4h16v16H4zM4 20L20 4', dot: [9, 9] },
    palette:   { p: 'M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z', dot: [16.5, 16.5] }
  };

  /* =========================================================================
   * 2. TECH / SCI-FI HUD ICON ENGINE — Hexagonal FUI & Telemetry Reticles
   *    Corner target brackets, hex cores, radar sweeps & phosphor fills
   * ========================================================================= */
  const TECH_RETICLE = 'M2 6V2h4M18 2h4v4M22 18v4h-4M6 22H2v-4';
  const TECH_ICONS = {
    dashboard: { p: 'M12 3l8 4.5v9L12 21l-8-4.5v-9zM12 12l8-4.5M12 12v9M12 12L4 7.5', f: 'M12 8l4 2.2v4.6L12 17l-4-2.2v-4.6z', hud: true },
    instances: { p: 'M4 6l3-2h10l3 2v4l-3 2H7L4 10zM4 14l3-2h10l3 2v4l-3 2H7l-3-2zM8 8h2M8 16h2M15 8h2M15 16h2', hud: true },
    accounts:  { p: 'M3 7l3-3h12l3 3v10l-3 3H6l-3-3zM3 10h18M12 13l2.5 2-2.5 2-2.5-2z', f: 'M12 13l2.5 2-2.5 2-2.5-2z', hud: true },
    rotation:  { p: 'M12 3l7 4v5M12 21l-7-4v-5M19 7l-3 1M5 17l3-1M9 12l3-3 3 3-3 3z', f: 'M9 12l3-3 3 3-3 3z', hud: true },
    logs:      { p: 'M4 5l2-2h12l2 2v14l-2 2H6l-2-2zM7 9l2 2-2 2M11 13h6M7 17h10', hud: true },
    settings:  { p: 'M12 4l7 4v8l-7 4-7-4V8zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM12 2v2M12 20v2', f: 'M12 10.5a1.5 1.5 0 1 0 0 3 1.5 1.5 0 0 0 0-3z', hud: true },
    list:      { p: 'M4 7h3l2-2h11M4 12h3l2-2h11M4 17h3l2-2h11' },
    pool:      { p: 'M12 3l8 4.5v9L12 21l-8-4.5v-9zM4 12h16M8 9.5h8M8 14.5h8', f: 'M4 12l8 4.5 8-4.5v4.5L12 21l-8-4.5z' },
    about:     { p: 'M12 2l9 5v10l-9 5-9-5V7zM12 11v5M12 8h.02' },
    trend:     { p: 'M3 19h18M4 16l4-5 3 3 5-7 4 2M16 7h4v4', f: 'M4 19l4-8 3 3 5-7 4 2v10z' },
    today:     { p: 'M12 3v3M12 18v3M3 12h3M18 12h3M12 7l5 5-5 5-5-5z', f: 'M12 9l3 3-3 3-3-3z' },
    yesterday: { p: 'M12 4a8 8 0 1 1-6.9 4M4 4v4h4M12 8v4l3 2' },
    protect:   { p: 'M12 2l8 3.5v6.5c0 5-3.5 8.2-8 10-4.5-1.8-8-5-8-10V5.5zM9 12l2 2 4-4', f: 'M12 4.5l5.5 2.4v4.8c0 3.6-2.4 6-5.5 7.4-3.1-1.4-5.5-3.8-5.5-7.4V6.9z' },
    cup:       { p: 'M6 4h12l-1.5 11h-9zM9 15v4M15 15v4M7 19h10M10 8h4', f: 'M7 8h10l-.8 6H7.8z' },
    cost:      { p: 'M12 2l8 4.5v11L12 22l-8-4.5v-11zM9 8l3 3.5L15 8M9 13h6M12 11.5V17' },
    balance:   { p: 'M12 3v18M4 8l8-2 8 2M4 8l3 6H1zM20 8l3 6h-6z' },
    automation:{ p: 'M9 3h6v3H9zM9 18h6v3H9zM3 9h3v6H3zM18 9h3v6h-3zM7 7h10v10H7z', f: 'M9.5 9.5h5v5h-5z' },
    ddns:      { p: 'M12 2l9 10-9 10L3 12zM3 12h18M12 2v20' },
    notify:    { p: 'M12 3l6 4v7l2 2H4l2-2V7zM10 19h4M19 4l2 2M5 4L3 6' },
    apikeys:   { p: 'M7 8l4 4-4 4-4-4zM11 12h10M18 12v3M21 12v2', f: 'M7 9.5L9.5 12 7 14.5 4.5 12z' },
    security:  { p: 'M5 10l2-2h10l2 2v8l-2 2H7l-2-2zM8 8V5l2-2h4l2 2v3M12 13v3', f: 'M7 11h10v7H7z' },
    brand:     { p: 'M12 2l9 5v10l-9 5-9-5V7zM12 7l4.5 2.5v5L12 17l-4.5-2.5v-5z', f: 'M12 7l4.5 2.5v5L12 17l-4.5-2.5v-5z' },
    privacy:   { p: 'M2 12l5-6h10l5 6-5 6H7zM3 3l18 18M10 12l2-2 2 2-2 2z' },
    reveal:    { p: 'M2 12l5-6h10l5 6-5 6H7zM12 8l4 4-4 4-4-4z', f: 'M12 9.5l2.5 2.5-2.5 2.5-2.5-2.5z' },
    sun:       { p: 'M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2.2 2.2M16.8 16.8L19 19M19 5l-2.2 2.2M7.2 16.8L5 19M12 7l5 5-5 5-5-5z' },
    moon:      { p: 'M15 3a9 9 0 1 0 6 13.5A7 7 0 0 1 15 3zM18 4v3M16.5 5.5h3' },
    system:    { p: 'M3 5l2-2h14l2 2v10l-2 2H5l-2-2zM8 21h8M12 17v4M7 10h10' },
    search:    { p: 'M10.5 3l6.5 3.8v7.4L10.5 18 4 14.2V6.8zM15.5 15.5L21 21' },
    logout:    { p: 'M10 3H5L3 5v14l2 2h5M9 12h12M17 8l4 4-4 4' },
    add:       { p: 'M12 4v16M4 12h16M8 4h8M8 20h8' },
    create:    { p: 'M12 3l8 4.5v9L12 21l-8-4.5v-9zM12 8v8M8 12h8' },
    edit:      { p: 'M16 3l5 5-12 12H4v-5zM13 6l5 5' },
    save:      { p: 'M4 12l5 5L20 6M4 17l5 5' },
    remove:    { p: 'M4 6h16M9 6V3h6v3M6 6l1 14h10l1-14M10 10v6M14 10v6' },
    copy:      { p: 'M9 3h10l2 2v10l-2 2H9l-2-2V5zM5 7H3v12l2 2h10v-2' },
    close:     { p: 'M5 5l14 14M19 5L5 19M12 2v2M12 20v2' },
    up:        { p: 'M12 20V4M6 10l6-6 6 6M8 20h8' },
    down:      { p: 'M12 4v16M6 14l6 6 6-6M8 4h8' },
    back:      { p: 'M20 12H4M10 6l-6 6 6 6' },
    sync:      { p: 'M4 11l3-6h11M18 5l-3-3M20 13l-3 6H6M6 19l3 3' },
    swap:      { p: 'M3 8h17l-4-4M21 16H4l4 4' },
    send:      { p: 'M2 11l19-8-6 19-4-7-9-4zM11 15l10-12' },
    power:     { p: 'M12 2v9M7 5.5L4 9v7l4 4h8l4-4V9l-3-3.5' },
    stop:      { p: 'M7 5h10l2 2v10l-2 2H7l-2-2V7z', f: 'M8 8h8v8H8z' },
    download:  { p: 'M12 3v12M7 10l5 5 5-5M4 18l2 2h12l2-2' },
    upload:    { p: 'M12 15V3M7 8l5-5 5 5M4 18l2 2h12l2-2' },
    next:      { p: 'M4 12h15M13 6l6 6-6 6' },
    help:      { p: 'M12 2l9 5v10l-9 5-9-5V7zM9.5 9.5L12 8l2.5 1.5v2L12 13v1M12 17h.02' },
    label:     { p: 'M3 4h9l9 9-8 8-10-10zM8 8h.02' },
    speed:     { p: 'M3 18l2-8 7-5 7 5 2 8zM12 18l4-7', f: 'M6 18l1.5-5 4.5-3 4.5 3 1.5 5z' },
    star:      { p: 'M12 2l3 7 7 3-7 3-3 7-3-7-7-3 7-3z', f: 'M12 6l1.8 4.2L18 12l-4.2 1.8L12 18l-1.8-4.2L6 12l4.2-1.8z' },
    theme:     { p: 'M12 2l9 5v10l-9 5-9-5V7zM12 2v20', f: 'M12 2l9 5v10l-9 5z' },
    palette:   { p: 'M12 2l9 5v10l-9 5-9-5V7zM12 12l9-5M12 12v10M12 12L3 7', f: 'M12 2l9 5-9 5-9-5z' }
  };

  /* =========================================================================
   * 3. FLAT BAUHAUS ICON ENGINE — Pure 2D Solid Color-Blocked Silhouettes
   *    Zero wireframe thin strokes; bold filled circles, blocks, arches & cuts
   * ========================================================================= */
  const FLAT_COLORS = {
    dashboard: ['#2563EB', '#F97316'],
    instances: ['#10B981', '#2563EB'],
    accounts:  ['#F59E0B', '#2563EB'],
    rotation:  ['#7C3AED', '#F97316'],
    logs:      ['#0EA5E9', '#10B981'],
    settings:  ['#EF4444', '#F59E0B']
  };

  const FLAT_SHAPES = {
    dashboard: [
      { tag: 'rect', x: 3, y: 3, width: 8, height: 10, rx: 2, cls: 'f-pri' },
      { tag: 'rect', x: 13, y: 3, width: 8, height: 6, rx: 2, cls: 'f-sec' },
      { tag: 'rect', x: 13, y: 11, width: 8, height: 10, rx: 2, cls: 'f-pri' },
      { tag: 'circle', cx: 7, cy: 17.5, r: 3.5, cls: 'f-sec' }
    ],
    instances: [
      { tag: 'rect', x: 3, y: 4, width: 18, height: 7, rx: 2, cls: 'f-pri' },
      { tag: 'rect', x: 3, y: 13, width: 18, height: 7, rx: 2, cls: 'f-sec' },
      { tag: 'circle', cx: 7, cy: 7.5, r: 1.6, cls: 'f-cut' },
      { tag: 'circle', cx: 7, cy: 16.5, r: 1.6, cls: 'f-cut' }
    ],
    accounts: [
      { tag: 'rect', x: 2, y: 5, width: 20, height: 14, rx: 3, cls: 'f-pri' },
      { tag: 'rect', x: 2, y: 8, width: 20, height: 3.2, cls: 'f-cut' },
      { tag: 'circle', cx: 16.5, cy: 14.8, r: 2.4, cls: 'f-sec' }
    ],
    rotation: [
      { tag: 'path', d: 'M12 3a9 9 0 0 1 9 9h-4a5 5 0 0 0-5-5V3z', cls: 'f-pri' },
      { tag: 'path', d: 'M12 21a9 9 0 0 1-9-9h4a5 5 0 0 0 5 5v4z', cls: 'f-sec' },
      { tag: 'circle', cx: 12, cy: 12, r: 2.8, cls: 'f-pri' }
    ],
    logs: [
      { tag: 'rect', x: 4, y: 3, width: 16, height: 18, rx: 2.5, cls: 'f-pri' },
      { tag: 'rect', x: 7, y: 7, width: 10, height: 2.4, rx: 1, cls: 'f-cut' },
      { tag: 'rect', x: 7, y: 11.2, width: 10, height: 2.4, rx: 1, cls: 'f-cut' },
      { tag: 'rect', x: 7, y: 15.4, width: 6, height: 2.4, rx: 1, cls: 'f-sec' }
    ],
    settings: [
      { tag: 'rect', x: 3, y: 4, width: 18, height: 4, rx: 2, cls: 'f-pri' },
      { tag: 'rect', x: 3, y: 10, width: 18, height: 4, rx: 2, cls: 'f-sec' },
      { tag: 'rect', x: 3, y: 16, width: 18, height: 4, rx: 2, cls: 'f-pri' },
      { tag: 'circle', cx: 9, cy: 6, r: 2.6, cls: 'f-sec' },
      { tag: 'circle', cx: 15, cy: 12, r: 2.6, cls: 'f-pri' },
      { tag: 'circle', cx: 10, cy: 18, r: 2.6, cls: 'f-sec' }
    ],
    trend: [
      { tag: 'rect', x: 3, y: 13, width: 4, height: 8, rx: 1, cls: 'f-sec' },
      { tag: 'rect', x: 10, y: 9, width: 4, height: 12, rx: 1, cls: 'f-pri' },
      { tag: 'rect', x: 17, y: 4, width: 4, height: 17, rx: 1, cls: 'f-pri' }
    ],
    today: [
      { tag: 'rect', x: 3, y: 5, width: 18, height: 16, rx: 2.5, cls: 'f-pri' },
      { tag: 'rect', x: 3, y: 5, width: 18, height: 5, rx: 2, cls: 'f-sec' },
      { tag: 'circle', cx: 12, cy: 15, r: 2.8, cls: 'f-cut' }
    ],
    yesterday: [
      { tag: 'circle', cx: 12, cy: 12, r: 9, cls: 'f-pri' },
      { tag: 'path', d: 'M12 7v5.5l4 2.2-1.2 2-5.2-3V7z', cls: 'f-cut' }
    ],
    protect: [
      { tag: 'path', d: 'M12 2l8 3.5v6c0 5.2-3.4 8.7-8 10.5-4.6-1.8-8-5.3-8-10.5v-6z', cls: 'f-pri' },
      { tag: 'path', d: 'M10.5 15.6L7.2 12.3l1.8-1.8 1.5 1.5 4.5-4.5 1.8 1.8z', cls: 'f-cut' }
    ],
    cup: [
      { tag: 'rect', x: 5, y: 4, width: 11, height: 12, rx: 2.5, cls: 'f-sec' },
      { tag: 'rect', x: 16, y: 6, width: 3.5, height: 6, rx: 1.7, cls: 'f-pri' },
      { tag: 'rect', x: 4, y: 18, width: 13, height: 2.6, rx: 1.3, cls: 'f-pri' }
    ],
    cost: [
      { tag: 'circle', cx: 12, cy: 12, r: 9.5, cls: 'f-sec' },
      { tag: 'rect', x: 10.7, y: 6.5, width: 2.6, height: 11, rx: 1.2, cls: 'f-cut' },
      { tag: 'rect', x: 8, y: 10.5, width: 8, height: 2.4, rx: 1, cls: 'f-cut' }
    ],
    balance: [
      { tag: 'polygon', points: '12,4 20,19 4,19', cls: 'f-pri' },
      { tag: 'circle', cx: 12, cy: 14, r: 2.6, cls: 'f-cut' }
    ],
    search: [
      { tag: 'circle', cx: 10.5, cy: 10.5, r: 7, cls: 'f-pri' },
      { tag: 'circle', cx: 10.5, cy: 10.5, r: 3.3, cls: 'f-cut' },
      { tag: 'rect', x: 15.5, y: 14, width: 6.5, height: 3.2, rx: 1.6, transform: 'rotate(45 15.5 14)', cls: 'f-sec' }
    ],
    privacy: [
      { tag: 'rect', x: 3, y: 8, width: 18, height: 8, rx: 4, cls: 'f-pri' },
      { tag: 'circle', cx: 8.5, cy: 12, r: 2.3, cls: 'f-cut' },
      { tag: 'circle', cx: 15.5, cy: 12, r: 2.3, cls: 'f-sec' }
    ],
    reveal: [
      { tag: 'ellipse', cx: 12, cy: 12, rx: 9.5, ry: 6, cls: 'f-pri' },
      { tag: 'circle', cx: 12, cy: 12, r: 3, cls: 'f-cut' }
    ],
    sun: [
      { tag: 'circle', cx: 12, cy: 12, r: 6, cls: 'f-sec' },
      { tag: 'rect', x: 10.8, y: 1.5, width: 2.4, height: 3.5, rx: 1.2, cls: 'f-pri' },
      { tag: 'rect', x: 10.8, y: 19, width: 2.4, height: 3.5, rx: 1.2, cls: 'f-pri' },
      { tag: 'rect', x: 1.5, y: 10.8, width: 3.5, height: 2.4, rx: 1.2, cls: 'f-pri' },
      { tag: 'rect', x: 19, y: 10.8, width: 3.5, height: 2.4, rx: 1.2, cls: 'f-pri' }
    ],
    moon: [
      { tag: 'path', d: 'M14.5 3a9 9 0 1 0 6.5 14A7.5 7.5 0 0 1 14.5 3z', cls: 'f-pri' },
      { tag: 'circle', cx: 18, cy: 7, r: 2, cls: 'f-sec' }
    ],
    system: [
      { tag: 'rect', x: 3, y: 4, width: 18, height: 12, rx: 2.2, cls: 'f-pri' },
      { tag: 'rect', x: 8, y: 18, width: 8, height: 2.6, rx: 1.3, cls: 'f-sec' }
    ],
    logout: [
      { tag: 'rect', x: 3, y: 4, width: 8, height: 16, rx: 2, cls: 'f-sec' },
      { tag: 'polygon', points: '15,7 21,12 15,17', cls: 'f-pri' },
      { tag: 'rect', x: 9, y: 10.5, width: 7, height: 3, rx: 1.2, cls: 'f-pri' }
    ],
    add: [
      { tag: 'rect', x: 10.2, y: 4, width: 3.6, height: 16, rx: 1.6, cls: 'f-pri' },
      { tag: 'rect', x: 4, y: 10.2, width: 16, height: 3.6, rx: 1.6, cls: 'f-pri' }
    ],
    save: [
      { tag: 'path', d: 'M9.5 18.2L4 12.7l2.6-2.6 2.9 2.9 7.9-7.9L20 7.7z', cls: 'f-pri' }
    ],
    close: [
      { tag: 'path', d: 'M6.4 4.3L12 9.9l5.6-5.6 2.1 2.1L14.1 12l5.6 5.6-2.1 2.1L12 14.1l-5.6 5.6-2.1-2.1L9.9 12 4.3 6.4z', cls: 'f-pri' }
    ],
    remove: [
      { tag: 'rect', x: 5, y: 7, width: 14, height: 13, rx: 2, cls: 'f-pri' },
      { tag: 'rect', x: 3.5, y: 4, width: 17, height: 2.8, rx: 1.2, cls: 'f-sec' }
    ],
    sync: [
      { tag: 'path', d: 'M12 4a8 8 0 0 1 7.4 5H15l5 5 3-5h-1.4A10.2 10.2 0 0 0 12 2z', cls: 'f-pri' },
      { tag: 'path', d: 'M12 20a8 8 0 0 1-7.4-5H9l-5-5-3 5h1.4A10.2 10.2 0 0 0 12 22z', cls: 'f-sec' }
    ],
    swap: [
      { tag: 'polygon', points: '16,4 22,8.5 16,13', cls: 'f-pri' },
      { tag: 'rect', x: 3, y: 7, width: 14, height: 3, rx: 1.5, cls: 'f-pri' },
      { tag: 'polygon', points: '8,11 2,15.5 8,20', cls: 'f-sec' },
      { tag: 'rect', x: 7, y: 14, width: 14, height: 3, rx: 1.5, cls: 'f-sec' }
    ],
    power: [
      { tag: 'polygon', points: '7,4 20,12 7,20', cls: 'f-pri' }
    ],
    stop: [
      { tag: 'rect', x: 5, y: 5, width: 14, height: 14, rx: 2.5, cls: 'f-pri' }
    ],
    copy: [
      { tag: 'rect', x: 8, y: 3, width: 12, height: 13, rx: 2, cls: 'f-sec' },
      { tag: 'rect', x: 4, y: 8, width: 12, height: 13, rx: 2, cls: 'f-pri' }
    ],
    download: [
      { tag: 'rect', x: 10.3, y: 3, width: 3.4, height: 10, rx: 1.4, cls: 'f-pri' },
      { tag: 'polygon', points: '6,11 12,17 18,11', cls: 'f-pri' },
      { tag: 'rect', x: 4, y: 18.5, width: 16, height: 2.8, rx: 1.4, cls: 'f-sec' }
    ],
    upload: [
      { tag: 'polygon', points: '6,10 12,4 18,10', cls: 'f-pri' },
      { tag: 'rect', x: 10.3, y: 8, width: 3.4, height: 9, rx: 1.4, cls: 'f-pri' },
      { tag: 'rect', x: 4, y: 18.5, width: 16, height: 2.8, rx: 1.4, cls: 'f-sec' }
    ],
    send: [
      { tag: 'polygon', points: '3,11 21,4 14,21 11,13', cls: 'f-pri' }
    ],
    back: [
      { tag: 'polygon', points: '11,5 4,12 11,19', cls: 'f-pri' },
      { tag: 'rect', x: 9, y: 10.3, width: 11, height: 3.4, rx: 1.6, cls: 'f-pri' }
    ],
    next: [
      { tag: 'polygon', points: '13,5 20,12 13,19', cls: 'f-pri' },
      { tag: 'rect', x: 4, y: 10.3, width: 11, height: 3.4, rx: 1.6, cls: 'f-pri' }
    ],
    up:   [{ tag: 'polygon', points: '12,5 19,14 5,14', cls: 'f-pri' }, { tag: 'rect', x: 10.3, y: 12, width: 3.4, height: 7, rx: 1.4, cls: 'f-pri' }],
    down: [{ tag: 'polygon', points: '12,19 19,10 5,10', cls: 'f-pri' }, { tag: 'rect', x: 10.3, y: 5, width: 3.4, height: 7, rx: 1.4, cls: 'f-pri' }],
    edit: [{ tag: 'polygon', points: '15,4 20,9 9,20 4,20 4,15', cls: 'f-pri' }],
    apikeys: [{ tag: 'circle', cx: 8, cy: 12, r: 5, cls: 'f-pri' }, { tag: 'rect', x: 12, y: 10.4, width: 9, height: 3.2, rx: 1.4, cls: 'f-sec' }],
    security: [{ tag: 'rect', x: 5, y: 10, width: 14, height: 10, rx: 2.5, cls: 'f-pri' }, { tag: 'rect', x: 8, y: 5, width: 8, height: 6, rx: 3, cls: 'f-sec' }],
    ddns: [{ tag: 'circle', cx: 12, cy: 12, r: 9, cls: 'f-pri' }, { tag: 'rect', x: 3, y: 10.6, width: 18, height: 2.8, cls: 'f-cut' }],
    notify: [{ tag: 'path', d: 'M12 3a6 6 0 0 1 6 6v5l2 2.5H4L6 14V9a6 6 0 0 1 6-6z', cls: 'f-pri' }, { tag: 'circle', cx: 12, cy: 19.5, r: 2.2, cls: 'f-sec' }],
    automation: [{ tag: 'circle', cx: 12, cy: 12, r: 8.5, cls: 'f-pri' }, { tag: 'circle', cx: 12, cy: 12, r: 3.5, cls: 'f-cut' }],
    brand: [{ tag: 'circle', cx: 9, cy: 9, r: 5, cls: 'f-pri' }, { tag: 'rect', x: 11, y: 11, width: 9, height: 9, rx: 2, cls: 'f-sec' }],
    palette: [
      { tag: 'rect', x: 3, y: 3, width: 8, height: 8, rx: 2, cls: 'f-pri' },
      { tag: 'circle', cx: 17, cy: 7, r: 4, cls: 'f-sec' },
      { tag: 'polygon', points: '7,13 11,21 3,21', cls: 'f-sec' },
      { tag: 'rect', x: 13, y: 13, width: 8, height: 8, rx: 4, cls: 'f-pri' }
    ]
  };
  FLAT_SHAPES.list = FLAT_SHAPES.instances;
  FLAT_SHAPES.pool = FLAT_SHAPES.dashboard;
  FLAT_SHAPES.about = FLAT_SHAPES.logs;
  FLAT_SHAPES.create = FLAT_SHAPES.add;
  FLAT_SHAPES.help = FLAT_SHAPES.about;
  FLAT_SHAPES.label = FLAT_SHAPES.brand;
  FLAT_SHAPES.speed = FLAT_SHAPES.trend;
  FLAT_SHAPES.star = FLAT_SHAPES.brand;
  FLAT_SHAPES.theme = FLAT_SHAPES.palette;

  /* =========================================================================
   * 4. APPLE CUPERTINO HIG ICON ENGINE — SF Symbols + Squircle Platters
   *    Smooth continuous rounded curves + macOS System Settings tinted badges
   * ========================================================================= */
  const APPLE_PLATTERS = {
    dashboard: '#007AFF',
    instances: '#34C759',
    accounts:  '#FF9500',
    rotation:  '#5856D6',
    logs:      '#00C7BE',
    settings:  '#8E8E93',
    about:     '#007AFF',
    brand:     '#AF52DE'
  };

  const APPLE_SF = {
    dashboard: 'M12 15.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM13.8 11.2l3.4-3.4M4.8 17.5a8.5 8.5 0 1 1 14.4 0',
    instances: 'M6 5h12a2 2 0 0 1 2 2v2.5a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2zm0 8.5h12a2 2 0 0 1 2 2V18a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-2.5a2 2 0 0 1 2-2zM7.5 8.2h.01M7.5 16.8h.01',
    accounts:  'M4 7.5A2.5 2.5 0 0 1 6.5 5h11A2.5 2.5 0 0 1 20 7.5v9a2.5 2.5 0 0 1-2.5 2.5h-11A2.5 2.5 0 0 1 4 16.5v-9zM4 10h16M8 15h3.5',
    rotation:  'M17.5 8.5A6.5 6.5 0 0 0 6.2 9M6.5 15.5A6.5 6.5 0 0 0 17.8 15M18 5.5v3.3h-3.3M6 18.5v-3.3h3.3',
    logs:      'M6.5 4.5h11A2 2 0 0 1 19.5 6.5v11a2 2 0 0 1-2 2h-11a2 2 0 0 1-2-2v-11a2 2 0 0 1 2-2zM8.5 9h7M8.5 12.5h7M8.5 16h4.5',
    settings:  'M12 15.2a3.2 3.2 0 1 0 0-6.4 3.2 3.2 0 0 0 0 6.4zM19.2 12a7.2 7.2 0 0 0-.1-1.1l1.8-1.4-1.7-3-2.2.8a7.4 7.4 0 0 0-1.9-1.1L14.7 4h-3.4l-.4 2.2a7.4 7.4 0 0 0-1.9 1.1l-2.2-.8-1.7 3 1.8 1.4a7.2 7.2 0 0 0 0 2.2l-1.8 1.4 1.7 3 2.2-.8c.6.5 1.2.8 1.9 1.1l.4 2.2h3.4l.4-2.2c.7-.3 1.3-.6 1.9-1.1l2.2.8 1.7-3-1.8-1.4c.1-.4.1-.7.1-1.1z',
    list:      'M8.5 7h11M8.5 12h11M8.5 17h11M4.8 7h.02M4.8 12h.02M4.8 17h.02',
    pool:      'M6.5 17.5h11.2a3.8 3.8 0 0 0 .5-7.5A5.2 5.2 0 0 0 8.1 8.6a4.2 4.2 0 0 0-1.6 8.9z',
    about:     'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 11.5v4.5M12 8.2h.01',
    trend:     'M4.5 16.5l4.6-4.6 3.2 3.2 6.2-6.6M14.5 8.5h4v4',
    today:     'M6.5 5.5h11A2 2 0 0 1 19.5 7.5v10.5a2 2 0 0 1-2 2h-11a2 2 0 0 1-2-2V7.5a2 2 0 0 1 2-2zM8.5 3.8v3M15.5 3.8v3M4.5 9.8h15',
    yesterday: 'M12 20a8 8 0 1 0-7.2-4.5M4.5 19.5v-4h4M12 8v4.2l2.8 1.8',
    protect:   'M12 3.5l7 2.8v5.4c0 4.6-2.9 7.9-7 9.8-4.1-1.9-7-5.2-7-9.8V6.3l7-2.8zM9.2 12.2l2 2 3.8-4',
    cup:       'M6 6.5h10v6a5 5 0 0 1-10 0v-6zM16 8h1.8a2.2 2.2 0 0 1 0 4.4H16M6.5 19.5h9',
    cost:      'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM9.5 8.5L12 11.8l2.5-3.3M9.2 12.5h5.6M9.2 15h5.6M12 11.8v4.8',
    balance:   'M12 4.5v15M5.5 8.5h13M5.5 8.5L3.5 13.5a2.3 2.3 0 0 0 4 0L5.5 8.5zM18.5 8.5l-2 5a2.3 2.3 0 0 0 4 0l-2-5zM9 19.5h6',
    automation:'M12 4.5l1.6 3.8 3.9 1.6-3.9 1.6L12 15.3l-1.6-3.8-3.9-1.6 3.9-1.6zM18 15.5l.8 1.9 1.9.8-1.9.8-.8 1.9-.8-1.9-1.9-.8 1.9-.8z',
    ddns:      'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM3.8 12h16.4M12 3.8c2.4 2.3 3.6 5 3.6 8.2s-1.2 5.9-3.6 8.2c-2.4-2.3-3.6-5-3.6-8.2s1.2-5.9 3.6-8.2z',
    notify:    'M12 4.5a5 5 0 0 1 5 5v3.8l1.6 2.2H5.4L7 13.3V9.5a5 5 0 0 1 5-5zM10.2 18.2a2 2 0 0 0 3.6 0',
    apikeys:   'M8.5 14.5a3.5 3.5 0 1 1 2.8-5.6L19.5 17M16.5 14l2-1.8M18.5 16l1.8-1.6',
    security:  'M7 10.5h10a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2zM8.5 10.5V7.8a3.5 3.5 0 0 1 7 0v2.7',
    brand:     'M12 3.8a8.2 8.2 0 0 0-8.2 8.2c0 4.5 3.7 8.2 8.2 8.2 1.4 0 2.4-1 2.4-2.2 0-.6-.2-1.1-.6-1.5-.3-.4-.5-.8-.5-1.3 0-1.1.9-2 2-2h1.5a3.4 3.4 0 0 0 3.4-3.4C20.2 6.6 16.5 3.8 12 3.8z',
    privacy:   'M3.5 12s3.1-5.5 8.5-5.5 8.5 5.5 8.5 5.5-3.1 5.5-8.5 5.5S3.5 12 3.5 12zM4.5 4.5l15 15',
    reveal:    'M3.5 12s3.1-5.5 8.5-5.5 8.5 5.5 8.5 5.5-3.1 5.5-8.5 5.5S3.5 12 3.5 12zM12 14.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z',
    sun:       'M12 15.8a3.8 3.8 0 1 0 0-7.6 3.8 3.8 0 0 0 0 7.6zM12 3v2M12 19v2M3 12h2M19 12h2M5.6 5.6l1.4 1.4M17 17l1.4 1.4M18.4 5.6L17 7M7 17l-1.4 1.4',
    moon:      'M15.2 4.2a7.8 7.8 0 1 0 4.6 13.8A6.8 6.8 0 0 1 15.2 4.2z',
    system:    'M4.5 5.5h15a1.8 1.8 0 0 1 1.8 1.8v8a1.8 1.8 0 0 1-1.8 1.8h-15a1.8 1.8 0 0 1-1.8-1.8v-8a1.8 1.8 0 0 1 1.8-1.8zM9 20h6M12 17.1V20',
    search:    'M11 17.5a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.8 15.8L20 20',
    logout:    'M10 4.5H6.5A2 2 0 0 0 4.5 6.5v11a2 2 0 0 0 2 2H10M10 12h9.5M16 8.5L19.5 12 16 15.5',
    add:       'M12 5v14M5 12h14',
    create:    'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM12 8.5v7M8.5 12h7',
    edit:      'M15.8 4.5a1.8 1.8 0 0 1 2.5 2.5L8.5 16.8 5 17.8l1-3.5 9.8-9.8z',
    save:      'M5 12.5l4.5 4.5L19 7.5',
    remove:    'M5 7h14M9.5 7V5.2a1.2 1.2 0 0 1 1.2-1.2h2.6a1.2 1.2 0 0 1 1.2 1.2V7M7 7l.8 11.2a1.8 1.8 0 0 0 1.8 1.7h4.8a1.8 1.8 0 0 0 1.8-1.7L17 7',
    copy:      'M9.5 4.5h8A1.8 1.8 0 0 1 19.3 6.3v8a1.8 1.8 0 0 1-1.8 1.8h-8a1.8 1.8 0 0 1-1.8-1.8v-8a1.8 1.8 0 0 1 1.8-1.8zM6.5 8.5H6a1.8 1.8 0 0 0-1.8 1.8v7.4A1.8 1.8 0 0 0 6 19.5h7.4a1.8 1.8 0 0 0 1.8-1.8v-.5',
    close:     'M6.5 6.5l11 11M17.5 6.5l-11 11',
    up:        'M12 18.5v-13M6.8 10.5L12 5.3l5.2 5.2',
    down:      'M12 5.5v13M6.8 13.5L12 18.7l5.2-5.2',
    back:      'M18.5 12H5.5M10.8 6.8L5.5 12l5.3 5.2',
    sync:      'M4.8 10.2A7.4 7.4 0 0 1 17.8 7.5M19.2 13.8A7.4 7.4 0 0 1 6.2 16.5M18 4.5v3.3h-3.3M6 19.5v-3.3h3.3',
    swap:      'M5 8.5h13.5M15 5l3.5 3.5L15 12M19 15.5H5.5M9 12l-3.5 3.5L9 19',
    send:      'M4.2 11.2L19.5 4.8l-5.6 15.2-3.1-5.8-6.6-3z',
    power:     'M12 4.2v7.5M7.2 6.8a7 7 0 1 0 9.6 0',
    stop:      'M7.5 6.5h9a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1h-9a1 1 0 0 1-1-1v-9a1 1 0 0 1 1-1z',
    download:  'M12 4.5v10.8M7.8 11.2L12 15.4l4.2-4.2M5 19.2h14',
    upload:    'M12 15.2V4.5M7.8 8.7L12 4.5l4.2 4.2M5 19.2h14',
    next:      'M5.5 12h13M13.2 6.8L18.5 12l-5.3 5.2',
    help:      'M12 20.5a8.5 8.5 0 1 0 0-17 8.5 8.5 0 0 0 0 17zM9.8 9.6a2.3 2.3 0 1 1 3.2 2.1c-.7.3-1 .8-1 1.6M12 16.5h.01',
    label:     'M4.8 5.8A1.3 1.3 0 0 1 6.1 4.5h5.5l7.9 7.9-6.8 6.8-7.9-7.9V5.8zM8.5 8.5h.01',
    speed:     'M5 17a8 8 0 1 1 14 0M12 14.5l3.6-4.2',
    star:      'M12 4l2.3 4.8 5.2.8-3.8 3.7.9 5.2L12 16l-4.6 2.5.9-5.2-3.8-3.7 5.2-.8z',
    theme:     'M12 3.8a8.2 8.2 0 1 0 0 16.4 8.2 8.2 0 0 0 0-16.4zM12 3.8v16.4',
    palette:   'M12 3.8a8.2 8.2 0 0 0-8.2 8.2c0 4.5 3.7 8.2 8.2 8.2 1.4 0 2.4-1 2.4-2.2 0-.6-.2-1.1-.6-1.5-.3-.4-.5-.8-.5-1.3 0-1.1.9-2 2-2h1.5a3.4 3.4 0 0 0 3.4-3.4C20.2 6.6 16.5 3.8 12 3.8zM8.2 10.2h.01M10.8 7.6h.01M14.5 7.8h.01'
  };

  function renderMinimalSVG(h, name, isNav) {
    const spec = MINIMAL_ICONS[name] || MINIMAL_ICONS.star;
    const nodes = [
      h('path', {
        d: spec.p,
        fill: 'none',
        stroke: 'currentColor',
        'stroke-width': isNav ? '1.35' : '1.25',
        'stroke-linecap': 'square',
        'stroke-linejoin': 'miter'
      })
    ];
    if (spec.dot) {
      nodes.push(h('rect', {
        x: spec.dot[0] - 1.35,
        y: spec.dot[1] - 1.35,
        width: 2.7,
        height: 2.7,
        fill: 'var(--min-signal, #d9381e)',
        stroke: 'none'
      }));
    }
    return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-minimal', focusable: 'false', 'aria-hidden': 'true' }, nodes);
  }

  function renderTechSVG(h, name, isNav) {
    const spec = TECH_ICONS[name] || TECH_ICONS.star;
    const nodes = [];
    if (isNav || spec.hud) {
      nodes.push(h('path', {
        d: TECH_RETICLE,
        fill: 'none',
        stroke: 'var(--tech-bracket, currentColor)',
        'stroke-width': '1.15',
        opacity: '0.58'
      }));
    }
    if (spec.f) {
      nodes.push(h('path', {
        d: spec.f,
        fill: 'currentColor',
        stroke: 'none',
        opacity: '0.2'
      }));
    }
    nodes.push(h('path', {
      d: spec.p,
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': isNav ? '1.5' : '1.45',
      'stroke-linecap': 'butt',
      'stroke-linejoin': 'miter'
    }));
    return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-tech', focusable: 'false', 'aria-hidden': 'true' }, nodes);
  }

  function renderFlatSVG(h, name, isNav) {
    const shapes = FLAT_SHAPES[name] || FLAT_SHAPES.star;
    const navPair = FLAT_COLORS[name];
    const children = [];
    if (isNav && navPair) {
      children.push(h('rect', { x: 1, y: 1, width: 22, height: 22, rx: 5, fill: navPair[0], class: 'flat-nav-tile' }));
    }
    for (const s of shapes) {
      const attrs = { ...s };
      delete attrs.tag;
      delete attrs.cls;
      if (isNav && navPair) {
        attrs.fill = s.cls === 'f-sec' ? '#FDE047' : s.cls === 'f-cut' ? navPair[0] : '#FFFFFF';
      } else {
        attrs.fill = s.cls === 'f-sec' ? 'var(--flat-sec, #f97316)' : s.cls === 'f-cut' ? 'var(--panel, #ffffff)' : 'currentColor';
      }
      attrs.stroke = 'none';
      children.push(h(s.tag, attrs));
    }
    return h('svg', { viewBox: '0 0 24 24', class: ['theme-svg', 'theme-svg-flat', isNav ? 'is-nav-tile' : ''], focusable: 'false', 'aria-hidden': 'true' }, children);
  }

  function renderAppleSVG(h, name, isNav) {
    const d = APPLE_SF[name] || APPLE_SF.star;
    const platter = isNav ? (APPLE_PLATTERS[name] || '#007AFF') : null;
    if (platter) {
      return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-apple is-platter', focusable: 'false', 'aria-hidden': 'true' }, [
        h('rect', { x: 1.5, y: 1.5, width: 21, height: 21, rx: 6, fill: platter }),
        h('rect', { x: 2, y: 2, width: 20, height: 10, rx: 5.5, fill: '#ffffff', opacity: '0.16' }),
        h('g', { transform: 'translate(3.1, 3.1) scale(0.742)' }, [
          h('path', {
            d,
            fill: 'none',
            stroke: '#ffffff',
            'stroke-width': '2.05',
            'stroke-linecap': 'round',
            'stroke-linejoin': 'round'
          })
        ])
      ]);
    }
    return h('svg', { viewBox: '0 0 24 24', class: 'theme-svg theme-svg-apple', focusable: 'false', 'aria-hidden': 'true' }, [
      h('path', {
        d,
        fill: 'none',
        stroke: 'currentColor',
        'stroke-width': '1.78',
        'stroke-linecap': 'round',
        'stroke-linejoin': 'round'
      })
    ]);
  }

  function renderIconByTheme(h, style, name, isNav) {
    switch (normalizeStyle(style)) {
      case 'minimal': return renderMinimalSVG(h, name, isNav);
      case 'tech':    return renderTechSVG(h, name, isNav);
      case 'flat':    return renderFlatSVG(h, name, isNav);
      case 'apple':   return renderAppleSVG(h, name, isNav);
      default:        return null;
    }
  }

  function renderSticker(h, style, name) {
    const svg = renderIconByTheme(h, style, name, false);
    return h('span', {
      class: ['sticker', 'theme-sticker', 'theme-sticker-' + normalizeStyle(style), 'sticker-' + (name || 'star')],
      'aria-hidden': 'true'
    }, [svg]);
  }

  const NavIconComponent = {
    props: { name: String, theme: String },
    render() {
      const h = root.Vue.h;
      return renderIconByTheme(h, this.theme, this.name, true);
    }
  };

  /* Pointer-tracked specular & HUD spotlight for Apple Liquid-Glass & Tech HUD */
  let fxBound = false;
  function bindInteractiveFX() {
    if (fxBound || !root.document || !root.addEventListener) return;
    fxBound = true;
    let rafId = 0;
    let lastEvent = null;
    root.addEventListener('pointermove', (ev) => {
      const style = root.document.documentElement.getAttribute('data-style');
      if (style !== 'apple' && style !== 'tech') return;
      if (root.document.querySelector('#app.no-motion')) return;
      lastEvent = ev;
      if (rafId) return;
      rafId = root.requestAnimationFrame(() => {
        rafId = 0;
        if (!lastEvent) return;
        const target = lastEvent.target && lastEvent.target.closest
          ? lastEvent.target.closest('.bento-card, .inst-card, .auth-showcase')
          : null;
        if (!target) return;
        const rect = target.getBoundingClientRect();
        if (!rect.width || !rect.height) return;
        const x = Math.round(lastEvent.clientX - rect.left);
        const y = Math.round(lastEvent.clientY - rect.top);
        target.style.setProperty('--mx', x + 'px');
        target.style.setProperty('--my', y + 'px');
      });
    }, { passive: true });
  }

  return {
    THEMES,
    normalizeStyle,
    getThemeMeta,
    renderSticker,
    renderIconByTheme,
    NavIconComponent,
    bindInteractiveFX
  };
});
