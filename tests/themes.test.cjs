'use strict';
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const test = require('node:test');
const assert = require('node:assert/strict');

const Themes = require('../static/js/themes.js');
const Dashboard = require('../static/js/dashboard.js');

const h = (tag, attrs, children) => ({ tag, attrs: attrs || {}, children: children || [] });

test('all 8 themes have local metadata-clean compressed assets and distinct palettes', () => {
  const root = path.resolve(__dirname, '..');
  const expected = ['classic', 'minimal', 'tech', 'flat', 'apple', 'aurora', 'cyber', 'inkgold'];
  assert.deepEqual(Themes.THEMES.map((t) => t.id), expected);

  let customAssetBytes = 0;
  for (const t of Themes.THEMES) {
    assert.equal(t.swatches.length, 4);
    const lp = path.join(root, t.logo);
    const hp = path.join(root, t.hero);
    assert.ok(fs.existsSync(lp), `missing logo for ${t.id}: ${t.logo}`);
    assert.ok(fs.existsSync(hp), `missing hero for ${t.id}: ${t.hero}`);
    if (t.id !== 'classic') {
      customAssetBytes += fs.statSync(lp).size + fs.statSync(hp).size;
    }
  }
  assert.ok(customAssetBytes < 140 * 1024, `expected compressed custom theme assets < 140KB, got ${customAssetBytes}B`);
  assert.equal(Themes.normalizeStyle('unknown-style'), 'classic');
  for (const id of expected) assert.equal(Themes.normalizeStyle(id), id);
});

test('all 7 custom themes render completely distinct non-Umaru vector icon sets', () => {
  const root = path.resolve(__dirname, '..');
  const html = fs.readFileSync(path.join(root, 'template.html'), 'utf8');
  const window = { Vue: { h }, ECSThemes: Themes, ECSDashboard: Dashboard };
  vm.runInNewContext(fs.readFileSync(path.join(root, 'static/js/stickers.js'), 'utf8'), { window });

  const stickerNames = [...new Set([...html.matchAll(/<sticker\s+name="([^"]+)"/g)].map((m) => m[1]))];
  const nonClassic = ['minimal', 'tech', 'flat', 'apple', 'aurora', 'cyber', 'inkgold'];

  for (const name of stickerNames) {
    const rendered = nonClassic.map((style) => {
      const vnode = window.ECSSticker.render.call({ name, $root: { uiStyle: style } });
      const json = JSON.stringify(vnode);
      assert.ok(!json.includes('umaru'), `${style} sticker "${name}" must not reference classic umaru assets`);
      assert.equal(vnode.children[0].tag, 'svg');
      return json;
    });
    assert.equal(new Set(rendered).size, 7, `sticker "${name}" must be distinct across all 7 custom themes`);
  }

  for (const navItem of Dashboard.nav) {
    const navRendered = nonClassic.map((style) => JSON.stringify(Themes.renderIconByTheme(h, style, navItem.id, true)));
    assert.equal(new Set(navRendered).size, 7, `nav icon "${navItem.id}" must be distinct across all 7 custom themes`);
  }
});
