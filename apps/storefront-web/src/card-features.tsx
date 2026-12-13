import { useLayoutEffect, useRef } from "react";

export interface CardFeature {
  attribute_id: string;
  name: string;
  value: string;
  unit?: string;
}

const digits = "۰۱۲۳۴۵۶۷۸۹";
const genericLabel = /^(ویژگی ها|امکانات|توضیحات|ویژگی)$/u;
const featuredValues: { pattern: RegExp; name: string; value: string }[] = [
  { pattern: /^دارای چراغ LED نشان ?گر (?:میزان )?شارژ(?:$|\s)/iu, name: "نشانگر شارژ", value: "LED" },
  { pattern: /^دارای طراحی ارگونومیک(?:$|\s)/u, name: "طراحی", value: "ارگونومیک" },
  { pattern: /^دارای (?:شمارنده|حسگر|سنجش) ضربان قلب(?:$|[\s(])/u, name: "سنجش", value: "ضربان قلب" },
];

function normalize(value: string) {
  return value.trim().replace(/[\u200c\s]+/gu, " ").replace(/[يى]/gu, "ی").replace(/ك/gu, "ک");
}

function displayFeatures(features: readonly CardFeature[]) {
  const highlights: CardFeature[] = [];
  const structured: CardFeature[] = [];
  for (const feature of features) {
    const name = feature.name.replace(/\s+[—–]\s+[0-9۰-۹٠-٩]+$/u, "").trim();
    const raw = feature.value.trim();
    if (!name || !raw || genericLabel.test(normalize(raw))) continue;
    if (genericLabel.test(normalize(name))) {
      // Only relabel specifications stated explicitly in the source field.
      const clauses = normalize(raw).split(/[،؛]/u).map(clause => clause.trim());
      const highlight = featuredValues.find(({ pattern }) => clauses.some(clause => pattern.test(clause)));
      if (highlight) highlights.push({ attribute_id: feature.attribute_id, name: highlight.name, value: highlight.value });
      continue;
    }
    const labelInValue = /^([^:]+):\s*(.+)$/u.exec(raw);
    const knownLabel = name === "جنس بدنه" && labelInValue?.[1] === "جنس بند";
    const term = knownLabel ? labelInValue[2] : raw;
    const value = /^\d+(?:\.\d+)?(?: تا \d+(?:\.\d+)?)?(?:\s+\p{L}+)?$/u.test(term)
      ? term.replace(/\d/gu, digit => digits[Number(digit)]).replace(/\./gu, "٫") : term;
    const unit = feature.unit?.trim();
    structured.push({
      attribute_id: feature.attribute_id,
      name: knownLabel ? labelInValue[1] : name,
      value: unit && !term.endsWith(unit) ? value + " " + unit : value,
    });
  }
  return [...highlights, ...structured].slice(0, 3);
}

function fitFeatures(row: HTMLElement) {
  const items = Array.from(row.children) as HTMLElement[];
  const widths = items.map(item => item.getBoundingClientRect().width);
  const gap = Number.parseFloat(getComputedStyle(row).columnGap) || 0;
  let remaining = row.getBoundingClientRect().width;
  let visible = 0;
  items.forEach((item, index) => {
    const required = widths[index] + (visible ? gap : 0);
    const fits = required <= remaining;
    item.toggleAttribute("data-overflow", !fits);
    item.toggleAttribute("data-lead", fits && visible === 0);
    if (fits) {
      remaining -= required;
      visible++;
    }
  });
}

let featureObserver: ResizeObserver | undefined;
function observeRow(row: HTMLElement) {
  if (!("ResizeObserver" in window)) return () => {};
  featureObserver ??= new ResizeObserver(entries => {
    const rows = new Set(entries.map(({ target }) => target.closest<HTMLElement>(".lh-card-features")));
    for (const changed of rows) if (changed) fitFeatures(changed);
  });
  const targets = [row, ...Array.from(row.children)];
  for (const target of targets) featureObserver.observe(target);
  return () => {
    for (const target of targets) featureObserver?.unobserve(target);
  };
}

export function CardFeatures({ features }: { features?: readonly CardFeature[] }) {
  const row = useRef<HTMLUListElement>(null);
  const displayed = displayFeatures(features ?? []);
  useLayoutEffect(() => {
    const list = row.current;
    if (!list) return;
    fitFeatures(list);
    return observeRow(list);
  }, [features]);
  return <ul ref={row} className="lh-card-features" aria-hidden={displayed.length === 0 || undefined}>
    {displayed.map(feature => <li key={feature.attribute_id}>
      <span>{feature.name}</span>
      <bdi dir="auto">{feature.value}</bdi>
    </li>)}
  </ul>;
}
