import { useId, type ReactNode } from "react";

export function CheckoutChoiceBadge({ selected, idle = "انتخاب" }: { selected: boolean; idle?: string }) {
  return <span className="buy-select-badge" aria-hidden="true">
    {selected && <svg viewBox="0 0 20 20" fill="none" width="15" height="15">
      <path d="m4 10 4 4 8-8" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
    </svg>}
    {selected ? "انتخاب شده" : idle}
  </span>;
}

export function CheckoutChoiceCard({
  title, selected, disabled, chooserLabel, onChoose, children,
}: {
  title: ReactNode;
  selected: boolean;
  disabled?: boolean;
  chooserLabel?: string;
  onChoose: () => void;
  children?: ReactNode;
}) {
  const titleID = useId();
  const detailID = useId();
  return <button type="button" className="buy-select-card" aria-pressed={selected} aria-labelledby={titleID}
    aria-describedby={children ? detailID : undefined} disabled={disabled} onClick={onChoose}>
    <span className="buy-select-card-top">
      <span className="buy-select-card-title" id={titleID}>{title}</span>
      <CheckoutChoiceBadge selected={selected} idle={chooserLabel} />
    </span>
    {children && <span className="buy-select-card-details" id={detailID}>{children}</span>}
  </button>;
}
