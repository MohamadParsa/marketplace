import type { Axis } from "./variant-axis";

export type ProductVariant = {
  id: string;
  values: { attribute_id: string; value: string }[];
  available: boolean;
  image_url?: string;
};

function choiceKey(axis: Axis, value: string) {
  const group = axis.groups?.find(group => group.active && group.values.includes(value));
  return group ? "@group:" + group.id : value;
}

export function productVariantChoices(
  axes: readonly Axis[],
  variants: readonly ProductVariant[],
  selectedId: string,
) {
  const combinations = variants.map(variant => ({
    variant,
    keys: axes.map(axis => choiceKey(axis, variant.values.find(value => value.attribute_id === axis.id)?.value ?? "")),
  }));
  const selected = combinations.find(({ variant }) => variant.id === selectedId);
  const inStock = combinations.filter(({ variant }) => variant.available);

  return axes.map((axis, index) => {
    const current = selected?.keys[index];
    const compatible = inStock.filter(({ keys }) => keys.slice(0, index).every(
      (key, previous) => key !== "" && key === selected?.keys[previous],
    ));
    const selectable = new Set(compatible.map(({ keys }) => keys[index]).filter(Boolean));
    const ordered = [...new Set(axis.options.map(value => choiceKey(axis, value)))];
    const options = ordered.filter(value => selectable.has(value));
    const labels = Object.fromEntries(
      (axis.groups ?? []).filter(group => group.active).map(group => ["@group:" + group.id, group.name]),
    );

    return {
      axis: { ...axis, options, labels },
      selected: current && selectable.has(current) ? current : undefined,
      selectable,
      target(value: string) {
        if (value === current || !selectable.has(value)) return undefined;
        const matching = compatible.filter(({ keys }) => keys[index] === value);
        const sameLaterChoices = matching.find(({ keys }) => keys.slice(index + 1).every(
          (key, offset) => key === selected?.keys[index + 1 + offset],
        ));
        return (sameLaterChoices ?? matching[0])?.variant.id;
      },
    };
  });
}
