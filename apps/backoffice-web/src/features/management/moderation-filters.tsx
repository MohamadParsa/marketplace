import { useEffect, useState } from "react";
import { Button, TextField } from "@mui/material";
import { ChoiceField } from "../../shared/option-select";
import { useWorkspace } from "../../shared/workspace";

export const emptyModerationFilters = { q: "", category: "" };

export function ModerationFilters({ value, onApply }: {
  value: typeof emptyModerationFilters;
  onApply: (value: typeof emptyModerationFilters) => void;
}) {
  const { state } = useWorkspace();
  const [draft, setDraft] = useState(value);
  useEffect(() => setDraft(value), [value.q, value.category]);
  return <form className="compact-editor-grid moderation-filters" onSubmit={event => {
    event.preventDefault();
    onApply({ ...draft, q: draft.q.trim() });
  }}>
    <TextField size="small" label="نام یا کد محصول" value={draft.q} inputProps={{ maxLength: 150 }}
      onChange={event => setDraft({ ...draft, q: event.target.value })} />
    <ChoiceField label="دسته‌بندی" value={draft.category} clearLabel="همهٔ دسته‌ها"
      options={(state.categories ?? []).map(row => ({ id: row.id, name: row.name }))}
      onChange={category => setDraft({ ...draft, category })} />
    <div className="quick-status-links">
      <Button type="submit" variant="contained">جست‌وجو</Button>
      <Button onClick={() => { setDraft(emptyModerationFilters); onApply(emptyModerationFilters); }}>پاک‌کردن</Button>
    </div>
  </form>;
}
