import { EditorTabs } from "../../shared/editor-tabs";
import { GuidedFormTitle } from "../../shared/section-help";
import { CreateButton } from "../../shared/create-button";
import { useRef, useState } from "react";
import { Alert, Button, Checkbox, Dialog, DialogActions, DialogContent, FormControlLabel, MenuItem, Stack, TextField } from "@mui/material";
import { DataTable, PageHeader, Status } from "../../shared/components";
import { MultiChoiceField } from "../../shared/option-select";
import type { AttributeDefinition, AttributeGroup, ProductWorkspace, WarrantyRequest } from "../../shared/types";
import { useWorkspace } from "../../shared/workspace";

const fallback = "گارانتی کالا";
const states: Record<string, string> = { pending: "در انتظار بررسی", approved: "تأیید شده", rejected: "رد شده" };
export function warrantyTitle(axis: AttributeDefinition, value: string) {
  return axis.groups?.find((group) => group.active && group.values.includes(value))?.name ?? fallback;
}

export function WarrantyCaption({ axes, values }: { axes: AttributeDefinition[]; values?: { attribute_id: string; value: string }[] }) {
  const labels = (values ?? []).flatMap(({ attribute_id, value }) => {
    const axis = axes.find((item) => item.id === attribute_id && item.is_warranty);
    return axis && value ? [warrantyTitle(axis, value)] : [];
  });
  return labels.length ? <small style={{ display: "block" }}>نمایش در سایت · {labels.join(" / ")}</small> : null;
}

export function WarrantySettingsPage() {
  const { state, can } = useWorkspace();
  const axes = (state.attributes ?? []).filter((axis) => axis.is_warranty && axis.kind === "enum");
  const [selected, setSelected] = useState("");
  const [tab, setTab] = useState("mapping");
  const pendingRequests = (state.warranty_requests ?? []).filter(row => row.state === "pending").length;
  const axis = axes.find((item) => item.id === selected) ?? axes[0];
  return (
    <>
      <PageHeader title="گارانتی‌های نمایشی" description="نگاشت عنوان مشتری و بررسی درخواست گارانتی واقعی" />
      {!can("attribute.groups.set", "management") ? <Alert severity="warning">دسترسی مدیریت گارانتی ندارید.</Alert> : (

        <EditorTabs contained label="مدیریت گارانتی" value={tab} onChange={setTab} panels={[
          { id:"mapping", label:"نگاشت گارانتی‌ها", content:<>
            {axis ? <div className="work-filter-bar">
              <TextField select size="small" label="محور گارانتی" value={axis.id} onChange={event => setSelected(event.target.value)}>
                {axes.map(item => <MenuItem key={item.id} value={item.id}>{item.name} · {item.options.length.toLocaleString("fa-IR")} گزینه</MenuItem>)}
              </TextField>
            </div> : <p className="work-content-body">محور گارانتی در کاتالوگ پیدا نشد.</p>}
            {axis && <WarrantyGroups key={axis.id + ":" + axis.version} axis={axis}/>}
          </> },
          { id:"requests", label:"درخواست‌های گارانتی (" + pendingRequests.toLocaleString("fa-IR") + " باز)", content:
            <section className="work-content-body work-stack" aria-label="درخواست‌های گارانتی واقعی">
              {!state.warranty_requests?.length && <p>درخواستی ثبت نشده است.</p>}
              {state.warranty_requests?.map(row => <WarrantyReview key={row.id} row={row} axis={axes.find(item => item.id === row.attribute_id)}/>)}
            </section> },
        ]}/>
      )}
    </>
  );
}

function WarrantyGroups({ axis }: { axis: AttributeDefinition }) {
  const { execute, busy } = useWorkspace();
  const groups = axis.groups ?? [];
  const [draft, setDraft] = useState<AttributeGroup>();
  const [error, setError] = useState("");
  const request = useRef<{ payload: string; key: string }>();
  const unassigned = axis.options.filter(value => !groups.some(group => group.active && group.values.includes(value)));
  const editGroup = (group: AttributeGroup) => {
    setError("");
    setDraft({ ...group, values: [...group.values] });
  };

  async function save(remove = false) {
    if (!draft || busy) return;
    setError("");
    const next = groups.filter(group => group.id !== draft.id);
    if (!remove) {
      const row = { ...draft, name: draft.name.trim() };
      const index = groups.findIndex(group => group.id === draft.id);
      next.splice(index < 0 ? next.length : index, 0, row);
    }
    const attribute = { ...axis, groups: next };
    const payload = JSON.stringify(attribute);
    if (request.current?.payload !== payload) request.current = { payload, key: crypto.randomUUID() };
    try {
      await execute({ action: "attribute.groups.set", target: axis.id, version: axis.version, idempotency_key: request.current.key, attribute });
      setDraft(undefined);
    } catch (problem) {
      setError((problem as Error).message);
    }
  }

  return <>
    <div className="quick-status-links">
      {!!unassigned.length && <details className="compact-editor-box">
        <summary>{unassigned.length.toLocaleString("fa-IR")} گارانتی بدون نگاشت</summary>
        <ul>{unassigned.map(value => <li key={value}>{value}</li>)}</ul>
      </details>}
    </div>
    <DataTable
          actions={<CreateButton variant="contained" onClick={() => editGroup({ id: "w-" + crypto.randomUUID(), name: "", values: [], active: true })}>گارانتی نمایشی جدید</CreateButton>}
          refresh={true} rows={groups} showExport={false} columns={[
      { title: "عنوان نمایشی", render: row => <b>{row.name}</b> },
      { title: "گارانتی‌های نهان", render: row => <span className="grid-truncated" title={row.values.join("، ")}>{row.values.length.toLocaleString("fa-IR")} مورد · {row.values.join("، ")}</span> },
      { title: "وضعیت", render: row => <Status value={row.active ? "success" : "inactive"} text={row.active ? "فعال" : "غیرفعال"}/> },
      { title: "عملیات", render: row => <Button size="small" variant="outlined" onClick={() => editGroup(row)}>مشاهده و ویرایش</Button> },
    ]} />
    {draft && <Dialog open fullWidth maxWidth="md" onClose={() => !busy && setDraft(undefined)}>
      <form onSubmit={event => { event.preventDefault(); void save(); }}>
        <GuidedFormTitle>{groups.some(group => group.id === draft.id) ? "ویرایش گارانتی نمایشی" : "گارانتی نمایشی جدید"}</GuidedFormTitle>
        <DialogContent><div className="work-editor-layout"><section className="work-editor-main compact-editor-stack">
          {error && <Alert severity="error">{error}</Alert>}
          <TextField size="small" label="عنوان نمایشی برای مشتری" value={draft.name} required inputProps={{ maxLength: 80 }} onChange={event => setDraft({ ...draft, name: event.target.value })} />
          <MultiChoiceField compactSummary label="گارانتی‌های نهان" value={draft.values} onChange={values => setDraft({ ...draft, values })}
            options={axis.options.map(value => ({
              id: value, name: value,
              disabled: draft.active && groups.some(other => other.id !== draft.id && other.active && other.values.includes(value)),
            }))} />
          {draft.values.length > 0 && <div className="warranty-picked" aria-label="گارانتی‌های نهان انتخاب‌شده">
            {draft.values.map(value => <Button size="small" variant="outlined" disabled={busy} key={value}
              aria-label={"برداشتن " + value} onClick={() => setDraft({ ...draft, values: draft.values.filter(item => item !== value) })}>{value} ×</Button>)}
          </div>}
          <FormControlLabel label="فعال در سایت" control={<Checkbox checked={draft.active} onChange={event => setDraft({ ...draft, active: event.target.checked })} />} />

        </section><aside className="work-editor-preview" aria-label="عنوانی که خریدار می‌بیند">
          <h2>عنوانی که خریدار می‌بیند</h2>
          <dl><div><dt>عنوان</dt><dd>{draft.name || "نام نمایشی"}</dd></div>
            <div><dt>تعداد گارانتی واقعی</dt><dd>{draft.values.length.toLocaleString("fa-IR")}</dd></div></dl>
          <p>در فرم‌های بک‌آفیس، عنوان اصلی همان گارانتی واقعی است.</p>
        </aside></div>
        </DialogContent>
        <DialogActions>
          {groups.some(group => group.id === draft.id) && <Button color="error" disabled={busy} onClick={() => {
            if (window.confirm("نگاشت این عنوان نمایشی حذف شود؟ گارانتی‌های واقعی باقی می‌مانند.")) void save(true);
          }}>حذف نگاشت</Button>}
          <Button disabled={busy} onClick={() => setDraft(undefined)}>انصراف</Button>
          <Button type="submit" variant="contained" disabled={busy || !draft.name.trim() || !draft.values.length}>ذخیره</Button>
        </DialogActions>
      </form>
    </Dialog>}
  </>;
}

function WarrantyReview({ row, axis }: { row: WarrantyRequest; axis?: AttributeDefinition }) {
  const { execute, busy, state } = useWorkspace();
  const [group, setGroup] = useState("");
  const [name, setName] = useState("");
  const [reason, setReason] = useState("");
  const [error, setError] = useState("");
  async function review(approved: boolean) {
    setError("");
    try {
      await execute({ action: approved ? "warranty.request.approve" : "warranty.request.reject", target: row.id, version: row.version,
        idempotency_key: crypto.randomUUID(), value: approved ? group : undefined, reason: approved ? (group ? undefined : name) : reason });
    } catch (e) { setError((e as Error).message); }
  }
  return <Stack gap={1} sx={{ borderBottom: 1, borderColor: "divider", pb: 2 }}>
    <b>{row.name}</b>
    <small>{axis?.name ?? "محور گارانتی"} · {state.stores?.find((store) => store.id === row.store_id)?.name ?? "بک‌آفیس"} · {states[row.state]}</small>
    {row.reason && <small>{row.reason}</small>}
    {error && <Alert severity="error">{error}</Alert>}
    {row.state === "pending" && <>
      {axis && <>
        <TextField select label="عنوان نمایشی" value={group} onChange={(e) => setGroup(e.target.value)}>
          <MenuItem value="">ساخت عنوان نمایشی جدید</MenuItem>
          {axis.groups?.filter((item) => item.active).map((item) => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}
        </TextField>
        {!group && <TextField label="عنوان نمایشی جدید" value={name} onChange={(e) => setName(e.target.value)} inputProps={{ maxLength: 80 }} />}
        <Button onClick={() => void review(true)} disabled={busy || (!group && !name.trim())}>تأیید و افزودن گارانتی</Button>
      </>}
      <TextField label="دلیل رد درخواست" value={reason} onChange={(e) => setReason(e.target.value)} />
      <Button color="error" onClick={() => void review(false)} disabled={busy || !reason.trim()}>رد درخواست</Button>
    </>}
  </Stack>;
}

export function MissingWarrantyRequest({ axis, workspace, store, disabled }: { axis: AttributeDefinition; workspace: ProductWorkspace; store?: string; disabled?: boolean }) {
  const { execute, busy } = useWorkspace();
  const [shown, setShown] = useState(false);
  const [name, setName] = useState("");
  const [message, setMessage] = useState<{ ok: boolean; text: string }>();
  return <Stack gap={1}>
    <Button type="button" onClick={() => setShown(!shown)} disabled={disabled}>درخواست گارانتی واقعی جدید</Button>
    {shown && <>
      <TextField size="small" label="نام دقیق گارانتی واقعی" value={name} onChange={(e) => setName(e.target.value)} inputProps={{ maxLength: 80 }} />
      <Button type="button" disabled={busy || disabled || !name.trim()} onClick={async () => {
        setMessage(undefined);
        try {
          await execute({ action: "warranty.request.create", target: workspace.product.id, store_id: store, warranty_attribute_id: axis.id,
            name: name.trim(), version: 0, idempotency_key: crypto.randomUUID() });
          setMessage({ ok: true, text: "درخواست ثبت شد. بعد از تأیید، گارانتی در فهرست انتخاب تنوع می‌آید." });
          setName("");
        } catch (e) { setMessage({ ok: false, text: (e as Error).message }); }
      }}>ارسال درخواست</Button>
      {message && <Alert severity={message.ok ? "success" : "error"}>{message.text}</Alert>}
    </>}
  </Stack>;
}

export function ProductWarrantyRequests({ rows }: { rows?: WarrantyRequest[] }) {
  if (!rows?.length) return null;
  return <section className="panel">
    <h3>درخواست‌های گارانتی واقعی</h3>
    <ul>{rows.map((row) => <li key={row.id}>{row.name} · {states[row.state]}{row.reason && <small style={{ display: "block" }}>{row.reason}</small>}</li>)}</ul>
  </section>;
}
