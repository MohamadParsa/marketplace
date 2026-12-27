// کنترل انتشار فقط با GET؛ بدون OTP، نشست، سبد یا تراکنش واقعی.
import { pathToFileURL } from 'node:url';

export async function verifyRelease(origin, surface, commit) {
  if (!['storefront', 'backoffice', 'finance'].includes(surface) || !/^[a-f0-9]{40}$/.test(commit)) {
    throw new Error('Expected storefront/backoffice/finance and a full Git commit SHA');
  }
  const base = new URL(origin);
  if ((base.protocol !== 'https:' && !(base.protocol === 'http:' && ['127.0.0.1', 'localhost'].includes(base.hostname))) || base.username || base.password || base.pathname !== '/' || base.search || base.hash) {
    throw new Error('Expected a public HTTPS origin or local HTTP origin');
  }
  const get = async (path, status, type, cacheBust = true) => {
    const url = new URL(path, base);
    if (cacheBust) url.searchParams.set('release', commit);
    const response = await fetch(url, { signal: AbortSignal.timeout(8000), redirect: 'error', headers: { 'Cache-Control': 'no-cache' } });
    if (response.status !== status || !response.headers.get('content-type')?.includes(type)) {
      throw new Error(`${path}: expected ${status} ${type}, received ${response.status}`);
    }
    return response;
  };
  const release = await (await get('/release.json', 200, 'application/json')).json();
  if (release.commit !== commit || release.surface !== surface || release.mode !== 'full') {
    throw new Error('Published commit/surface/mode does not match the requested release');
  }
  const health = await (await get('/health/ready', 200, 'application/json')).json();
  if (health.status !== 'ready') throw new Error('Service is not ready');
  if (base.protocol === 'https:') {
    const secureResponse = await fetch(new URL('/health/ready', base), { signal: AbortSignal.timeout(8000), redirect: 'error' });
    if (!secureResponse.headers.get('strict-transport-security')?.match(/max-age=\d+/i)) {
      throw new Error('HTTPS response is missing Strict-Transport-Security');
    }
    const plain = new URL(base);
    plain.protocol = 'http:';
    const redirect = await fetch(new URL('/health/ready', plain), { signal: AbortSignal.timeout(8000), redirect: 'manual' });
    const location = redirect.headers.get('location');
    if (![301, 302, 307, 308].includes(redirect.status) || !location || new URL(location, plain).protocol !== 'https:' || new URL(location, plain).hostname !== base.hostname) {
      throw new Error('HTTP origin does not redirect to the HTTPS origin');
    }
  }
  const html = await (await get('/login', 200, 'text/html')).text();
  const asset = html.match(/src="(\/assets\/[^"?]+\.js)"/)?.[1];
  if (!asset) throw new Error('Missing frontend entry asset');
  await get(asset, 200, 'javascript');
  if (surface === 'storefront') {
    await get('/storefront/commerce/config', 200, 'application/json');
    for (const path of ['/iranmarket/feed/products', '/storefront/catalog/feed/1']) {
      const feed = await (await get(path, 200, 'application/json', false)).json();
      if (!Number.isInteger(feed?.total_pages_count) || feed.total_pages_count < 0 || !Array.isArray(feed.products) ||
          feed.products.length > 200 || (feed.total_pages_count === 0) !== (feed.products.length === 0)) {
        throw new Error(`${path}: invalid products or total_pages_count`);
      }
      for (const product of feed.products) {
        const link = new URL(product.page_url);
        if (link.searchParams.get('utm_source') !== 'iranmarket' || link.searchParams.get('utm_medium') !== 'referral' ||
            link.searchParams.get('utm_campaign') !== 'iranmarket_product_feed') {
          throw new Error(`${path}: product URL is missing IranMarket tracking`);
        }
      }
    }
    for (const provider of ['zibal', 'zarinpal']) {
      const url = new URL(`/payments/${provider}/callback`, base);
      url.searchParams.set('release', commit);
      const response = await fetch(url, { signal: AbortSignal.timeout(8000), redirect: 'manual' });
      if (response.status !== 303 || response.headers.get('location') !== '/cart?payment=pending' ||
          !response.headers.get('cache-control')?.includes('no-store') || response.headers.get('referrer-policy') !== 'no-referrer') {
        throw new Error(`${url.pathname}: callback did not return the expected private redirect`);
      }
    }
    for (const path of ['/storefront/account/me', '/storefront/account/wishlist', '/storefront/account/orders', '/storefront/checkout/shipping-options']) {
      await get(path, 401, 'application/json');
    }
  } else if (surface === 'backoffice') {
    await get('/backoffice/account/profile', 401, 'application/json');
    await get('/backoffice/shipping/methods', 401, 'application/json');
  } else {
    await get('/finance/auth/session', 401, 'application/json');
    await get('/finance/workspace', 401, 'application/json');
    await get('/finance/commission-rates', 401, 'application/json');
  }
  const privatePath = surface === 'storefront' ? '/storefront/account/me' : surface === 'backoffice' ? '/backoffice/account/profile' : '/finance/auth/session';
  const privateURL = new URL(privatePath, base);
  privateURL.searchParams.set('release', commit);
  const corsProbe = await fetch(privateURL, {
    signal: AbortSignal.timeout(8000),
    redirect: 'error',
    headers: { Origin: 'https://attacker.invalid' },
  });
  if (corsProbe.headers.get('access-control-allow-origin')) {
    throw new Error(`${privatePath}: private route has a CORS allow-origin header`);
  }
  const proxyProbePath = surface === 'storefront' ? '/storefront/home' : '/health/ready';
  const proxyProbeURL = new URL(proxyProbePath, base);
  proxyProbeURL.searchParams.set('release', commit);
  const proxyProbe = await fetch(proxyProbeURL, {
    signal: AbortSignal.timeout(8000),
    redirect: 'error',
    headers: { 'X-Forwarded-Host': 'attacker.invalid' },
  });
  if ((await proxyProbe.text()).includes('attacker.invalid')) {
    throw new Error(`${proxyProbePath}: untrusted forwarded host was reflected`);
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const [origin, surface, commit] = process.argv.slice(2);
  const deadline = Date.now() + (origin?.startsWith('https://') ? 180_000 : 35_000);
  let failure;
  while (true) {
    try {
      await verifyRelease(origin, surface, commit);
      console.log(`Verified full ${surface}: ${commit} at ${origin}`);
      process.exit(0);
    } catch (error) { failure = error; }
    const remaining = deadline - Date.now();
    if (remaining <= 0) break;
    await new Promise(resolve => setTimeout(resolve, Math.min(3000, remaining)));
  }
  console.error(`Release verification failed: ${failure.message}`);
  process.exitCode = 1;
}
