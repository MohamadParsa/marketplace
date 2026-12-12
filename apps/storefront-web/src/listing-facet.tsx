import "./attribute-filter.css";
import { useId, useRef, useState } from "react";
import { persianDigits } from "./display-numbers";

type Option = { slug: string; name: string; depth?: number };

function searchText(value: string) {
  return persianDigits(value.normalize("NFKC"))
    .toLowerCase()
    .replace(/[يى]/g, "ی")
    .replace(/ك/g, "ک")
    .replace(/\p{M}/gu, "")
    .replace(/[\s\u200c-]+/g, " ")
    .trim();
}

export function ListingFacet({
  name,
  legend = name,
  filterId = name,
  options,
  selected,
  single,
  alwaysSearch,
  change,
}: {
  name: string;
  legend?: string;
  filterId?: string;
  options: Option[];
  selected: string[];
  single?: boolean;
  alwaysSearch?: boolean;
  change: (values: string[]) => void;
}) {
  const id = useId();
  const optionList = useRef<HTMLDivElement>(null);
  const [expanded, setExpanded] = useState(false);
  const [query, setQuery] = useState("");
  const term = searchText(query);
  const labels = new Map(options.map(({ slug, name }) => [slug, name]));
  const choices = term
    ? options.filter(({ name, slug }) => searchText(name).includes(term) || searchText(slug).includes(term))
    : options.filter(({ slug }, index) => expanded || index < 5 || selected.includes(slug));
  const select = (value: string, checked: boolean) => {
    if (single) {
      change(checked ? [value] : []);
      return;
    }
    change([...selected.filter((item) => item !== value), ...(checked ? [value] : [])]);
  };
  return (
    <fieldset className="plp-attribute" data-filter-id={filterId}>
      <legend>{legend}</legend>
      {(alwaysSearch || options.length > 5) && (
        <input
          className="plp-facet-search" type="search" dir="auto" autoComplete="off"
          aria-label={`جست‌وجو در ${name}`} placeholder={`جست‌وجو در ${name}`} value={query}
          onChange={(event) => {
            if (optionList.current) optionList.current.scrollTop = 0;
            setQuery(event.target.value);
          }}
          onKeyDown={(event) => {
            if (event.key === "Escape" && query) {
              event.stopPropagation();
              setQuery("");
            }
          }}
        />
      )}
      {selected.length > 0 && (
        <div className="plp-filter-selected" aria-label={`فیلترهای انتخاب‌شدهٔ ${name}`}>
          {selected.map((value) => (
            <button type="button" key={value} aria-label={`حذف فیلتر ${name}، ${labels.get(value) ?? value}`}
              onClick={() => select(value, false)}>{labels.get(value) ?? value} ×</button>
          ))}
        </div>
      )}
      <div id={id} ref={optionList} className="plp-attribute-options" data-expanded={expanded || !!term}
        role="group" aria-label={name} tabIndex={expanded || term ? 0 : undefined}>
        {single && !term && (
          <label><input type="radio" name={id} checked={!selected.length} onChange={() => change([])} />
            <span className="plp-attribute-check" aria-hidden="true" /><span>همهٔ دسته‌بندی‌ها</span></label>
        )}
        {choices.map((option) => (
          <label key={option.slug} style={option.depth ? { marginInlineStart: Math.min(option.depth, 5) * 11 } : undefined}>
            <input type={single ? "radio" : "checkbox"} name={single ? id : undefined} checked={selected.includes(option.slug)}
              onChange={(event) => select(option.slug, event.target.checked)} />
            <span className="plp-attribute-check" aria-hidden="true" />
            <span>{option.name}</span>
          </label>
        ))}
        {!choices.length && (!single || !!term) && <p role="status">{term ? "موردی پیدا نشد." : "گزینه‌ای برای این فیلتر وجود ندارد."}</p>}
      </div>
      {options.length > 5 && !term && (
        <button type="button" className="plp-filter-more" aria-expanded={expanded} aria-controls={id}
          onClick={() => {
            if (optionList.current) optionList.current.scrollTop = 0;
            setExpanded(!expanded);
          }}>{expanded ? "موارد کمتر" : "موارد بیشتر"}</button>
      )}
    </fieldset>
  );
}
