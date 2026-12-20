import { pathToFileURL } from 'node:url';

export function checkEnvironment(rows, surface) {
  if (!['storefront', 'backoffice', 'finance'].includes(surface) || !Array.isArray(rows) || rows.some(row => typeof row.key !== 'string' || typeof row.value !== 'string')) {
    throw new Error('Invalid environment response or surface; values omitted');
  }
  const env = Object.fromEntries(rows.map(row => [row.key, row.value]));
  const errors = [], warnings = [];
  if (!env.DATABASE_URL?.trim()) errors.push('DATABASE_URL is required');
  const templateId = env.SMS_IR_TEMPLATE_ID?.trim() ?? '';
  if (templateId && (!/^[0-9]+$/.test(templateId) || Number(templateId) < 1 || Number(templateId) > 2_147_483_647)) {
    errors.push('SMS_IR_TEMPLATE_ID must be a positive 32-bit integer');
  }
  if (!env.SMS_IR_API_KEY?.trim() || !templateId) warnings.push('SMS.ir OTP must already be configured in the backoffice unless the deployment provides both fallback settings');
  if (Object.hasOwn(env, 'APP_ENV') && env.APP_ENV !== 'production') errors.push('APP_ENV must be production');
  if (env.REVIEW_DATABASE_URL) errors.push('REVIEW_DATABASE_URL must be removed');
  if (Object.hasOwn(env, 'WEB_SURFACE') && env.WEB_SURFACE !== surface) errors.push('WEB_SURFACE does not match target');
  if (Object.hasOwn(env, 'WEB_ROOT') && env.WEB_ROOT !== `/app/${surface}`) errors.push('WEB_ROOT does not match target');
  if (env.PORT && env.PORT !== '8080') errors.push('PORT must be 8080');
  if (env.BIND_HOST && env.BIND_HOST !== '0.0.0.0') errors.push('BIND_HOST must be unset or 0.0.0.0');
  if (env.CORS_ALLOWED_ORIGINS) {
    for (const raw of env.CORS_ALLOWED_ORIGINS.split(',')) {
      const origin = raw.trim();
      try {
        const url = new URL(origin);
        if (url.origin !== origin || url.protocol !== 'https:' || url.username || url.password || url.pathname !== '/' || url.search || url.hash) throw new Error();
      } catch {
        errors.push('CORS_ALLOWED_ORIGINS must contain only HTTPS origins');
        break;
      }
    }
  }
  if (env.PAYMENT_GATEWAY_ENCRYPTION_KEY) {
    const key = Buffer.from(env.PAYMENT_GATEWAY_ENCRYPTION_KEY, 'base64');
    if (key.length !== 32 || key.toString('base64') !== env.PAYMENT_GATEWAY_ENCRYPTION_KEY) errors.push('PAYMENT_GATEWAY_ENCRYPTION_KEY must encode 32 bytes');
  } else warnings.push('PAYMENT_GATEWAY_ENCRYPTION_KEY missing: credential editing unavailable');
  if (env.PAYMENT_PUBLIC_BASE_URL) {
    try {
      const url = new URL(env.PAYMENT_PUBLIC_BASE_URL);
      if (url.protocol !== 'https:' || url.username || url.password || url.pathname !== '/' || url.search || url.hash) throw new Error();
    } catch { errors.push('PAYMENT_PUBLIC_BASE_URL must be an HTTPS origin'); }
  } else warnings.push('PAYMENT_PUBLIC_BASE_URL missing: future gateway callback unavailable');
  const zibalMerchant = env.ZIBAL_PRODUCTION_MERCHANT_ID?.trim();
  if (zibalMerchant) {
    if (!/^[a-zA-Z0-9_-]{1,80}$/.test(zibalMerchant) || /^zibal$/i.test(zibalMerchant)) {
      errors.push('ZIBAL_PRODUCTION_MERCHANT_ID must be a live merchant code');
    }
    if (!env.PAYMENT_GATEWAY_ENCRYPTION_KEY || !env.PAYMENT_PUBLIC_BASE_URL) {
      errors.push('Zibal provisioning requires PAYMENT_GATEWAY_ENCRYPTION_KEY and PAYMENT_PUBLIC_BASE_URL');
    }
  }
  if (errors.length) throw new Error(errors.join('; '));
  return warnings;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const chunks = [];
    for await (const chunk of process.stdin) chunks.push(chunk);
    let rows;
    try { rows = JSON.parse(Buffer.concat(chunks).toString('utf8')); }
    catch { throw new Error('Cannot read Liara environment JSON; values omitted'); }
    const warnings = checkEnvironment(rows, process.argv[2]);
    for (const warning of warnings) console.warn(warning);
    console.log(`Production environment preflight passed for ${process.argv[2]} (presence/format only)`);
  } catch (error) {
    console.error(`Production environment preflight failed: ${error.message}`);
    process.exitCode = 1;
  }
}
