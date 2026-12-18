import { GuidedFormTitle } from "../../shared/section-help";
import { useState } from "react";
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle } from "@mui/material";
import { ChoiceField } from "../../shared/option-select";
import { useWorkspace } from "../../shared/workspace";
import type { Category, CancellationSnapshot } from "../../shared/types";

export type PolicyTarget = { id:string; level:"category"|"product"|"variant"; name:string; version:number; withdrawal_blocked?:boolean; effective:CancellationSnapshot };
export function categoryCancellation(categories:Category[], id:string):CancellationSnapshot {
  const seen=new Set<string>();
  while(id&&!seen.has(id)) {
    seen.add(id);const c=categories.find(row=>row.id===id);if(!c)break;
    if(c.withdrawal_blocked!=null)return {blocked:c.withdrawal_blocked,source_level:"category",source_name:c.name};
    id=c.parent_id??"";
  }
  return {blocked:false,source_level:"default"};
}
export function CancellationPolicyDialog({target,close,onSaved}:{target:PolicyTarget;close:()=>void;onSaved?:()=>Promise<unknown>}) {
  const {execute,busy,can,surface}=useWorkspace();
  const [value,setValue]=useState(target.withdrawal_blocked==null?"inherit":target.withdrawal_blocked?"on":"off");
  const [error,setError]=useState("");
  const allowed=surface==="backoffice"&&can("catalog.cancellation.set","management");
  async function save(){try{setError("");await execute({action:"catalog.cancellation.set",target:target.id,policy_level:target.level,version:target.version,value});await onSaved?.();close()}catch(e){setError(e instanceof Error?e.message:"ذخیره انجام نشد.")}}
  return <Dialog open fullWidth maxWidth="sm" onClose={()=>!busy&&close()}>
    <GuidedFormTitle section="catalog-cancellation">سیاست انصراف اختیاری · {target.name}</GuidedFormTitle>
    <DialogContent className="user-editor">
      {error&&<Alert severity="error">{error}</Alert>}
      <Alert severity="info">این گزینه فقط انصراف اختیاری مشتری پیش از ارسال را محدود می‌کند. درخواست خرابی و مرجوعی، عدم تأمین فروشگاه و رسیدگی پشتیبانی باقی می‌مانند. سفارش‌های قبلی تغییر نمی‌کنند.</Alert>
      <ChoiceField label="محدودیت انصراف اختیاری" value={value} disabled={busy||!allowed} options={[{id:"inherit",name:"ارث‌بری از سطح بالاتر؛ پیش‌فرض آزاد"},{id:"on",name:"فعال؛ انصراف اختیاری مشتری محدود شود"},{id:"off",name:"غیرفعال؛ انصراف اختیاری مجاز باشد"}]} onChange={setValue}/>
      <p>وضعیت مؤثر ذخیره‌شده: <strong>{target.effective.blocked?"انصراف اختیاری محدود است":"انصراف اختیاری محدود نیست"}</strong></p>
      <p>منشأ: {({category:"دسته",product:"محصول",variant:"تنوع",default:"پیش‌فرض آزاد"} as Record<string,string>)[target.effective.source_level]} {target.effective.source_name}</p>
      <p className="muted">اولویت: تنوع، محصول، نزدیک‌ترین دسته یا والد. متن گارانتی تعیین‌کننده این سیاست نیست.</p>
    </DialogContent>
    <DialogActions><Button disabled={busy} onClick={close}>بستن</Button><Button variant="contained" disabled={busy||!allowed} onClick={()=>void save()}>ذخیره سیاست</Button></DialogActions>
  </Dialog>;
}
