import "./attribute-filter.css";
import { useId, useRef, useState } from "react";
import { attributeLabel } from "./display-numbers";
export type AttributeFilterDefinition = {
  id: string;
  name: string;
  kind: string;
  unit?: string;
  options: string[];
};
export function AttributeFilter({
  filter: f,
  selected,
  change,
}: {
  filter: AttributeFilterDefinition;
  selected: string[];
  change: (values: string[]) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const id = useId();
  const options = useRef<HTMLDivElement>(null);
  const choices = expanded ? f.options : f.options.slice(0, 5);
  const choose = (value: string, checked: boolean) =>
    change([
      ...selected.filter((v) => v !== value),
      ...(checked ? [value] : []),
    ]);
  return (
    <fieldset className="plp-attribute" data-filter-id={f.id}>
      <legend id={id + "-label"}>
        {f.name}
        {f.unit ? " (" + f.unit + ")" : ""}
      </legend>
      {selected.length > 0 && (
        <div
          className="plp-filter-selected"
          aria-label={`فیلترهای انتخاب‌شده ${f.name}`}
        >
          {selected.map((v) => (
            <button
              type="button"
              key={v}
              aria-label={`حذف فیلتر ${f.name}: ${attributeLabel(f.name,v)}`}
              onClick={() => choose(v, false)}
            >
              {attributeLabel(f.name,v)} ×
            </button>
          ))}
        </div>
      )}
      {!f.options.length ? (
        <p>گزینه‌ای ثبت نشده است.</p>
      ) : (
        <div id={id} ref={options} className="plp-attribute-options" data-expanded={expanded}
          role="group" aria-labelledby={id + "-label"} tabIndex={expanded ? 0 : undefined}>
          {choices.map((value) => (
            <label key={value}>
              <input
                type="checkbox"
                checked={selected.includes(value)}
                onChange={(event) => choose(value, event.target.checked)}
              />
              <span className="plp-attribute-check" aria-hidden="true" />
              <span>{attributeLabel(f.name,value)}</span>
            </label>
          ))}
        </div>
      )}
      {f.options.length > 5 && (
        <button
          type="button"
          className="plp-filter-more"
          aria-expanded={expanded}
          aria-controls={id}
          onClick={() => {
            if (expanded && options.current) options.current.scrollTop = 0;
            setExpanded(!expanded);
          }}
        >
          {expanded
            ? "موارد کمتر"
            : `موارد بیشتر (${(f.options.length - 5).toLocaleString("fa-IR")})`}
        </button>
      )}
    </fieldset>
  );
}
