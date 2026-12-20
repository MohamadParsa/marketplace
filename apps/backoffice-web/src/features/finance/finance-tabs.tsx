import { useState, type ReactNode } from "react";
import { EditorTabs } from "../../shared/editor-tabs";

type View = { id: string; label: string; content: ReactNode };

export function FinanceTabs({ label, views }: { label: string; views: View[] }) {
  const [active, setActive] = useState(views[0].id);
  return <section className="finance-views">
    <EditorTabs label={label} value={active} onChange={setActive} panels={views} />
  </section>;
}
