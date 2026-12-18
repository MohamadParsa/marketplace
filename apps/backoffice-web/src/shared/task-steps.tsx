
export function TaskSteps({ labels, current, onStep, busy }: {
  labels: string[];
  current: number;
  onStep: (step: number) => void;
  busy?: boolean;
}) {
  return <nav className="task-wizard-steps" aria-label="مراحل فرم">
    {labels.map((label, index) => (
      <button key={label} type="button" aria-current={index === current ? "step" : undefined}
        disabled={busy || index > current} onClick={() => onStep(index)}>
        <span>{(index + 1).toLocaleString("fa-IR")}</span>{label}
      </button>
    ))}
  </nav>;
}
