import test from 'node:test';
import assert from 'node:assert/strict';
import { checkEnvironment } from './check-env.mjs';
const env = { DATABASE_URL: 'private-dsn', SMS_IR_API_KEY: 'private-api-key', SMS_IR_TEMPLATE_ID: '10000' };
const rows = changes => Object.entries({ ...env, ...changes }).map(([key, value]) => ({ key, value }));
test('accepts production image defaults and reports deferred gateway configuration', () => {
  assert.equal(checkEnvironment(rows({}), 'storefront').length, 2);
  assert.equal(checkEnvironment(rows({ WEB_SURFACE: 'finance', WEB_ROOT: '/app/finance' }), 'finance').length, 2);
});
test('rejects test data and mismatched surfaces before publishing', () => {
  for (const change of [{ APP_ENV: 'test' }, { REVIEW_DATABASE_URL: 'private-dsn' }, { WEB_ROOT: '/app/backoffice' }, { WEB_SURFACE: 'backoffice' }, { BIND_HOST: '127.0.0.1' }, { DATABASE_URL: '' }, { CORS_ALLOWED_ORIGINS: '*' }, { CORS_ALLOWED_ORIGINS: 'http://backoffice.example.test' }]) {
    assert.throws(() => checkEnvironment(rows(change), 'storefront'));
  }
});
test('allows persisted SMS.ir settings and validates optional environment fallback', () => {
  for (const change of [{ SMS_IR_API_KEY: ' ' }, { SMS_IR_TEMPLATE_ID: '' }]) {
    assert.ok(checkEnvironment(rows(change), 'backoffice').some(warning => warning.includes('SMS.ir OTP')));
  }
  for (const templateId of ['0', '-1', 'private-template', '1.5', '2147483648']) {
    assert.throws(
      () => checkEnvironment(rows({ SMS_IR_TEMPLATE_ID: templateId }), 'backoffice'),
      { message: 'SMS_IR_TEMPLATE_ID must be a positive 32-bit integer' },
    );
  }
  assert.equal(checkEnvironment(rows({ SMS_IR_TEMPLATE_ID: ' 2147483647 ' }), 'backoffice').length, 2);
});
test('validates Zibal production provisioning inputs', () => {
  const provision = { PAYMENT_GATEWAY_ENCRYPTION_KEY: Buffer.alloc(32, 1).toString('base64'), PAYMENT_PUBLIC_BASE_URL: 'https://checkout.example.test' };
  assert.throws(() => checkEnvironment(rows({ ZIBAL_PRODUCTION_MERCHANT_ID: 'valid-fixture' }), 'storefront'), /Zibal provisioning requires/);
  assert.throws(() => checkEnvironment(rows({ ...provision, ZIBAL_PRODUCTION_MERCHANT_ID: 'zibal' }), 'storefront'), /must be a live merchant code/);
  assert.deepEqual(checkEnvironment(rows({ ...provision, ZIBAL_PRODUCTION_MERCHANT_ID: 'valid-fixture' }), 'storefront'), []);
});
test('validates keys and origins without including secret values in errors', () => {
  for (const change of [{ PAYMENT_GATEWAY_ENCRYPTION_KEY: 'private-secret' }, { PAYMENT_PUBLIC_BASE_URL: 'http://private-host' }]) {
    assert.throws(() => checkEnvironment(rows(change), 'storefront'), error => !error.message.includes('private-'));
  }
  assert.deepEqual(checkEnvironment(rows({ PAYMENT_GATEWAY_ENCRYPTION_KEY: Buffer.alloc(32, 1).toString('base64'), PAYMENT_PUBLIC_BASE_URL: 'https://www.cherriva.ir' }), 'storefront'), []);
  assert.equal(checkEnvironment(rows({ CORS_ALLOWED_ORIGINS: 'https://backoffice.example.test,https://admin.example.test' }), 'storefront').length, 2);
});
