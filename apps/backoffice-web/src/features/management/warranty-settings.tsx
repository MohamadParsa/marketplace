import { useState } from "react";
import { Alert, Button, Checkbox, FormControlLabel, MenuItem, Stack, TextField } from "@mui/material";
import { PageHeader } from "../../shared/components";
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
  const axis = axes.find((item) => item.id === selected) ?? axes[0];
  return (
    <>
      <PageHeader title="گارانتی‌های نمایشی" description="نگاشت عنوان مشتری و بررسی درخواست گارانتی واقعی" />
      {!can("attribute.groups.set", "management") ? <Alert severity="warning">دسترسی مدیریت گارانتی ندارید.</Alert> : (
        <>
          <section className="panel product-form">
            <Alert severity="info">هر گارانتی واقعی را به یک عنوان فعال برای مشتری وصل کنید. گارانتی‌های بدون گروه با عنوان «گارانتی کالا» دیده می‌شوند.</Alert>
            {axis ? <TextField select label="محور گارانتی" value={axis.id} onChange={(event) => setSelected(event.target.value)}>
              {axes.map((item) => <MenuItem key={item.id} value={item.id}>{item.name} · {item.options.length} گزینه</MenuItem>)}
            </TextField> : <p>محور انتخابی گارانتی در کاتالوگ پیدا نشد.</p>}
            {axis && <WarrantyGroups key={axis.id + ":" + axis.version} axis={axis} />}
          </section>
          <section className="panel product-form">
            <h2>درخواست‌های گارانتی واقعی</h2>
            {!state.warranty_requests?.length && <p>درخواستی ثبت نشده است.</p>}
            {state.warranty_requests?.map((row) => <WarrantyReview key={row.id} row={row} axis={axes.find((item) => item.id === row.attribute_id)} />)}
          </section>
        </>
      )}
    </>
  );
}

function WarrantyGroups({ axis }: { axis: AttributeDefinition }) {
  const { execute, busy } = useWorkspace();
  const [groups, setGroups] = useState<AttributeGroup[]>(axis.groups ?? []);
  const [error, setError] = useState("");
  const update = (id: string, change: Partial<AttributeGroup>) =>
    setGroups(groups.map((group) => group.id === id ? { ...group, ...change } : group));
  const unassigned = axis.options.filter((value) => !groups.some((group) => group.active && group.values.includes(value)));
  return (
    <form className="product-form" onSubmit={async (event) => {
      event.preventDefault();
      setError("");
      try {
        await execute({ action: "attribute.groups.set", target: axis.id, version: axis.version, idempotency_key: crypto.randomUUID(),
          attribute: { ...axis, groups: groups.map((group) => ({ ...group, name: group.name.trim() })) } });
      } catch (e) { setError((e as Error).message); }
    }}>
      {error && <Alert severity="error">{error}</Alert>}
      <details>
        <summary>{unassigned.length} گارانتی واقعی بدون عنوان نمایشی</summary>
        <ul>{unassigned.map((value) => <li key={value}>{value}</li>)}</ul>
      </details>
      {groups.map((group) => (
        <Stack key={group.id} gap={1} component="section" sx={{ border: 1, borderColor: "divider", borderRadius: 2, p: 2 }}>
          <TextField label="عنوان نمایشی برای مشتری" value={group.name} required inputProps={{ maxLength: 80 }} onChange={(e) => update(group.id, { name: e.target.value })} />
          <MultiChoiceField label="گارانتی‌های واقعی" value={group.values} onChange={(values) => update(group.id, { values })} options={axis.options.map((value) => ({
            id: value, name: value, disabled: group.active && groups.some((other) => other.id !== group.id && other.active && other.values.includes(value)),
          }))} />
          <FormControlLabel label="فعال در سایت" control={<Checkbox checked={group.active} onChange={(e) => update(group.id, { active: e.target.checked })} />} />
          <Button type="button" onClick={() => setGroups(groups.filter((item) => item.id !== group.id))}>برداشتن گروه</Button>
        </Stack>
      ))}
      <Stack direction="row" gap={1}>
        <Button type="button" onClick={() => setGroups([...groups, { id: "w-" + crypto.randomUUID(), name: "", values: [], active: true }])}>افزودن گارانتی نمایشی</Button>
        <Button variant="contained" type="submit" disabled={busy || groups.some((group) => !group.name.trim() || !group.values.length)}>ذخیرهٔ نگاشت‌ها</Button>
      </Stack>
    </form>
  );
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
