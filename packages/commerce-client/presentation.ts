export const persianText = (value:string) => value.replace(/[0-9٠-٩]/g,d=>"۰۱۲۳۴۵۶۷۸۹"[d>="٠"?d.charCodeAt(0)-1632:Number(d)]);
const normalized = (value:string) => value.trim().replace(/[۰-۹٠-٩]/g,d=>String(d.charCodeAt(0)-(d>="۰"?1776:1632))).replace(/\s+/g," ");
type AddressParts={province?:string;city?:string;full_address?:string;street?:string;house_number?:string;unit?:string};

// Format a snapshot; never fetch today's address or rewrite stored free text.
export function addressText(address?:AddressParts):string {
  if(!address)return "";
  const locality=[address.province,address.city].filter((v):v is string=>!!v?.trim()).filter((v,i,a)=>a.findIndex(other=>normalized(other)===normalized(v))===i);
  const parts=(address.full_address?.trim()||address.street?.trim()||"").split(/[،,\n]+/).map(part=>part.trim()).filter(Boolean);
  // Only recognize exact, leading locality components; street/building names remain intact.
  while(parts.length&&locality.some(value=>normalized(value)===normalized(parts[0].replace(/^(?:استان|شهر)\s+/,""))))parts.shift();
  const detail=parts.join("، ");
  const hasLabel=(label:string,value:string)=>{
    const escaped=normalized(value).replace(/[.*+?^${}()|[\]\\]/g,"\\$&");
    return new RegExp(`(?:^|[\\s،,؛])${label}\\s*[:：]?\\s*${escaped}(?=$|[\\s،,؛])`).test(normalized(detail));
  };
  const result=[...locality,detail];
  if(address.house_number?.trim()&&!hasLabel("پلاک",address.house_number))result.push("پلاک "+address.house_number.trim());
  if(address.unit?.trim()&&!hasLabel("واحد",address.unit))result.push("واحد "+address.unit.trim());
  return persianText(result.filter(Boolean).join("، "));
}

export function snapshotImageURL(src:string|undefined,base=""):string|undefined {
  if(!src?.trim())return undefined;
  if(/^https?:\/\//i.test(src))return src;
  if(src.startsWith("//")||/^[a-z][a-z0-9+.-]*:/i.test(src))return undefined;
  return base.replace(/\/$/,"")+"/"+src.replace(/^\//,"");
}

export function accountDisplayName(name?:string,fallback?:string):string {
  return name?.trim()||fallback?.trim()||"حساب کاربری";
}
