import { CreateButton } from "../../shared/create-button";
import { WorkMenu } from "../../shared/workspace-layout";
import { OptionSelect } from "../../shared/option-select";
import { useState } from "react";
import { Button, TextField } from "@mui/material";
import { DataTable, Status } from "../../shared/components";
import { useWorkspace } from "../../shared/workspace";
import type { Brand } from "../../shared/types";
import {
  CatalogIcon,
  CatalogIconDialog,
  type IconTarget,
} from "./catalog-icon";

const norm = (v: string) =>
  v.trim().replace(/ي/g, "ی").replace(/ك/g, "ک").toLocaleLowerCase();
export function BrandCatalogGrid({
  onEdit,
}: {
  onEdit: (brand?: Brand) => void;
}) {
  const { state, busy, can } = useWorkspace();
  const [name, setName] = useState(""),
    [english, setEnglish] = useState(""),
    [active, setActive] = useState("all"),
    [image, setImage] = useState("all");
  const [icon, setIcon] = useState<IconTarget>();
  const [applied, setApplied] = useState({
    name: "",
    english: "",
    active: "all",
    image: "all",
  });
  const rows = (state.brands ?? []).filter(
    (b) =>
      norm(b.name + " " + (b.slug ?? "")).includes(norm(applied.name)) &&
      norm(b.english_name ?? "").includes(norm(applied.english)) &&
      (applied.active === "all" || b.active === (applied.active === "yes")) &&
      (applied.image === "all" || !!b.icon_id === (applied.image === "yes")),
  );
  const choice = (
    label: string,
    value: string,
    change: (v: string) => void,
    options: string[][],
  ) => (
    <div className="catalog-filter-choice" role="group" aria-label={label}>
      <div>
        <OptionSelect
          label={label}
          multiple={false}
          options={options.map(([key, text]) => ({
            id: String(key),
            name: String("" + text + ""),
            selected: key === value,
            disabled: false,
            onSelect: () => change(key),
          }))}
        />
      </div>
    </div>
  );
  const renderName = (b: Brand) => (
    <div className="catalog-name">
      <CatalogIcon
        kind="brand"
        name={b.name}
        iconId={b.active ? b.icon_id : undefined}
      />
      <b>{b.name}</b>
    </div>
  );

  const renderActions = (brand: Brand) => (
    <div className="work-row-actions">
      <Button size="small" variant="outlined" disabled={busy || !can("catalog.brand.update","management")} onClick={() => onEdit(brand)}>ویرایش برند</Button>
      <WorkMenu label={"سایر عملیات " + brand.name} items={[
        { label: "تصویر برند", disabled: busy || !(can("brand.icon.set","management") || can("brand.icon.remove","management")), run: () => setIcon({ ...brand, kind: "brand" }) },
      ]}/>
    </div>
  );
  return (
    <>
      <section aria-label="فهرست برندها" className="category-catalog-grid">
        <DataTable
          mobileRow={(row) => (
            <>
              {renderName(row)}
              <div className="mobile-row-statuses"><span>{row.active ? "فعال" : "غیرفعال"}</span></div>
              {renderActions(row)}
            </>
          )}
          actions={
            <CreateButton
              variant="contained"
              disabled={busy || !can("catalog.brand.create", "management")}
              onClick={() => onEdit()}
            >
              برند جدید
            </CreateButton>
          }
          refresh={true}
          filters={<form className="work-filter-bar" onSubmit={event=>{event.preventDefault();setApplied({name,english,active,image});}}>
            <TextField size="small" placeholder="نام فارسی یا نشانی برند" inputProps={{"aria-label":"جست‌وجوی برند"}} value={name} onChange={event=>setName(event.target.value)}/>
            <TextField placeholder="نام انگلیسی برند" inputProps={{"aria-label":"نام انگلیسی برند"}} value={english} onChange={event=>setEnglish(event.target.value)}/>
            {choice("وضعیت برند",active,setActive,[["all","همه وضعیت‌ها"],["yes","فعال"],["no","غیرفعال"]])}
            {choice("تصویر برند",image,setImage,[["all","همه تصاویر"],["yes","دارای تصویر"],["no","بدون تصویر"]])}
            <Button type="submit" variant="outlined">جست‌وجو</Button>
            {(applied.name||applied.english||applied.active!=="all"||applied.image!=="all")&&<Button onClick={()=>{
              setName("");setEnglish("");setActive("all");setImage("all");setApplied({name:"",english:"",active:"all",image:"all"});
            }}>پاک‌کردن</Button>}
          </form>}
          searchable={false}
          filterKey={JSON.stringify(applied)}
          rows={rows}
          columns={[
            {
              title: "نام فارسی",
              render: renderName,
            },
            {
              title: "نام انگلیسی",
              render: (b) => <span dir="ltr">{b.english_name || "—"}</span>,
            },
            { title: "نشانی", render: row => <bdi>{row.slug || "—"}</bdi> },
            { title: "وضعیت", render: b => <Status value={b.active?"success":"inactive"} text={b.active?"فعال":"غیرفعال"}/> },
            {
              title: "تصویر",
              render: (b) => (b.icon_id ? "دارای تصویر" : "پیش‌فرض"),
            },
            {
              title: "محصولات متصل",
              render: (b) =>
                (state.products ?? [])
                  .filter((p) => p.brand_id === b.id)
                  .length.toLocaleString("fa-IR"),
            },
            {
              title: "عملیات",
              render: renderActions,
            },
          ]}
        />
      </section>
      {icon && (
        <CatalogIconDialog target={icon} close={() => setIcon(undefined)} />
      )}
    </>
  );
}
