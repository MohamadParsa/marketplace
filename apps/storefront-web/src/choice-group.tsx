import { useId, type ReactNode } from "react";
import "./choice-group.css";
export function ChoiceGroup({
  label,
  value,
  options,
  onChange,
  disabled = false,
  appearance = "default",
}: {
  label: string;
  value: string;
  options: {
    value: string;
    label: ReactNode;
    detail?: string;
    disabled?: boolean;
  }[];
  onChange: (value: string) => void;
  disabled?: boolean;
  appearance?: "default" | "chips";
}) {
  const name = useId();
  return (
    <fieldset className={`choice-group choice-group--${appearance}`} disabled={disabled}>
      <legend>{label}</legend>
      <div className="choice-group-options">
        {options.map((o) => (
          <label key={o.value} className={o.disabled ? "disabled" : ""}>
            <input
              type="radio"
              name={name}
              value={o.value}
              checked={value === o.value}
              disabled={o.disabled}
              onChange={() => onChange(o.value)}
            />
            <span>
              {o.label}
              {o.detail && <small>{o.detail}</small>}
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}
