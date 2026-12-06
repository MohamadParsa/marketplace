import type { CSSProperties } from "react";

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

export function paletteStyle(palette?: HomePalette, scope = "section") {
  if (!palette) return undefined;
  const { background, background_end, text, accent, radius } = palette;
  return {
    ...((background || background_end) && { background: background_end ? `linear-gradient(125deg, ${background ?? "#ffffff"}, ${background_end})` : background }),
    ...(text && { color: text, [`--home-${scope}-text`]: text }),
    ...(accent && { borderColor: accent, borderStyle: "solid", borderWidth: 1, [`--home-${scope}-accent`]: accent }),
    ...(radius !== undefined && { borderRadius: radius, [`--home-${scope}-radius`]: radius + "px" }),
  } as CSSProperties;
}

export function itemPalette(defaults?: HomePalette, local?: HomePalette) {
  return defaults || local ? { ...defaults, ...local } : undefined;
}
