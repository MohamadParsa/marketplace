import type { CSSProperties } from "react";
import partnerRailPalettes from "./home-partner-rail-palettes.json";

export type HomePalette = {
  tone?: "cherry";
  background?: string;
  background_end?: string;
  text?: string;
  accent?: string;
  radius?: number;
};

export type HomePresentation = {
  appearance?: HomePalette;
  item_appearance?: HomePalette;
  hide_heading?: boolean;
};

// Refine only the original imported presets. A palette edited in backoffice wins.
export function productRailPalette(sectionId?: string, palette?: HomePalette): HomePalette | undefined {
  const preset = sectionId && Object.prototype.hasOwnProperty.call(partnerRailPalettes, sectionId)
    ? partnerRailPalettes[sectionId as keyof typeof partnerRailPalettes]
    : undefined;
  if (!preset || !palette || palette.tone) return palette;
  const keys = Object.keys(preset.initial) as (keyof typeof preset.initial)[];
  return keys.every(key => typeof palette[key] === "string"
    ? String(palette[key]).toLowerCase() === String(preset.initial[key]).toLowerCase()
    : palette[key] === preset.initial[key]) ? preset.current : palette;
}

export function paletteStyle(palette?: HomePalette, scope = "section") {
  if (!palette) return undefined;
  const { background, background_end, text, accent, radius } = palette;
  return {
    ...((background || background_end) && { background: background_end ? `linear-gradient(125deg, ${background ?? "#ffffff"}, ${background_end})` : background }),
    ...(scope === "item" && (background || background_end) && {
      "--home-item-surface": background || background_end,
      "--home-item-surface-end": background_end || background,
    }),
    ...(text && { color: text, [`--home-${scope}-text`]: text }),
    ...(accent && { borderColor: accent, borderStyle: "solid", borderWidth: 1, [`--home-${scope}-accent`]: accent }),
    ...(radius !== undefined && { borderRadius: radius, [`--home-${scope}-radius`]: radius + "px" }),
  } as CSSProperties;
}

export function itemPalette(defaults?: HomePalette, local?: HomePalette) {
  return defaults || local ? { ...defaults, ...local } : undefined;
}
