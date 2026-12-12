const scriptID = "cherriva-structured-data";

export type StructuredData = {
  "@context": "https://schema.org";
  "@graph": Record<string, unknown>[];
};

export function setStorefrontStructuredData(data?: StructuredData) {
  const current = document.getElementById(scriptID);
  if (!data) {
    current?.remove();
    return;
  }
  const script = current ?? document.createElement("script");
  script.id = scriptID;
  script.setAttribute("type", "application/ld+json");
  script.textContent = JSON.stringify(data).replace(/</g, "\\u003c");
  if (!current) document.head.append(script);
}
