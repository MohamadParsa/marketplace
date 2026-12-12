const pathOrder = ["category", "brand", "seller"] as const;
const sellerReserved = new Set(["account","auth","catalog","checkout","commands","grids","orders","purchases","stores","workspace","login","register","profile"]);
export const isListingLocation = (path: string) =>
  path === "/search" || path === "/offers" ||
  path.startsWith("/category/") ||
  (path.startsWith("/brand/") && !/^\/brand\/[^/]+\.[^/]+$/.test(path)) ||
  (/^\/seller\/[^/]+\/?$/.test(path) && !sellerReserved.has(path.split("/")[2]));

export function readListingLocation(url: URL) {
  const params = new URLSearchParams(url.search);
  const parts = url.pathname.replace(/^\//, "").replace(/\/$/, "").split("/");
  let status = 0;
  if (pathOrder.some(key => key === parts[0])) {
    if (parts.length < 2 || parts.length > 6 || parts.length % 2) status = 404;
    let previous = -1;
    for (let i=0; !status && i<parts.length; i+=2) {
      const key = parts[i] as typeof pathOrder[number];
      const index = pathOrder.indexOf(key);
      let slug = "";
      try { slug = decodeURIComponent(parts[i+1]); } catch { status = 404; }
      if (!slug || /[/\\]/.test(slug) || index <= previous || key === "seller" && sellerReserved.has(slug)) {
        status = 404;
        break;
      }
      const values = params.getAll(key);
      if (values.length && (values.length !== 1 || values[0] !== slug)) {status = 400;break;}
      params.set(key, slug);
      previous = index;
    }
  }
  if (url.pathname === "/offers") params.set("special","1");
  return {params,status};
}

export function setListingValues(params: URLSearchParams, key: string, values: readonly string[]) {
  params.delete(key);
  [...new Set(values.filter(Boolean))].sort().forEach(value => params.append(key,value));
}

export function listingHref(input: URLSearchParams) {
  const params = new URLSearchParams(input);
  let path = "";
  pathOrder.forEach(key => {
    const values = [...new Set(params.getAll(key))].sort();
    if (values.length === 1) {
      path += "/" + key + "/" + encodeURIComponent(values[0]);
      params.delete(key);
    } else setListingValues(params,key,values);
  });
  if (!path) {
    path = params.get("special") === "1" ? "/offers" : "/search";
    if (path === "/offers") params.delete("special");
  }
  params.sort();
  return path + (params.size ? "?" + params.toString() : "");
}

const preserved = new Set(["category","brand","seller","q","section","special","sort","in_stock","min_price","max_price","page","page_size"]);
export function removeListingAttributes(params: URLSearchParams) {
  [...params.keys()].forEach(key => { if (!preserved.has(key)) params.delete(key); });
}
export function clearListingFilters(params: URLSearchParams) {
  removeListingAttributes(params);
  ["category","brand","seller","in_stock","min_price","max_price","page"].forEach(key => params.delete(key));
}
