'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

globalThis.ECSBillingDisplay = require('../static/billing-display.js');
const API = require('../static/js/api.js');
const html = fs.readFileSync(path.join(__dirname, '../template.html'), 'utf8');
const appJs = fs.readFileSync(path.join(__dirname, '../static/js/app.js'), 'utf8');

test('account money never treats missing or invalid data as zero', () => {
  for (const value of [null, undefined, '', ' ', false, true, NaN, Infinity, 'unavailable']) {
    assert.equal(API.formatCurrencyValue(value, 'USD'), '--');
  }
  assert.equal(API.formatCurrencyValue(0, 'USD'), '$0');
});

test('account summary uses same six-decimal precision as billing history', () => {
  for (const value of [0.002925, 0.13259, 9.123456, -0.0117]) {
    assert.equal(API.formatCurrencyValue(value, 'USD'), globalThis.ECSBillingDisplay.amount(value, 'USD'));
  }
});

test('history remains accessible when summary is incomplete', () => {
  assert.ok(!html.includes('acc.billing.enabled && !acc.billing.error'));
  assert.ok(html.includes('本月消费'));
  assert.ok(html.includes('openBillingDetails(acc)'));
});

test('no upstream branding, donation links, or online updater remain in UI', () => {
  for (const text of [html, appJs]) {
    assert.ok(!/Kori1c/i.test(text), 'upstream author reference should be removed');
    assert.ok(!/donation-code/i.test(text), 'donation asset should be removed');
    assert.ok(!/start_update|check_update|ecs-controller-updater/i.test(text), 'online updater should be removed');
    assert.ok(!/fonts\.googleapis\.com/i.test(text), 'external Google Fonts CDN should be removed');
  }
});
