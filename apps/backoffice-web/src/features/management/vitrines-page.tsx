import { GuidedFormTitle } from "../../shared/section-help";
import { TaskSteps } from "../../shared/task-steps";
import { Add, DashboardOutlined, OpenInNewOutlined, PaletteOutlined, WebAssetOutlined } from "@mui/icons-material";
import { WorkNavigation, WorkQueue, WorkQueueRow, WorkTopics } from "../../shared/workspace-layout";
import { Alert, Autocomplete, Box, Button, Checkbox, Chip, Dialog, DialogContent, FormControlLabel, MenuItem, Stack, Tab, Tabs, TextField } from "@mui/material";
import { SectionHelp } from "../../shared/section-help";
import { useQuery } from "@tanstack/react-query";
import { Link, useLocation, useNavigate, useParams, useSearchParams } from "react-router-dom";
import { useEffect, useState, type FormEvent } from "react";
import { apiRequest, loadVitrineAsset, uploadVitrineAsset } from "../../shared/api";
import { DataTable, PageHeader } from "../../shared/components";
import { useWorkspace } from "../../shared/workspace";
import { HomeSectionsPage, sectionKinds } from "./home-sections-page";
import { HomeLayoutPage } from "./home-layout-page";

type Surface = "backoffice" | "seller";
type Theme = "cherriva" | "gold" | "digital" | "pet";
type Palette = { primary?: string; secondary?: string; background?: string };
type Domain = { host: string; custom?: boolean; verified: boolean; challenge?: string };
type Option = { id: string; name: string };
type Site = {
  id: string; version: number; kind: "category" | "seller"; name: string; logo_url?: string;
  theme: Theme; palette: Palette; domains: Domain[]; canonical_host: string; published: boolean;
  seller_ready: boolean; store_id?: string; category_ids?: string[];
  payment_method_ids?: string[]; shipping_method_ids?: string[];
};
type Directory = { items: Site[]; base_domain?: string; local_storefront_url?: string; categories?: Option[]; stores?: Option[]; shipping?: Option[]; payments?: Option[] };
type Form = {
  version: number; kind: Site["kind"]; name: string; theme: Theme; palette: Palette; subdomain: string;
  custom_host: string; custom_primary: boolean; published: boolean; seller_ready: boolean;
  store_id: string; category_ids: string[]; payment_method_ids: string[]; shipping_method_ids: string[];
};
type PreviewSection = {
  id: string; title: string; description: string; kind: keyof typeof sectionKinds; hide_heading?: boolean;
  banners?: { desktop_url: string; mobile_url: string; alt?: string }[];
  circles?: { title: string }[];
  rail?: { products: { id: string; name: string; image_url?: string; price: number }[] };
};
type Preview = { site: Site; home: { managed_sections?: PreviewSection[] } };
const labels: Record<Theme,string> = { cherriva:"چریوا", gold:"طلا", digital:"دیجیتال", pet:"پت‌شاپ" };
const palettes: Record<Theme,Required<Palette>> = {
  cherriva:{primary:"#8b2450",secondary:"#691737",background:"#fbf3f6"},
  gold:{primary:"#765016",secondary:"#50320f",background:"#fcf9f2"},
  digital:{primary:"#354ad4",secondary:"#202e68",background:"#f4f6fb"},
  pet:{primary:"#215842",secondary:"#174534",background:"#fbf8f2"},
};
const empty: Form = {
  version:0,kind:"category",name:"چریوا",theme:"cherriva",palette:{},subdomain:"",custom_host:"",
  custom_primary:false,published:false,seller_ready:false,store_id:"",category_ids:[],payment_method_ids:[],shipping_method_ids:[],
};
function storefrontVitrineURL(host: string, localStorefrontURL?: string) {
  if (localStorefrontURL && host.endsWith(".localhost")) {
    const local = new URL(localStorefrontURL);
    local.hostname = host;
    return local.href;
  }
  return "https://"+host+"/";
}

function formFor(site?: Site): Form {
  if (!site) return empty;
  const sub = site.domains.find(domain => !domain.custom);
  const custom = site.domains.find(domain => domain.custom);
  return {...empty,...site,subdomain:sub?.host.split(".")[0] ?? "",custom_host:custom?.host ?? "",
    custom_primary:Boolean(custom && custom.host===site.canonical_host),store_id:site.store_id ?? "",
    category_ids:site.category_ids ?? [],payment_method_ids:site.payment_method_ids ?? [],shipping_method_ids:site.shipping_method_ids ?? []};
}
function inputFor(form: Form): Form {
  const { version,kind,name,theme,palette,subdomain,custom_host,custom_primary,published,seller_ready,store_id,category_ids,payment_method_ids,shipping_method_ids } = form;
  return {version,kind,name,theme,palette,subdomain,custom_host,custom_primary,published,seller_ready,store_id,category_ids,payment_method_ids,shipping_method_ids};
}
export function useVitrines(token: string, surface: Surface, enabled: boolean) {
  return useQuery({
    queryKey:["vitrines",surface,token],
    queryFn:()=>apiRequest<Directory>("/"+surface+"/vitrines",token),
    enabled,
    staleTime:15_000,
  });
}
function ChoiceList({ label, all = [], selected, change, help }: {
  label: string; all?: Option[]; selected: string[]; change: (ids: string[])=>void; help?: string;
}) {
  const options = [...all, ...selected.filter(id=>!all.some(option=>option.id===id)).map(id=>({id,name:id}))];
  return <Autocomplete multiple options={options} value={options.filter(option=>selected.includes(option.id))}
    isOptionEqualToValue={(a,b)=>a.id===b.id} getOptionLabel={option=>option.name}
    onChange={(_,items)=>change(items.map(item=>item.id))}
    renderInput={params=><TextField {...params} label={label} helperText={help} />} />;
}
function Media({ endpoint, token, id, alt, compact = false }: { endpoint:string; token:string; id?:string; alt:string; compact?:boolean }) {
  const [url,setURL] = useState("");
  useEffect(()=>{
    setURL("");
    if (!id) return;
    let active=true;
    let local="";
    void loadVitrineAsset(endpoint,token,id).then(blob=>{
      if(!active)return;
      local=URL.createObjectURL(blob);
      setURL(local);
    }).catch(()=>{});
    return ()=>{active=false;if(local)URL.revokeObjectURL(local);};
  },[endpoint,id,token]);
  return url ? <Box component="img" src={url} alt={alt} sx={{width:compact?90:"100%",maxHeight:compact?54:190,objectFit:"contain",background:"white",borderRadius:1}} /> : null;
}
function VitrinePreviewDialog({ site, endpoint, token, onClose }: { site: Site; endpoint: string; token:string; onClose:()=>void }) {
  const [mobile,setMobile]=useState(false);
  const query=useQuery({queryKey:["vitrine-preview",endpoint,site.version],queryFn:()=>apiRequest<Preview>(endpoint+"/preview",token)});
  const palette={...palettes[site.theme],...site.palette};
  const mediaID=(url?:string)=>url?.split("/").pop();
  const money=(price:number)=>Intl.NumberFormat("fa-IR").format(Math.round(price/10))+" تومان";
  return <Dialog open fullWidth maxWidth="lg" onClose={onClose}>
    <GuidedFormTitle section="vitrines">پیش‌نمایش {site.name}</GuidedFormTitle>
    <DialogContent>
      <Stack direction="row" gap={1} mb={2}>
        <Button variant={mobile?"text":"contained"} onClick={()=>setMobile(false)}>دسکتاپ</Button>
        <Button variant={mobile?"contained":"text"} onClick={()=>setMobile(true)}>موبایل</Button>
      </Stack>
      {query.isPending&&<p role="status">در حال بارگذاری…</p>}
      {query.isError&&<Alert severity="error">دریافت پیش‌نمایش انجام نشد.</Alert>}
      <Box className="panel-color-preview" sx={{width:"100%",maxWidth:mobile?390:980,mx:"auto",border:"1px solid",borderColor:"divider",borderRadius:2,overflow:"hidden",background:palette.background,color:"#242424"}}>
        <Stack sx={{background:palette.secondary,color:"white",p:2}} direction="row" alignItems="center" gap={1}>
          <Media endpoint={endpoint} token={token} id={mediaID(site.logo_url)} alt="" compact />
          <strong>{site.name}</strong>
          <span dir="ltr">{site.canonical_host}</span>
        </Stack>
        <Stack gap={1.5} p={1.5}>
          {query.data?.home.managed_sections?.map(section=><Box key={section.id} sx={{p:1,borderRadius:2,background:"white",border:"1px solid #0002"}}>
            {!section.hide_heading&&<>{section.title && <b>{section.title}</b>}{section.description && <p>{section.description}</p>}</>}
            {!!section.banners?.length&&<Box sx={{display:"grid",gridTemplateColumns:"repeat("+(section.kind==="banner-four-row"?4:section.kind==="banner-pair"||section.kind==="banner-four-grid"?2:1)+", minmax(0, 1fr))",gap:1}}>
              {(section.kind==="slideshow"?section.banners.slice(0,1):section.banners).map((b,i)=>
                <Media key={i} endpoint={endpoint} token={token} id={mediaID(mobile?b.mobile_url:b.desktop_url)} alt={b.alt ?? section.title} />)}
            </Box>}
            {!!section.circles?.length&&<Stack direction="row" gap={1} flexWrap="wrap">{section.circles.map((row,i)=><Chip key={i} label={row.title} />)}</Stack>}
            {!!section.rail?.products.length&&<Box sx={{display:"grid",gap:1,gridTemplateColumns:"repeat("+(mobile?2:4)+", minmax(0, 1fr))"}}>
              {section.rail.products.map(row=><Box key={row.id} sx={{p:1,borderRadius:1,border:"1px solid #0002"}}>
                <p>{row.name}</p><b style={{color:palette.secondary}}>{money(row.price)}</b>
              </Box>)}
            </Box>}
          </Box>)}
          {query.data&&!query.data.home.managed_sections?.length&&<p>هنوز سکشنی برای چینش این ویترین انتخاب نشده است.</p>}
        </Stack>
      </Box>
      <Button sx={{mt:2}} onClick={onClose}>بستن</Button>
    </DialogContent>
  </Dialog>;
}

export function VitrinesPage() {
  const { vitrineId } = useParams();
  if (vitrineId) return <VitrineEditor key={vitrineId} vitrineID={vitrineId} />;
  return <VitrineDirectoryPage />;
}

function VitrineDirectoryPage() {
  const { authToken, surface } = useWorkspace();
  const seller = surface === "seller";
  const query = useVitrines(authToken, surface, true);
  const onlySite = seller && query.data?.items.length === 1 ? query.data.items[0] : undefined;
  if (onlySite) return <VitrineEditor key={onlySite.id} vitrineID={onlySite.id}/>;
  return <>
    <PageHeader title={seller ? "ویترین‌های فروشگاه" : "سایت و ویترین‌ها"} description="دامنه، ظاهر و وضعیت هر ویترین را بررسی کنید." areaNavigation={false}
      action={<div className="vitrine-actions">
        <SectionHelp section="vitrines" label="راهنمای ویترین" />
      </div>} />

    {!seller && <WorkTopics label="مدیریت سایت‌ها" items={[
      { to: "/vitrines/new", label: "ویترین جدید", description: "محدودهٔ کالاها، دامنه و تم", icon: <Add/> },
      { to: "/home-sections", label: "صفحهٔ اصلی چریوا", description: "سکشن‌ها، چینش و پیش‌نمایش", icon: <DashboardOutlined/> },
    ]}/>}
    {query.isPending && <p role="status">در حال دریافت ویترین‌ها…</p>}

    {query.error && <Alert severity="error" action={<Button onClick={() => void query.refetch()}>تلاش مجدد</Button>}>{query.error.message}</Alert>}
    {query.isSuccess && <DataTable
          refresh={() => query.refetch({ throwOnError: true })} rows={query.data.items} showExport={false} searchPlacement="inline"
      empty={seller ? "ادمین هنوز ویترینی برای این حساب فعال نکرده است." : "هنوز ویترینی تعریف نشده است."}
      columns={[
        { title: "نام ویترین", render: row => <Link to={"/vitrines/" + encodeURIComponent(row.id)}>{row.name}</Link> },
        { title: "دامنه", render: row => <span dir="ltr">{row.canonical_host}</span> },
        { title: "نوع", render: row => row.kind === "seller" ? "فروشنده" : "دسته‌بندی" },
        { title: "تم", render: row => labels[row.theme] },
        { title: "وضعیت", render: row => <Chip size="small" variant="outlined" color={row.published ? "success" : "default"} label={row.published ? "منتشرشده" : "پیش‌نویس"} /> },
        { title: "عملیات", render: row => <Button size="small" component={Link} to={"/vitrines/" + encodeURIComponent(row.id)}>مدیریت</Button> },
      ]} />}
  </>;
}

function VitrineEditor({ vitrineID }: { vitrineID: string }) {
  const {authToken:token,surface}=useWorkspace();
  const seller=surface==="seller";
  const base="/"+surface+"/vitrines";
  const query=useVitrines(token,surface,true);
  const navigate = useNavigate();
  const [step,setStep]=useState(0);
  const [sectionStart,setSectionStart]=useState<"presets" | "copy">();
  const location = useLocation();
  const start = location.state?.sectionStart;
  const initialSectionAction = start === "presets" || start === "copy" ? start : undefined;
  useEffect(() => {
    if (initialSectionAction && !query.isPending) {
      navigate(location.pathname + location.search, { replace: true, state: null });
    }
  }, [initialSectionAction, location.pathname, location.search, navigate, query.isPending]);
  const [params, setParams] = useSearchParams();
  const tabs = seller
    ? [["identity", "هویت و ظاهر"], ["sections", "سکشن‌ها و چینش"]]
    : [["identity", "هویت و دامنه"], ["sections", "سکشن‌ها و چینش"], ["purchase", "ارسال و پرداخت"], ["publish", "انتشار و اتصال دامنه"]];
  const requestedTab = params.get("tab");
  const tab = vitrineID !== "new" && requestedTab && tabs.some(([id]) => id === requestedTab) ? requestedTab : seller ? "overview" : "identity";
  const layoutView = params.get("sectionView") === "layout";
  function changeTab(value: string) {
    setError("");
    setMessage("");
    const next = new URLSearchParams(params);
    if (value !== "sections") next.delete("sectionView");
    if (value === (seller ? "overview" : "identity")) next.delete("tab");
    else next.set("tab", value);
    setParams(next);
  }
  const [draft,setDraft]=useState<Form>(empty);
  const [pending,setPending]=useState(false);
  const [message,setMessage]=useState("");
  const [error,setError]=useState("");
  const [preview,setPreview]=useState(false);
  const [httpsStatus,setHTTPSStatus]=useState<Record<string, "checking" | "ready" | "failed">>({});
  async function checkHTTPS(siteID: string, host: string) {
    const key=siteID+"/"+host;
    const setStatus=(status: "checking" | "ready" | "failed")=>setHTTPSStatus(current=>({...current,[key]:status}));
    setStatus("checking");
    try {
      const response=await fetch("https://"+host+"/.well-known/cherriva-vitrine",{
        credentials:"omit",redirect:"error",cache:"no-store",signal:AbortSignal.timeout(6000),
      });
      const proof=response.ok ? await response.json() : null;
      setStatus(proof?.id===siteID&&proof.host===host ? "ready" : "failed");
    } catch {
      setStatus("failed");
    }
  }
  const site=query.data?.items.find(row=>row.id===vitrineID);
  const endpoint=site?base+"/"+encodeURIComponent(site.id):"";
  const creating=!seller&&vitrineID==="new";
  function select(next?: Site){
    setStep(0);
    setDraft(formFor(next));
    setError("");
    setMessage("");
  }
  useEffect(()=>{
    if (site) select(site);
  },[site?.id]);
  async function perform(action:()=>Promise<void>){
    setPending(true);setError("");setMessage("");
    try{await action();}
    catch(error){setError(error instanceof Error ? error.message : "ذخیره انجام نشد.");}
    finally{setPending(false);}
  }
  function change<K extends keyof Form>(key:K,value:Form[K]){
    setDraft(previous=>({...previous,[key]:value}));
  }
  async function save(event:FormEvent){
    event.preventDefault();
    if(creating&&step<3){
      if(step===0&&draft.kind==="category"&&!draft.category_ids.length){setError("حداقل یک دسته را انتخاب کنید.");return;}
      if(step===0&&draft.kind==="seller"&&!draft.store_id){setError("فروشگاه ویترین را انتخاب کنید.");return;}
      setError("");
      setStep(step+1);
      return;
    }
    await perform(async()=>{
      const currentVersion=draft.version;
      const out=seller
        ? await apiRequest<Site>(endpoint+"/brand",token,{version:currentVersion,name:draft.name,theme:draft.theme,palette:draft.palette},undefined,"PATCH")
        : await apiRequest<Site>(endpoint||base,token,inputFor({...draft,version:currentVersion}),undefined,endpoint?"PUT":"POST");
      await query.refetch();
      if (creating) navigate("/vitrines/" + encodeURIComponent(out.id) + "?tab=sections", {
        replace: true, state: { sectionStart },
      });
      else setDraft(formFor(out));
      setMessage("تنظیمات ویترین ذخیره شد.");
    });
  }
  const custom=site?.domains.find(domain=>domain.custom);
  const palette={...palettes[draft.theme],...draft.palette};
  const scope=draft.kind==="seller" ? query.data?.stores?.find(store=>store.id===draft.store_id)?.name : (query.data?.categories ?? []).filter(category=>draft.category_ids.includes(category.id)).map(category=>category.name).join("، ");

  return <>
    <PageHeader title={creating ? "ویترین جدید" : seller && tab === "overview" ? "ویترین فروشگاه" : site?.name || "مدیریت ویترین"}
      description={seller ? (site?.name ? site.name + " · " : "") + "ظاهر، سکشن‌های صفحهٔ اصلی و پیش‌نمایش ویترین" : "محدودهٔ کالاها، نشانی و ظاهر ویترین را مشخص کنید."}
      areaNavigation={false} action={<>
        <SectionHelp section="vitrines" label="راهنمای ویترین" />
        {seller && tab !== "overview" ? <Button variant="outlined" onClick={()=>changeTab("overview")}>بازگشت به کارهای ویترین</Button> :
          <Button component={Link} to={seller && query.data?.items.length === 1 ? "/my-stores" : "/vitrines"} variant="outlined">
            {seller && query.data?.items.length === 1 ? "تنظیم فروشگاه" : "فهرست ویترین‌ها"}
          </Button>}
      </>}/>
    {query.isPending&&<p role="status">در حال دریافت ویترین‌ها…</p>}
    {query.isError&&<Alert severity="error" action={<Button onClick={()=>void query.refetch()}>تلاش مجدد</Button>}>دریافت ویترین‌ها انجام نشد.</Alert>}
    {seller&&query.data?.items.length===0&&<Alert severity="info">ادمین هنوز ویترینی برای این حساب فعال نکرده است.</Alert>}
    {!seller&&query.data&&!query.data.base_domain&&<Alert severity="warning">دامنهٔ پایهٔ ویترین‌ها هنوز در تنظیمات محیط وارد نشده است.</Alert>}
    {query.isSuccess && !site && !creating && <Alert severity="warning">این ویترین در فهرست مجاز شما نیست.</Alert>}
    {seller && site && tab === "overview" && <WorkQueue title="کارهای ویترین"
      navigation={<div className="dashboard-queue-heading"><h2>کارهای ویترین</h2></div>}>
      <WorkQueueRow icon={<PaletteOutlined/>} title="ظاهر و هویت" description="نام نمایشی، لوگو، تم و رنگ‌ها"
        action={<Button variant="outlined" size="small" onClick={()=>changeTab("identity")}>تنظیم ظاهر</Button>}/>
      <WorkQueueRow icon={<DashboardOutlined/>} title="صفحهٔ اصلی" description="چینش و سکشن‌های مختص ویترین"
        action={<Button variant="outlined" size="small" onClick={()=>changeTab("sections")}>چینش صفحه</Button>}/>
      <WorkQueueRow icon={<OpenInNewOutlined/>} title="مشاهدهٔ ویترین" description={site.published ? site.canonical_host : "پیش‌نویس آمادهٔ بازبینی"}
        action={<div className="work-row-actions">
          <Button variant="outlined" size="small" onClick={()=>setPreview(true)}>باز کردن پیش‌نمایش</Button>
          {site.published && <Button variant="outlined" size="small" component="a"
            href={storefrontVitrineURL(site.canonical_host,query.data?.local_storefront_url)}
            target="_blank" rel="noopener noreferrer">مشاهدهٔ ویترین</Button>}
        </div>}/>
    </WorkQueue>}
    {query.data && (creating || site) && tab !== "overview" && <Stack gap={2}>
      {site && <div className="vitrine-actions work-record-tools">
        <Chip size="small" color={site.published ? "success" : "default"} label={site.published ? "ویترین منتشرشده" : "ویترین پیش‌نویس"} />
        <Button variant="outlined" onClick={()=>setPreview(true)}>پیش‌نمایش</Button>
        {site.published&&<Button variant="outlined" component="a" href={storefrontVitrineURL(site.canonical_host,query.data.local_storefront_url)}
          target="_blank" rel="noopener noreferrer">مشاهدهٔ ویترین</Button>}
      </div>}
      {site && <Tabs aria-label="مدیریت ویترین" value={tab} onChange={(_, value: string) => changeTab(value)}
        variant="scrollable" scrollButtons="auto">
        {tabs.map(([value,label]) =>
          <Tab key={value} id={"vitrine-tab-"+value} aria-controls={"vitrine-panel-"+value} value={value} label={label} />)}
      </Tabs>}
      <div id={site ? "vitrine-panel-"+tab : undefined} role={site ? "tabpanel" : undefined} aria-labelledby={site ? "vitrine-tab-"+tab : undefined}>
      {tab==="sections"&&site&&<>
        <section className="work-queue vitrine-layout-editor" aria-label="مدیریت محتوای ویترین">
          <WorkNavigation label="محتوای ویترین" items={[
            { to: "?tab=sections", label: "کتابخانهٔ سکشن‌ها", current: !layoutView },
            { to: "?tab=sections&sectionView=layout", label: "چینش صفحهٔ اصلی", current: layoutView },
          ]}/>
          <div hidden={layoutView}><HomeSectionsPage key={endpoint} vitrineEndpoint={endpoint} vitrineTheme={site.theme} initialAction={initialSectionAction}/></div>
          <div hidden={!layoutView} className="vitrine-layout-content"><HomeLayoutPage key={endpoint} vitrineEndpoint={endpoint} embedded/></div>
        </section>
      </>}
      {tab!=="sections"&&(!seller||site)&&<div className="work-editor-layout"><section className="work-editor-main">
        <Stack component="form" gap={2} onSubmit={save}>
          {error&&<Alert severity="error" action={<Button onClick={()=>void query.refetch()}>بازخوانی ویترین</Button>}>{error}</Alert>}
          {message&&<Alert severity="success">{message}</Alert>}
          {creating && <TaskSteps labels={["نوع و محدوده", "هویت و دامنه", "چینش و ظاهر", "بازبینی و انتشار"]} current={step}
            onStep={next => { if(next <= step){setError("");setStep(next);} }} busy={pending} />}
          <Stack component="fieldset" disabled={pending} gap={2} sx={{border:0,p:0,m:0,minWidth:0}}>
            {!seller&&(creating ? step===0 : tab==="identity")&&<section className="settings-form-group">

              <h3>مخاطب این ویترین چه کالاهایی می‌بیند؟</h3>
              <div className="settings-field-grid">
              {site ? <p>{draft.kind === "category" ? "ویترین دسته‌بندی" : "ویترین فروشگاه"}</p> :
              <div className="work-choice-options settings-full-width" role="group" aria-label="نوع ویترین">
                <button type="button" aria-pressed={draft.kind === "category"} onClick={() => setDraft(previous=>({...previous,kind:"category",name:"چریوا",store_id:"",category_ids:[],seller_ready:false}))}>
                  <strong>ویترین یک دسته</strong><small>کالاهای دسته‌ها و زیرمجموعه‌های انتخاب‌شده</small>
                </button>
                <button type="button" aria-pressed={draft.kind === "seller"} onClick={() => setDraft(previous=>({...previous,kind:"seller",name:"",store_id:"",category_ids:[],seller_ready:false}))}>
                  <strong>ویترین یک فروشگاه</strong><small>عرضه‌های فروشندهٔ انتخاب‌شده</small>
                </button>
              </div>}

              {draft.kind==="category"
                ? <ChoiceList label="دسته‌ها و زیرمجموعه‌هایشان" all={query.data.categories} selected={draft.category_ids} change={value=>change("category_ids",value)} />
                : <TextField select required label="فروشگاه" disabled={!!site} value={draft.store_id} onChange={e=>change("store_id",e.target.value)}>
                    {query.data.stores?.map(row=><MenuItem key={row.id} value={row.id}>{row.name}</MenuItem>)}
                  </TextField>}
              </div>
            </section>}
            {(creating ? step===1 : tab==="identity")&&<>
            <section className="settings-form-group">
            <h3>نام و ظاهر</h3>
            <div className="settings-field-grid">
            <TextField required label="نام نمایشی سایت" value={draft.name} disabled={draft.kind==="category"}
              onChange={event=>change("name",event.target.value)} slotProps={{htmlInput:{maxLength:100}}} />
            <TextField select label="تم" value={draft.theme} onChange={event=>{change("theme",event.target.value as Theme);setSectionStart(undefined);}}>
              {Object.entries(labels).map(([id,label])=><MenuItem key={id} value={id}>{label}</MenuItem>)}
            </TextField>
            </div>
            <div className="settings-field-grid">
              {([["primary","رنگ اصلی"],["secondary","رنگ مکمل"],["background","رنگ زمینه"]] as const).map(([key,label])=>
                <TextField key={key} fullWidth dir="ltr" label={label} value={draft.palette[key]??""}
                  placeholder={palettes[draft.theme][key]} helperText="خالی بماند، رنگ پیش‌فرض تم استفاده می‌شود."
                  slotProps={{htmlInput:{pattern:"#[0-9a-fA-F]{6}",maxLength:7}}}
                  onChange={event=>change("palette",{...draft.palette,[key]:event.target.value||undefined})} />)}
            </div>
            </section>
            {!seller&&<details className="settings-form-group" open={creating || undefined}>
              <summary>آدرس ویترین و دامنهٔ مستقل</summary>
              <div className="settings-field-grid">
              <TextField required dir="ltr" label="زیردامنه" value={draft.subdomain} onChange={event=>change("subdomain",event.target.value)}
                helperText={(draft.subdomain||"gold")+"."+(query.data.base_domain||"cherriva.ir")} />
              <TextField dir="ltr" label="دامنهٔ مستقل اختیاری" value={draft.custom_host} onChange={event=>setDraft(previous=>({...previous,custom_host:event.target.value,custom_primary:false}))}
                helperText="نمونه cherrivagold.ir، بدون https و مسیر" />
              {!!draft.custom_host&&<FormControlLabel className="settings-full-width" label="دامنهٔ مستقل آدرس اصلی ویترین باشد"
                control={<Checkbox checked={draft.custom_primary} disabled={!custom?.verified||custom.host!==draft.custom_host} onChange={(_,checked)=>change("custom_primary",checked)} />} />}
              </div>
            </details>}
            </>}

            {creating && step === 2 && <section className="settings-form-group">
              <h3>چینش و ظاهر صفحهٔ اصلی</h3>
              <p>نقطهٔ شروع را انتخاب کنید. پس از ذخیره، همان فرم در «سکشن‌ها و چینش» باز می‌شود.</p>
              <div className="work-choice-options" role="group" aria-label="چینش اولیه">
                {draft.theme !== "cherriva" && <button type="button" aria-pressed={sectionStart === "presets"}
                  onClick={() => setSectionStart(sectionStart === "presets" ? undefined : "presets")}>
                  <strong>بنرهای نمونهٔ تم {labels[draft.theme]}</strong><small>بنر اصلی و بنر دوتایی برای بازبینی</small>
                </button>}
                <button type="button" aria-pressed={sectionStart === "copy"}
                  onClick={() => setSectionStart(sectionStart === "copy" ? undefined : "copy")}>
                  <strong>کپی یک سکشن از چریوا</strong><small>نسخهٔ مستقل برای این ویترین</small>
                </button>
              </div>
            </section>}
            {!seller&&(creating ? step===3 : tab==="purchase")&&<>
              <details className="settings-form-group" open>
              <summary>تنظیمات پیشرفتهٔ ارسال و پرداخت</summary>
              <p>روش‌های مجاز را کنار هم انتخاب کنید. اگر فهرستی خالی باشد، تنظیم عمومی چریوا برای همان بخش اعمال می‌شود.</p>
              <div className="settings-field-grid">
              <ChoiceList label="روش‌های ارسال قابل استفاده" all={query.data.shipping} selected={draft.shipping_method_ids} change={value=>change("shipping_method_ids",value)} help="خالی بگذارید تا روش‌های مجاز فعلی اعمال شوند." />
              <ChoiceList label="روش‌های پرداخت چریوا" all={query.data.payments} selected={draft.payment_method_ids} change={value=>change("payment_method_ids",value)} help="خالی بگذارید تا روش‌های مجاز فعلی اعمال شوند." />
              </div>
              </details>
            </>}
            {creating && step === 3 && <section className="settings-form-group work-vitrine-review">
              <h3>پیش از ذخیره مرور کنید</h3>
              <dl className="work-record-facts">
                <div><dt>نام ویترین</dt><dd>{draft.name || "—"}</dd></div>
                <div><dt>نشانی</dt><dd dir="ltr">{draft.custom_host || draft.subdomain+"."+query.data.base_domain}</dd></div>
                <div><dt>تم</dt><dd>{labels[draft.theme]}</dd></div>
                <div><dt>محدوده</dt><dd>{scope || "—"}</dd></div>
                <div><dt>شروع چینش</dt><dd>{sectionStart === "presets" ? "بنرهای نمونهٔ تم" : sectionStart === "copy" ? "کپی از سایت اصلی" : "کتابخانهٔ سکشن‌ها"}</dd></div>
                <div><dt>روش‌های ارسال</dt><dd>{draft.shipping_method_ids.length ? (query.data.shipping ?? []).filter(method=>draft.shipping_method_ids.includes(method.id)).map(method=>method.name).join("، ") : "روش‌های مجاز چریوا"}</dd></div>
                <div><dt>روش‌های پرداخت</dt><dd>{draft.payment_method_ids.length ? (query.data.payments ?? []).filter(method=>draft.payment_method_ids.includes(method.id)).map(method=>method.name).join("، ") : "روش‌های مجاز چریوا"}</dd></div>
              </dl>
            </section>}
            {!seller&&(creating ? step===3 : tab==="publish")&&<>
              <section className="settings-form-group">
              <h3>انتشار و دسترسی</h3>
              <div className="settings-field-grid">
              {draft.kind==="seller"&&<FormControlLabel label="منوی ویترین برای کاربران مجاز این فروشگاه فعال باشد"
                control={<Checkbox checked={draft.seller_ready} onChange={(_,checked)=>change("seller_ready",checked)} />} />}
              <FormControlLabel label="ویترین منتشر باشد"
                control={<Checkbox checked={draft.published} onChange={(_,checked)=>change("published",checked)} />} />
              </div>
              </section>
            </>}
          </Stack>
          <Stack direction="row" gap={1} alignItems="center" flexWrap="wrap">
            <Button type="submit" variant="contained" disabled={pending||(!seller&&!query.data.base_domain)}>{creating&&step<3?"مرحلهٔ بعد":"ذخیرهٔ ویترین"}</Button>
            {creating&&step>0&&<Button onClick={()=>{setError("");setStep(step-1);}}>بازگشت</Button>}
          </Stack>
        </Stack>
        {site&&(tab==="identity"||tab==="publish")&&<Stack mt={2} gap={2}>
          {tab==="identity"&&<section className="settings-form-group">
          <h3>لوگوی ویترین</h3>
          <Stack direction="row" alignItems="center" gap={1}>
            <Media endpoint={endpoint} token={token} id={site.logo_url?.split("/").pop()} alt="لوگوی ویترین" compact />
            <Button component="label" variant="outlined" disabled={pending}>بارگذاری لوگوی ویترین
              <input type="file" accept="image/png,image/jpeg,image/webp" hidden tabIndex={-1} onChange={event=>{
                const file=event.target.files?.[0];event.target.value="";
                if(!file)return;
                void perform(async()=>{
                  await uploadVitrineAsset(endpoint+"/logo",token,file,site.version);
                  const fresh=await query.refetch();
                  setDraft(formFor(fresh.data?.items.find(row=>row.id===site.id)));
                  setMessage("لوگوی ویترین ذخیره شد.");
                });
              }} />
            </Button>
          </Stack>
          </section>}
          {!seller&&tab==="publish"&&<section className="settings-form-group">
          <h3>وضعیت اتصال دامنه</h3>
          <Stack gap={1}>
          {site.domains.map(row=><Stack key={row.host} direction="row" alignItems="center" gap={1} flexWrap="wrap">
            <b dir="ltr">{row.host}</b>
            <Chip size="small" label={row.verified?(row.custom?"مالکیت DNS تأییدشده":"زیردامنهٔ چریوا"):"در انتظار تأیید DNS"} />
            {row.verified&&<Button size="small" disabled={httpsStatus[site.id+"/"+row.host]==="checking"}
              onClick={()=>void checkHTTPS(site.id,row.host)}>بررسی HTTPS</Button>}
            {httpsStatus[site.id+"/"+row.host]==="ready"&&<Chip size="small" color="success" label="HTTPS تأیید شد" />}
            {httpsStatus[site.id+"/"+row.host]==="failed"&&<Chip size="small" color="warning" label="اتصال امن به این ویترین تأیید نشد" />}
          </Stack>)}
          {custom&&!custom.verified&&<Alert severity="info" action={<Button disabled={pending} onClick={()=>void perform(async()=>{
            await apiRequest(endpoint+"/verify-domain",token,{version:site.version});
            const fresh=await query.refetch();
            setDraft(formFor(fresh.data?.items.find(row=>row.id===site.id)));
            setMessage("مالکیت دامنه تأیید شد.");
          })}>بررسی DNS</Button>}>
            رکورد TXT با نام <bdi>{"_cherriva-vitrine."+custom.host}</bdi> و مقدار <bdi>{custom.challenge}</bdi> بسازید.
            اتصال دامنه و HTTPS را در لیارا کامل کنید.
          </Alert>}
          </Stack>
          </section>}
        </Stack>}

      </section>
      <aside className="work-editor-preview" aria-label="پیش‌نمایش ویترین">
        <h2>پیش‌نمایش ویترین</h2>
        <div className="work-vitrine-sample panel-color-preview" style={{ backgroundColor: palette.background, color: palette.secondary }}>
          <WebAssetOutlined/>
          <strong>{draft.name || "نام ویترین"}</strong>
          <small>تم {labels[draft.theme]}</small>
          <span aria-label="رنگ اصلی تم" style={{ backgroundColor: palette.primary }}/>
        </div>
        <dl>
          <div><dt>محدوده</dt><dd>{scope || "انتخاب نشده"}</dd></div>
          <div><dt>نشانی</dt><dd><bdi>{site?.canonical_host || (draft.subdomain && query.data.base_domain ? draft.subdomain + "." + query.data.base_domain : "تعیین نشده")}</bdi></dd></div>
          <div><dt>وضعیت</dt><dd>{site?.published ? "منتشرشده" : draft.published ? "آمادهٔ انتشار پس از ذخیره" : "پیش‌نویس"}</dd></div>
          {tab === "purchase" && <>
            <div><dt>ارسال</dt><dd>{draft.shipping_method_ids.length ? draft.shipping_method_ids.length.toLocaleString("fa-IR") + " روش انتخاب‌شده" : "تنظیم عمومی چریوا"}</dd></div>
            <div><dt>پرداخت</dt><dd>{draft.payment_method_ids.length ? draft.payment_method_ids.length.toLocaleString("fa-IR") + " روش انتخاب‌شده" : "تنظیم عمومی چریوا"}</dd></div>
          </>}
        </dl>
      </aside>
      </div>}
      </div>
    </Stack>}
    {preview&&site&&<VitrinePreviewDialog site={site} endpoint={endpoint} token={token} onClose={()=>setPreview(false)} />}
  </>;
}
