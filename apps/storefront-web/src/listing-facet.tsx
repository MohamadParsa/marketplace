import { useId, useState } from "react";

type Option = { slug:string; name:string; depth?:number };

export function ListingFacet({name,options,selected,single,change}:{
  name:string; options:Option[]; selected:string[]; single?:boolean; change:(values:string[])=>void;
}) {
  const id=useId(), [expanded,setExpanded]=useState(false), [query,setQuery]=useState("");
  const labels=new Map(options.map(option=>[option.slug,option.name]));
  const normalize=(text:string)=>text.trim().toLowerCase().replace(/ي/g,"ی").replace(/ك/g,"ک").replace(/[\s\u200c]+/g," ");
  const term=normalize(query);
  const filtered=term ? options.filter(option=>normalize(option.name).includes(term)||normalize(option.slug).includes(term)) : options;
  const choices=expanded||term ? filtered : options.filter((o,i)=>i<5 || selected.includes(o.slug));
  const select=(value:string,checked:boolean)=>change(single ? (checked && value ? [value] : []) :
    [...selected.filter(item=>item!==value), ...(checked?[value]:[])]);
  return <fieldset className="plp-attribute" data-filter-id={name}>
    <legend>{name}</legend>
    {selected.length>0&&<div className="plp-filter-selected" aria-label={`فیلترهای انتخاب‌شدهٔ ${name}`}>
      {selected.map(value=><button type="button" key={value} aria-label={`حذف فیلتر ${name}، ${labels.get(value)??value}`} onClick={()=>select(value,false)}>{labels.get(value)??value} ×</button>)}
    </div>}
    {options.length>5&&<input className="plp-facet-search" type="search" aria-label={`جست‌وجو در ${name}`}
      placeholder={`جست‌وجو در ${name}`} value={query} onChange={event=>setQuery(event.target.value)}/>}
    <div id={id} className="plp-attribute-options" data-expanded={expanded||!!term}>
      {single&&<label><input type="radio" name={id} checked={!selected.length} onChange={()=>change([])}/>
        <span className="plp-attribute-check" aria-hidden="true"/><span>همهٔ دسته‌بندی‌ها</span></label>}
      {choices.map(option=><label key={option.slug} style={option.depth ? {marginInlineStart:Math.min(option.depth,5)*11} : undefined}>
        <input type={single?"radio":"checkbox"} name={single?id:undefined} checked={selected.includes(option.slug)}
          onChange={event=>select(option.slug,event.target.checked)}/>
        <span className="plp-attribute-check" aria-hidden="true"/>
        <span>{option.name}</span>
      </label>)}
      {!choices.length&&(!single||!!term)&&<p>گزینه‌ای برای این نتایج وجود ندارد.</p>}
    </div>
    {options.length>5&&!term&&<button type="button" className="plp-filter-more" aria-expanded={expanded} aria-controls={id}
      onClick={()=>setExpanded(!expanded)}>{expanded?"موارد کمتر":"موارد بیشتر"}</button>}
  </fieldset>;
}
