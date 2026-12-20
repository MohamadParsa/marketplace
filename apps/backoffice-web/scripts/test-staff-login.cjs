const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const test = require('node:test');
const assert = require('node:assert/strict');
const ts = require('typescript');
function helpers(storage) {
  const source = fs.readFileSync(path.join(__dirname, '../src/shared/staff-login-surface.ts'), 'utf8');
  const exports = {};
  const context = { exports, localStorage: storage };
  vm.runInNewContext(ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 } }).outputText, context);
  return exports;
}
test('fresh or corrupt preference defaults to backoffice; explicit seller URL takes priority', () => {
  for (const value of [null, 'invalid', 'storefront', 'backoffice']) {
    const h = helpers({ getItem: () => value });
    assert.equal(h.initialStaffLoginSurface('/'), 'backoffice');
    assert.equal(h.initialStaffLoginSurface('/seller-login'), 'seller');
  }
});
test('only the surface is remembered across a fresh page instance', () => {
  const values = new Map();
  const storage = { getItem: key => values.get(key), setItem: (key, value) => values.set(key, value) };
  helpers(storage).saveStaffLoginSurface('seller');
  assert.equal(helpers(storage).initialStaffLoginSurface('/'), 'seller');
  helpers(storage).saveStaffLoginSurface('backoffice');
  assert.equal(helpers(storage).initialStaffLoginSurface('/'), 'backoffice');
  assert.deepEqual([...values.values()], ['backoffice']);
});
test('blocked storage never prevents a login', () => {
  const h = helpers({ getItem() { throw new Error('blocked'); }, setItem() { throw new Error('blocked'); } });
  assert.equal(h.readStaffLoginSurface(), 'backoffice');
  assert.doesNotThrow(() => h.saveStaffLoginSurface('seller'));
});

test('new tabs restore a valid cookie even if the last selected panel no longer has a session', async () => {
  const calls = [];
  const h = helpers({ getItem: () => 'seller' });
  assert.equal(await h.restoreStaffSession('/orders/123', 'seller', async surface => {
    calls.push(surface);
    return surface === 'backoffice' ? 'restored' : null;
  }), 'restored');
  assert.deepEqual(calls, ['seller', 'backoffice']);
});

test('panel-specific deep links keep the right session and surface on a network failure', async () => {
  const calls = [];
  const h = helpers({ getItem: () => 'seller' });
  const read = async surface => { calls.push(surface); return null; };
  assert.equal(h.initialStaffLoginSurface('/finance-settings'), 'backoffice');
  assert.equal(await h.restoreStaffSession('/finance-settings', 'seller', read), null);
  assert.equal(await h.restoreStaffSession('/my-stores', 'backoffice', read), null);
  assert.deepEqual(calls, ['backoffice', 'seller']);

  const failure = new Error('connection lost');
  await assert.rejects(h.restoreStaffSession('/orders', 'seller', async surface => {
    assert.equal(surface, 'seller');
    throw failure;
  }), failure);
});
