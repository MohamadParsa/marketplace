export type CatalogReferenceKind = "p" | "o" | "c" | "b" | "s";

export function catalogReference(kind: CatalogReferenceKind, id: string): string {
  if (!id.startsWith("gsp-")) return id;
  const bytes = new TextEncoder().encode(id);
  const encoded = btoa(String.fromCharCode(...bytes))
    .replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  return `chr-${kind}-${encoded}`;
}

export function catalogID(kind: CatalogReferenceKind, reference: string): string {
  const prefix = `chr-${kind}-`;
  if (!reference.startsWith(prefix)) return reference;
  try {
    const encoded = reference.slice(prefix.length).replace(/-/g, "+").replace(/_/g, "/");
    const bytes = Uint8Array.from(atob(encoded), byte => byte.charCodeAt(0));
    const id = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
    if (catalogReference(kind, id) === reference) return id;
  } catch {
    // A malformed reference will not match a catalog record.
  }
  return reference;
}

export function productLink(product: { id: string; public_code?: string }): string {
  return "/products/" + encodeURIComponent(product.public_code || catalogReference("p", product.id));
}

const queryReferences: Record<string, CatalogReferenceKind> = {
  category: "c", brand: "b", product: "p", store: "s", offer: "o", "new-for-store": "s",
};

export function canonicalCatalogLocation(pathname: string, search: string, hash: string): string {
  const productPath = /^\/products\/(gsp-[^/]+)\/?$/.exec(pathname);
  if (productPath) {
    try { pathname = productLink({ id: decodeURIComponent(productPath[1]) }); } catch { /* Invalid URL. */ }
  }
  if (!search.includes("gsp-") && !search.includes("%")) return pathname + search + hash;
  const params = new URLSearchParams(search);
  let changed = false;
  for (const [key, kind] of Object.entries(queryReferences)) {
    const value = params.get(key);
    if (!value?.startsWith("gsp-")) continue;
    params.set(key, catalogReference(kind, value));
    changed = true;
  }
  return pathname + (changed ? "?" + params.toString() : search) + hash;
}
