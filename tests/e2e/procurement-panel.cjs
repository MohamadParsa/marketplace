/* Panel UI only. All writes are browser fixtures. */
async page => {
 const ctx=await page.context().browser().newContext();
 const origin="http://localhost:8098";
 const expires_at=new Date(Date.now()+3600000).toISOString();
 const session={token:"fixture-procurement",expires_at,user:{ID:"fixture-admin",Name:"مدیر آزمون",Role:"super-admin",Surface:"backoffice"}};
 await ctx.addInitScript(saved=>sessionStorage.setItem("cherriva.staff-session.v1",JSON.stringify(saved)),{token:session.token,expires_at,surface:"backoffice"});
 const shop=await ctx.newPage(), requests=[], faults=[];
 shop.setDefaultTimeout(7500);
 shop.on("pageerror",e=>faults.push(e.message));
 const assert=(ok,label)=>{if(!ok)throw Error(label);};
 let actual=[];
 const storeA={id:"store-a",name:"فروشگاه اصلی"},storeB={id:"store-b",name:"فروشگاه جایگزین"};
 const item={item_id:"shipment:0",offer_id:"offer",variant_id:"variant",name:"محصول آزمون",store_id:storeA.id,quantity:2,offer_version:4,purchase_cost_rial:8000000};
 await shop.route(origin+"/backoffice/**",async route=>{
  const r=route.request(), url=new URL(r.url()),p=url.pathname;
  if(p==="/backoffice/auth/session")return route.fulfill({json:session});
  if(p==="/backoffice/account/profile")return route.fulfill({json:{name:"مدیر آزمون",password_available:true}});
  if(p==="/backoffice/workspace")return route.fulfill({json:{products:[],orders:[],stores:[],categories:[],notifications:[],ledger:[],transfers:[],cases:[]}});
  if(p==="/backoffice/procurement/missing"){
   requests.push(url.searchParams.toString());
   return route.fulfill({json:{items:[{offer_id:"missing",product_id:"product",product:"عرضه آزمون فاقد قیمت",variant_id:"variant",store:storeA.name,category:"دیجیتال",active:true}],
     stores:[storeA,storeB],categories:[{id:"digital",name:"دیجیتال"}],total:1,active_missing:1,required:false,policy_version:0,can_change_policy:true}});
  }
  if(p==="/backoffice/order-workspace/purchase")return route.fulfill({json:{legacy:false,permissions:{"procurement.read":true},purchase:{id:"purchase",number:"42",order_status:"placed",payment_status:"unpaid",order_ids:[],quote:{address:{},lines:[],shipments:[],total_toman:"1000000",payment_method:{id:"local",kind:"local",name:"آزمون"}},events:[],deposits:[],payment_attempts:[]}}});
  if(p==="/backoffice/order-workspace/purchase/procurement"){
   if(r.method()==="POST"){
    const input=r.postDataJSON();
    assert(input.item_id===item.item_id&&input.supplier_store_id===storeB.id&&input.unit_cost_toman==="870000"&&r.headers()["idempotency-key"],"actual cost payload");
    actual=[{id:"actual",quantity:input.quantity,unit_cost_rial:8700000,supplier_store_id:storeB.id,reason:input.reason,actor:"fixture-admin",at:new Date().toISOString()}];
    return route.fulfill({json:actual[0]});
   }
   return route.fulfill({json:{purchase_id:"purchase",lines:[{...item,actual}],stores:[storeA,storeB],can_write:true}});
  }
  return route.fulfill({status:404,json:{}});
 });
 try{
  await shop.goto(origin+"/procurement-missing");
  await shop.getByRole("link",{name:"عرضه آزمون فاقد قیمت",exact:true}).waitFor();
  assert(await shop.getByRole("button",{name:"فعال‌کردن الزام برای سفارش جدید",exact:true}).isDisabled(),"activation disabled with missing active data");
  await shop.getByRole("button",{name:"جست‌وجو و فیلتر",exact:true}).click();
  const category=shop.getByRole("combobox",{name:"دسته و زیرمجموعه‌ها",exact:true});
  await category.fill("دیجیتال");
  await shop.getByRole("option",{name:"دیجیتال",exact:true}).click();
  const filtered=shop.waitForRequest(r=>new URL(r.url()).searchParams.get("category_id")==="digital");
  await shop.getByRole("button",{name:"جست‌وجو",exact:true}).click();
  await filtered;
  await shop.goto(origin+"/orders/purchase?tab=procurement");
  await shop.getByText("محصول آزمون",{exact:true}).waitFor();
  const panel=shop.locator(".panel").filter({has:shop.getByText("محصول آزمون",{exact:true})});
  const old=Number(800000).toLocaleString("fa-IR");
  assert((await panel.textContent()).includes(old),"immutable original cost rendered");
  await panel.getByRole("button",{name:"ثبت بهای واقعی تأمین",exact:true}).click();
  await panel.getByLabel("بهای واقعی هر واحد (تومان)",{exact:false}).fill("870000");
  await panel.getByLabel("دلیل",{exact:false}).fill("آزمون تأمین جایگزین");
  await panel.getByLabel("فروشگاه تأمین‌کنندهٔ واقعی",{exact:false}).click();
  await shop.getByRole("option",{name:storeB.name,exact:true}).click();
  await panel.getByRole("button",{name:"ثبت",exact:true}).click();
  await panel.getByText(/سابقهٔ بهای واقعی تأمین/).click();
  await panel.getByText(/آزمون تأمین جایگزین/).waitFor();
  assert((await panel.textContent()).includes(old)&&actual.length===1&&!faults.length,"original retained and actual history separate");
  return {missingReport:true,rolloutGuard:true,originalSnapshot:true,separateActualHistory:true,fixtureOnly:true};
 } catch(cause){const panel=await shop.locator("main").textContent().catch(()=>"");throw Error(cause.message+" | "+faults.join(" / ")+" | "+(panel??"").slice(0,350),{cause});} finally{await ctx.close();}
}
