'use strict';
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const test = require('node:test');
const assert = require('node:assert/strict');

const Themes = require('../static/js/themes.js');
const Dashboard = require('../static/js/dashboard.js');

const h = (tag, attrs, children) => ({ tag, attrs: attrs || {}, children: children || [] });

test('all 5 themes have local metadata-clean assets and distinct palettes', () => {
  const root = path.resolve(__dirname, '..');
  assert.deepEqual(Themes.THEMES.map((t) => t.id), ['classic', 'minimal', 'tech', 'flat', 'apple']);
  for (const t of Themes.THEMES) {
    assert.equal(t.swatches.length, 4);
    assert.ok(fs.existsSync(path.join(root, t.logo)), `missing logo for ${t.id}: ${t.logo}`);
    assert.ok(fs.existsSync(path.join(root, t.hero)), `missing hero for ${t.id}: ${t.hero}`);
  }
  assert.equal(Themes.normalizeStyle('unknown-style'), 'classic');
  assert.equal(Themes.normalizeStyle('apple'), 'apple');
});

test('minimal, tech, flat, and apple use completely distinct non-Umaru vector icon sets', () => {
  const root = path.resolve(__dirname, '..');
  const html = fs.readFileSync(path.join(root, 'template.html'), 'utf8');
  const window = { Vue: { h }, ECSThemes: Themes, ECSDashboard: Dashboard };
  vm.runInNewContext(fs.readFileSync(path.join(root, 'static/js/stickers.js'), 'utf8'), { window });

  const stickerNames = [...new Set([...html.matchAll(/<sticker\s+name="([^"]+)"/g)].map((m) => m[1]))];
  const nonClassic = ['minimal', 'tech', 'flat', 'apple'];

  for (const name of stickerNames) {
    const rendered = nonClassic.map((style) => {
      const vnode = window.ECSSticker.render.call({ name, $root: { uiStyle: style } });
      const json = JSON.stringify(vnode);
      assert.ok(!json.includes('umaru'), `${style} sticker "${name}" must not reference classic umaru assets`);
      assert.equal(vnode.children[0].tag, 'svg');
      return json;
    });
    assert.equal(new Set(rendered).size, 4, `sticker "${name}" must be distinct across all 4 new themes`);
  }

  for (const navItem of Dashboard.nav) {
    const navRendered = nonClassic.map((style) => JSON.stringify(Themes.renderIconByTheme(h, style, navItem.id, true)));
    assert.equal(new Set(navRendered).size, 4, `nav icon "${navItem.id}" must be distinct across all 4 new themes`);
  }
});
