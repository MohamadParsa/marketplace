export interface CancellationSnapshot {blocked:boolean;source_level:string;source_name?:string;source_id?:string;source_version?:number}
export const cancellationNotice = "انصراف اختیاری از این کالا پیش از ارسال محدود است؛ خرابی، مرجوعی و رسیدگی پشتیبانی طبق روال بررسی می‌شوند.";

// Display only: original attribute values and order snapshots remain intact.
export const warrantyDisplay = (value:string) => value
  .replace(/\s*[-–—]?[\s]*عدم امکان کنسلی پس از ثبت سفارش/g, "")
  .replace(/\s*[-–—]?[\s]*عدم امکان مرجوعی با دلیل «انصراف از خرید»/g, "")
  .replace(/[0-9٠-٩]+(?=\s*ماه)/g, digits=>digits.replace(/[0-9٠-٩]/g,d=>"۰۱۲۳۴۵۶۷۸۹"[d>="٠"?d.charCodeAt(0)-1632:Number(d)]))
  .trim();
