import test from 'node:test';
import assert from 'node:assert/strict';
import { checkEnvironment } from './check-env.mjs';
const env = { DATABASE_URL: 'private-dsn', KAVENEGAR_API_KEY: 'private-api-key', KAVENEGAR_TEMPLATE: 'template' };
const rows = changes => Object.entries({ ...env, ...changes }).map(([key, value]) => ({ key, value }));
test('accepts production image defaults and reports deferred gateway configuration', () => {
  assert.equal(checkEnvironment(rows({}), 'storefront').length, 2);
});
test('rejects test data and mismatched surfaces before publishing', () => {
  for (const change of [{ APP_ENV: 'test' }, { REVIEW_DATABASE_URL: 'private-dsn' }, { WEB_ROOT: '/app/backoffice' }, { WEB_SURFACE: 'backoffice' }, { BIND_HOST: '127.0.0.1' }, { DATABASE_URL: '' }]) {
    assert.throws(() => checkEnvironment(rows(change), 'storefront'));
  }
});
test('validates keys and origins without including secret values in errors', () => {
  for (const change of [{ PAYMENT_GATEWAY_ENCRYPTION_KEY: 'private-secret' }, { PAYMENT_PUBLIC_BASE_URL: 'http://private-host' }]) {
    assert.throws(() => checkEnvironment(rows(change), 'storefront'), error => !error.message.includes('private-'));
  }
  assert.deepEqual(checkEnvironment(rows({ PAYMENT_GATEWAY_ENCRYPTION_KEY: Buffer.alloc(32, 1).toString('base64'), PAYMENT_PUBLIC_BASE_URL: 'https://www.cherriva.ir' }), 'storefront'), []);
});
