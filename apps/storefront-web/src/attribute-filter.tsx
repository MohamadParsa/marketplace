import { attributeLabel } from "./display-numbers";
import { ListingFacet } from "./listing-facet";

export type AttributeFilterDefinition = {
  id: string;
  name: string;
  kind: string;
  unit?: string;
  options: string[];
};

export function AttributeFilter({
  filter,
  selected,
  change,
}: {
  filter: AttributeFilterDefinition;
  selected: string[];
  change: (values: string[]) => void;
}) {
  return (
    <ListingFacet
      name={filter.name}
      legend={filter.unit ? `${filter.name} (${filter.unit})` : filter.name}
      filterId={filter.id}
      options={filter.options.map((value) => ({ slug: value, name: attributeLabel(filter.name, value) }))}
      selected={selected}
      change={change}
    />
  );
}
