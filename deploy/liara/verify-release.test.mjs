import { createServer } from 'node:http';
import assert from 'node:assert/strict';
import test from 'node:test';
import { verifyRelease } from './verify-release.mjs';

const commit = 'a'.repeat(40);
const feedPaths = ['/iranmarket/feed/products', '/storefront/catalog/feed/1'];
async function fixture(t, surface, overrides = {}) {
  const requests = [];
  const server = createServer((req, res) => {
    requests.push([req.method, req.url]);
    const path = new URL(req.url, 'http://localhost').pathname;
    let status = 200, type = 'application/json', body = '{}';
    if (path === '/release.json') body = JSON.stringify({ commit, surface, mode: 'full' });
    else if (path === '/health/ready') body = '{"status":"ready"}';
    else if (path === '/login') { type = 'text/html'; body = '<script type="module" src="/assets/index-test.js"></script>'; }
    else if (path === '/assets/index-test.js') { type = 'text/javascript'; body = '// full bundle'; }
    else if (feedPaths.includes(path)) {
      status = req.url === path ? 200 : 400;
      body = '{"total_pages_count":0,"products":[]}';
    }
    else if (path !== '/storefront/commerce/config') status = 401;
    const headers = {};
    if (/^\/payments\/(zibal|zarinpal)\/callback$/.test(path)) {
      status = 303;
      Object.assign(headers, { location: '/cart?payment=pending', 'cache-control': 'no-store', 'referrer-policy': 'no-referrer' });
    }
    const change = overrides[path] ?? {};
    res.writeHead(change.status ?? status, { 'content-type': change.type ?? type, ...headers, ...change.headers });
    res.end(change.body ?? body);
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise(resolve => server.close(resolve)));
  return { origin: `http://127.0.0.1:${server.address().port}`, requests };
}

for (const surface of ['storefront', 'backoffice', 'finance']) {
  test(`accepts a full ${surface} and only sends GET requests`, async t => {
    const { origin, requests } = await fixture(t, surface);
    await verifyRelease(origin, surface, commit);
    assert.ok(requests.every(([method]) => method === 'GET'));
    const feedRequests = requests.filter(([, url]) => feedPaths.includes(url));
    assert.deepEqual(feedRequests, surface === 'storefront' ? feedPaths.map(path => ['GET', path]) : []);
    assert.ok(requests.every(([, url]) => feedPaths.includes(url) || url.includes(`release=${commit}`)));
  });
}
test('rejects a stale release even if the service is healthy', async t => {
  const { origin, requests } = await fixture(t, 'storefront', { '/release.json': { body: JSON.stringify({ commit: 'b'.repeat(40), surface: 'storefront', mode: 'full' }) } });
  await assert.rejects(verifyRelease(origin, 'storefront', commit), /does not match/);
  assert.equal(requests.length, 1);
});
test('rejects a catalog-only release', async t => {
  const { origin } = await fixture(t, 'storefront', { '/release.json': { body: JSON.stringify({ commit, surface: 'storefront', mode: 'catalog-only' }) } });
  await assert.rejects(verifyRelease(origin, 'storefront', commit), /does not match/);
});
test('rejects SPA HTML masquerading as an API route', async t => {
  const { origin } = await fixture(t, 'storefront', { '/storefront/commerce/config': { type: 'text/html' } });
  await assert.rejects(verifyRelease(origin, 'storefront', commit), /commerce\/config/);
});
test('rejects a missing feed or an invalid first page', async t => {
  for (const change of [{ status: 404 }, { body: '{"total_pages_count":1,"products":[]}' }]) {
    const { origin } = await fixture(t, 'storefront', { '/storefront/catalog/feed/1': change });
    await assert.rejects(verifyRelease(origin, 'storefront', commit), /catalog\/feed\/1/);
  }
});
test('rejects missing wishlist and publicly accessible private routes', async t => {
  for (const status of [404, 200]) {
    const { origin } = await fixture(t, 'storefront', { '/storefront/account/wishlist': { status } });
    await assert.rejects(verifyRelease(origin, 'storefront', commit), /wishlist/);
  }
});
test('rejects a gateway callback with an unexpected redirect or cache policy', async t => {
  for (const headers of [{ location: 'https://other.example.test/' }, { 'cache-control': 'public' }]) {
    const { origin } = await fixture(t, 'storefront', { '/payments/zibal/callback': { headers } });
    await assert.rejects(verifyRelease(origin, 'storefront', commit), /payments\/zibal\/callback/);
  }
});
test('does not follow redirects to another origin', async t => {
  const { origin } = await fixture(t, 'backoffice', { '/release.json': { status: 302 } });
  await assert.rejects(verifyRelease(origin, 'backoffice', commit));
});
test('rejects malformed target input before sending requests', async () => {
  await assert.rejects(verifyRelease('https://example.test', 'seller', commit));
  await assert.rejects(verifyRelease('http://example.test', 'storefront', commit));
  await assert.rejects(verifyRelease('https://user:secret@example.test', 'storefront', commit));
  await assert.rejects(verifyRelease('https://example.test', 'storefront', 'main'));
});
