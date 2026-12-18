import { useState, type FormEvent } from "react";
import { Alert, TextField } from "@mui/material";
import { ChoiceField } from "../../shared/option-select";
import type { Product } from "../../shared/types";
import { useWorkspace } from "../../shared/workspace";

export const productIdentityForm = "product-identity-editor";

export function ProductIdentityEditor({
  product,
  saving,
  setSaving,
  onSaved,
  onEdit,
}: {
  product: Product;
  saving: boolean;
  setSaving: (saving: boolean) => void;
  onSaved: () => Promise<unknown>;
  onEdit: () => void;
}) {
  const { can, state, execute } = useWorkspace();
  const editable = can("catalog.product.update", "management");
  const [name, setName] = useState(product.name);
  const [englishName, setEnglishName] = useState(product.english_name ?? "");
  const [brand, setBrand] = useState(product.brand_id ?? "");
  const [error, setError] = useState("");
  const [commandKey, setCommandKey] = useState(() => crypto.randomUUID());
  const dirty = name !== product.name || englishName !== (product.english_name ?? "") || brand !== (product.brand_id ?? "");

  const update = (setter: (value: string) => void, value: string) => {
    setter(value);
    setCommandKey(crypto.randomUUID());
    setError("");
    onEdit();
  };

  async function save(event: FormEvent) {
    event.preventDefault();
    if (!editable || saving || !dirty || !name.trim()) return;
    setSaving(true);
    setError("");
    onEdit();
    try {
      await execute({
        action: "catalog.product.update",
        target: product.id,
        version: product.version,
        idempotency_key: commandKey,
        catalog: {
          name: name.trim(),
          english_name: englishName.trim(),
          brand_id: brand,
          category_id: product.category_id,
          description: product.description ?? "",
          parent_id: "",
          published: product.status === "published",
          preserve_publication: true,
        },
      });
      await onSaved();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "ذخیرهٔ اطلاعات پایه انجام نشد.");
    } finally {
      setSaving(false);
    }
  }

  return <form id={productIdentityForm} onSubmit={save} className="compact-editor-stack">
    <h2>اطلاعات پایهٔ کالا</h2>
    <div className="compact-editor-grid">
      <TextField label="نام فارسی" value={name} onChange={event => update(setName, event.target.value)}
        required disabled={!editable || saving} inputProps={{ maxLength: 160 }}/>
      <TextField label="نام انگلیسی" value={englishName} onChange={event => update(setEnglishName, event.target.value)}
        disabled={!editable || saving} inputProps={{ dir: "ltr", maxLength: 160 }}/>
      <TextField label="دسته" value={state.categories?.find(row => row.id === product.category_id)?.name ?? "—"}
        InputProps={{ readOnly: true }} />
      <ChoiceField label="برند" value={brand} onChange={value => update(setBrand, value)}
        options={(state.brands ?? []).filter(row => row.active || row.id === brand).map(row => ({ id: row.id, name: row.name }))}
        clearLabel="بدون برند" disabled={!editable || saving}/>
    </div>
    {error && <Alert severity="error">{error}</Alert>}
  </form>;
}
