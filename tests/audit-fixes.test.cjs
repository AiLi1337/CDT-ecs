'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const root = path.join(__dirname, '..');
const tpl = fs.readFileSync(path.join(root, 'template.html'), 'utf8');
const appJs = fs.readFileSync(path.join(root, 'static/js/app.js'), 'utf8');
const apiJs = fs.readFileSync(path.join(root, 'static/js/api.js'), 'utf8');
const dockerfile = fs.readFileSync(path.join(root, 'Dockerfile'), 'utf8');
const entrypoint = fs.readFileSync(path.join(root, 'docker/entrypoint-go.sh'), 'utf8');
const installSh = fs.readFileSync(path.join(root, 'install.sh'), 'utf8');
const deploySh = fs.readFileSync(path.join(root, 'deploy.sh'), 'utf8');

test('frontend P0/P1/P2 fixes are intact in template.html, app.js and api.js', () => {
  // Dead historyModal & historyChartEl removed completely.
  assert.ok(!tpl.includes('historyModal.open'), 'dead historyModal should be removed from template.html');
  assert.ok(!appJs.includes('historyModal'), 'dead historyModal should be removed from app.js');
  assert.ok(!appJs.includes('historyChartEl'), 'removed historyChartEl must not remain in app.js');

  // API key prefix does not append duplicate ellipsis.
  assert.ok(!tpl.includes('{{ k.keyPrefix }}...'), 'API key prefix should not render duplicate ellipsis');
  assert.ok(!appJs.includes('${k.keyPrefix}...'), 'API key revoke prompt should not render duplicate ellipsis');

  // logController.state.pollError rendered in template.
  assert.ok(tpl.includes('logController.state.pollError'), 'logs panel should render pollError notice');

  // DNS record inline editing & TTL control present.
  assert.ok(tpl.includes('editDNSRecord(rec)'), 'DNS table should expose edit button');
  assert.ok(tpl.includes('dnsForm.ttl'), 'DNS form should expose TTL selector');

  // Failed EIP replacement recovery controls present.
  assert.ok(tpl.includes('retryFailedEip('), 'EIP modal/drawer should expose retryFailedEip');
  assert.ok(appJs.includes("postJSON('retry_eip_replace'"), 'app.js should call retry_eip_replace');

  // Keepalive modal reloads target instance on dropdown change.
  assert.ok(tpl.includes('@change="onKeepaliveAccountChange"'), 'keepaliveModal should reload rule on account change');

  // Spot modal clears stale imageId on OS change.
  assert.ok(tpl.includes('@change="onSpotOsChange"'), 'spotModal should clear stale imageId on OS change');

  // Webhook preset change clears stale custom body.
  assert.ok(tpl.includes('@change="onWebhookPresetChange"'), 'webhook preset selector should clear stale body');

  // onRotMemberDrop does NOT double-splice memberConfigs after syncRotationMemberConfigs.
  const dropMatch = appJs.match(/const onRotMemberDrop = [\s\S]*?^\s{6}\};/m);
  assert.ok(dropMatch, 'onRotMemberDrop should exist');
  assert.ok(!dropMatch[0].includes('cfgs.splice'), 'onRotMemberDrop must not double-splice memberConfigs');

  // closeAllModals resolves open confirmDialog promise instead of only flipping open=false.
  const closeMatch = appJs.match(/const closeAllModals = [\s\S]*?^\s{6}\};/m);
  assert.ok(closeMatch && closeMatch[0].includes('resolveConfirm(false)'), 'closeAllModals must resolve confirmDialog');

  // buildSettingsSnapshot ignores server-side read-only passkey_count, and persistConfig preserves it.
  assert.ok(apiJs.includes('const { Accounts, passkey_count, ...rest } = cfg;'), 'buildSettingsSnapshot should exclude passkey_count');
  assert.ok(apiJs.includes('passkey_count: canonicalPasskeyCount'), 'persistConfig must preserve passkey_count');

  // Non-classic themes expose local GIF controls and privacy masks local GIF.
  assert.ok(appJs.includes('if(!privacy.value && gifSelected.value)'), 'displayedLogo must respect privacy for localGif');
});

test('deploy scripts and Dockerfile fixes are intact', () => {
  assert.ok(dockerfile.includes('/usr/local/bin/ecs-controller'), 'Dockerfile must expose ecs-controller in PATH');
  assert.ok(entrypoint.includes('brand-logo.png') && entrypoint.includes('brand-logo.webp'), 'entrypoint-go.sh must protect brand-logo.* files');
  assert.ok(deploySh.includes('export COMPOSE_PROJECT_NAME='), 'deploy.sh must export COMPOSE_PROJECT_NAME');
  assert.ok(installSh.includes('dir_specified=1') && installSh.includes('branch_specified=1'), 'install.sh must honor explicit --dir and --branch flags');
  assert.ok(installSh.includes('+refs/heads/$BRANCH:refs/remotes/origin/$BRANCH'), 'install.sh must fetch explicit refspec for shallow clones');
});

test('every Vue template handler and v-model root is exported by app.js setup()', () => {
  const insightsJs = fs.readFileSync(path.join(root, 'static/js/insights.js'), 'utf8');
  const retIdx = appJs.lastIndexOf('      return {');
  assert.ok(retIdx > 0, 'setup return block not found');
  const insightsRetIdx = insightsJs.lastIndexOf('return {');
  const retBlock = appJs.slice(retIdx) + '\n' + (insightsRetIdx > 0 ? insightsJs.slice(insightsRetIdx) : '');
  const exported = new Set();
  for (const m of retBlock.matchAll(/\b([A-Za-z_$][A-Za-z0-9_$]*)\b/g)) {
    exported.add(m[1]);
  }
  const builtins = new Set(['true', 'false', 'null', 'undefined', 'event', '$event', 'window', 'document', 'Math', 'Number', 'String', 'Boolean', 'Date', 'Array', 'Object', 'JSON', 'encodeURIComponent']);

  // Check @click/@change/@submit handlers calling a top-level identifier function.
  for (const m of tpl.matchAll(/@(?:click|change|submit|input)(?:\.[a-z]+)*="([A-Za-z_$][A-Za-z0-9_$]*)(?:\(|")/g)) {
    const fn = m[1];
    if (!builtins.has(fn)) {
      assert.ok(exported.has(fn), `template handler ${fn} is not returned by app.js setup()`);
    }
  }
  // Collect v-for loop aliases dynamically so loop variables are never flagged.
  const loopVars = new Set();
  for (const m of tpl.matchAll(/v-for="(?:\(\s*([A-Za-z_$][A-Za-z0-9_$]*)|([A-Za-z_$][A-Za-z0-9_$]*))\s*(?:,|\s+(?:in|of)\s+)/g)) {
    loopVars.add(m[1] || m[2]);
  }
  // Check v-model roots.
  for (const m of tpl.matchAll(/v-model(?:\.[a-z]+)*="([A-Za-z_$][A-Za-z0-9_$]*)/g)) {
    const rootIdent = m[1];
    if (loopVars.has(rootIdent)) continue;
    assert.ok(exported.has(rootIdent), `v-model root ${rootIdent} is not returned by app.js setup()`);
  }
});
