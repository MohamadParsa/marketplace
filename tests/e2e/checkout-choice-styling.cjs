/* Browser fixtures only. No account data, order or payment writes. */
async page => {
  const context = await page.context().browser().newContext();
  await context.addInitScript(() => sessionStorage.setItem("cherriva:customer-token", "fixture-customer"));
  const shop = await context.newPage();
  shop.setDefaultTimeout(9000);
  const errors = [];
  shop.on("pageerror", e => errors.push(e.message));
  const address = { id:"address", version:1, detail_version:2, title:"خانه", recipient:"خریدار آزمون",
    recipient_self:true, phone:"09000000031", province:"تهران", city:"تهران", province_id:"province", city_id:"city",
    street:"نشانی ساختگی", house_number:"۱", postal_code:"1111111111" };
  const item = { product_id:"product", variant_id:"variant", offer_id:"offer", store_id:"store", store_name:"چریوا",
    name:"هدفون آزمون", quantity:1, unit_price_toman:"1000000", total_toman:"1000000", available:true, lead_days:1 };
  const second={...item,offer_id:"offer-second",store_id:"store2",store_name:"فروشگاه دوم",name:"کابل آزمون",quantity:2,unit_price_toman:"200000",total_toman:"400000"};
  const third={...item,offer_id:"offer-third",store_id:"store3",store_name:"فروشگاه سوم",name:"شارژر آزمون",unit_price_toman:"100000",total_toman:"100000"};
  const cart = { id:"cart", version:1, items:[item,second,third], item_count:4, subtotal_toman:"1500000", can_checkout:true };
  const method = { id:"courier", name:"پیک آزمون", fee_toman:"40000", collection_mode:"prepaid", delivery_mode:"slots", active:true };
  const date = "2026-12-20";
  const delivery = { capacity_day:date, dispatch_date:date, delivery_from:date, delivery_to:date,
    method_version:1, store_revision:1, slot:{window_id:"slot", start_at:date+"T09:00:00+03:30", end_at:date+"T12:00:00+03:30", capacity:5} };
  const post={...method,id:"post",name:"پست آزمون",delivery_mode:"range",fee_toman:"20000"};
  const choices = [{store_id:"store", store_name:"چریوا", methods:[{method, days:[{date,open:true,daily_remaining:5,slots:[{plan:delivery,remaining:5}]}]}]},
    ...[second,third].map(l=>({store_id:l.store_id,store_name:l.store_name,methods:[{method:post,days:[],range:delivery}]}))];
  const plans = ["۴ قسط دیجی‌پی","۶ قسط دیجی‌پی","وام دیجی‌پی"].map((name,i)=>({
    id:"plan-"+i, name, kind:"online-gateway", active:true, eligible:true, gateway_provider:"digipay",
    gateway_plan:["bnpl-4","bnpl-6","loan"][i], total_toman:i===2?"1730000":"1655000", sales_method:{id:i===2?"loan":"credit",name:i===2?"اقساطی":"اعتباری"},
  }));
  function priced(selected, fresh=false){
    const rate=selected?.gateway_plan==="loan"?1.1:selected?1.05:1;
    const lines=cart.items.map((l,i)=>({ ...l,unit_price_toman:String(Math.round(Number(l.unit_price_toman)*rate)+(i===0&&fresh?10000:0)),
      total_toman:String(Math.round(Number(l.total_toman)*rate)+(i===0&&fresh?10000:0)),
      ...(i===0?{direct_discount_toman:"20000",reference_unit_price_toman:"1020000",markup:{bps:selected?.gateway_plan==="loan"?1000:selected?500:0}}:{}) }));
    const subtotal=String(lines.reduce((sum,l)=>sum+Number(l.total_toman),0));
    const total=String(Number(subtotal)+80000);
    return {cart_id:cart.id,cart_version:cart.version,address,lines,subtotal_toman:subtotal,cash_subtotal_toman:cart.subtotal_toman,
      shipping_toman:"80000",total_toman:total,funding_toman:total,wallet_selected_toman:"0",direct_discount_toman:"20000",
      markup_toman:String(Number(subtotal)-Number(cart.subtotal_toman)),
      sales_direct_discount_toman:selected?.gateway_plan==="loan"?undefined:String(Math.round(20000*rate)),sales_method:selected?.sales_method,
      shipments:choices.map((row,i)=>({store_id:row.store_id,store_name:row.store_name,method_id:i===0?method.id:post.id,
        method_name:i===0?method.name:post.name,fee_toman:i===0?method.fee_toman:post.fee_toman,
        delivery_from:date,delivery_to:date,lead_days:1,delivery:i===0?delivery:undefined})),payment_method:selected??{id:""} };
  }
  let blockedWrites=0, purchaseRequests=[];
  const reviewRequests=[];
  await shop.route("**/storefront/**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    let data;
    if(path==="/storefront/commerce/config") data = {
      geography:[{id:"province",name:"تهران",active:true,cities:[{id:"city",name:"تهران",active:true}]}],
      business:{name:"چریوا"}, methods:plans, currency:"toman", reservation_minutes:30,
    };
    else if(path==="/storefront/commerce/purchase-access") data={allowed:true,message:""};
    else if(path==="/storefront/account/me") data={name:address.recipient,phone:address.phone};
    else if(path==="/storefront/account/wishlist") data={items:[],total:0};
    else if(path==="/storefront/account/addresses") data=[address];
    else if(path==="/storefront/cart") data=cart;
    else if(path==="/storefront/checkout") data={cart,addresses:[address],shipping:[method],methods:plans,wallet_balance_toman:"0",wallet_available_toman:"0"};
    else if(path==="/storefront/checkout/shipping-options") data=choices;
    else if(path==="/storefront/checkout/preview") {
      const selected=plans.find(p=>p.id===request.postDataJSON().payment_method_id);
      data={quote:priced(selected),methods:plans};
    } else if(path==="/storefront/checkout/quotes" && request.method()==="POST") {
      const input=request.postDataJSON();
      reviewRequests.push(input);
      const selected=plans.find(p=>p.id===input.payment_method_id);
      data={...priced(selected,selected.id==="plan-1"),id:"quote-"+reviewRequests.length,status:"draft",terms_digest:"fixture",
        expires_at:new Date(Date.now()+300000).toISOString()};
    } else if(path==="/storefront/checkout/purchases" && request.method()==="POST"){
      purchaseRequests.push(request.postDataJSON());
      return route.fulfill({status:500,json:{code:"fixture_purchase_intercepted"}});
    } else if(request.method()!=="GET") {
      blockedWrites++;
      return route.fulfill({status:403,json:{}});
    }
    return data===undefined ? route.continue() : route.fulfill({json:data});
  });
  const assert = (value, label) => {if(!value) throw Error(label);};
  const bounds = node => node.evaluate(el => {
    const outer=el.getBoundingClientRect();
    return [...el.querySelectorAll(".buy-digipay-plans .buy-select-card")].every(child=>{
      const inner=child.getBoundingClientRect();
      return inner.top>=outer.top && inner.bottom<=outer.bottom && inner.left>=outer.left && inner.right<=outer.right;
    });
  });
  try {
    await shop.setViewportSize({width:1440,height:950});
    await shop.goto("http://localhost:5197/checkout");
    const steps=shop.getByRole("navigation",{name:"مراحل تکمیل خرید"});
    const current=steps.locator("[aria-current=step]");
    const labels=await steps.locator("li > span:last-child").allTextContents();
    assert(labels.join("|")==="آدرس و ارسال|پرداخت و ثبت سفارش","exact two step labels");
    assert((await current.innerText()).includes("آدرس و ارسال"),"starts on address and shipping");
    const addressCard=shop.locator(".buy-address-card .buy-select-card").first();
    await addressCard.click({timeout:8000}).catch(async cause => {
      const state=await shop.locator("main").textContent({timeout:1500}).catch(()=>"");
      throw Error("address fixture did not render: "+errors.join(" / ")+" "+(state??"").slice(0,350), {cause});
    });
    const firstShipmentImage=shop.locator(".buy-shipment-thumbnail").first();
    await firstShipmentImage.waitFor();
    const framed=expected=>firstShipmentImage.evaluate((e,size)=>{
      const rect=e.getBoundingClientRect(), card=e.closest(".buy-shipment-product");
      if(!card?.querySelector("small")?.textContent?.trim()) return false;
      const style=getComputedStyle(card);
      return rect.width===size && rect.height===size && style.borderTopWidth==="1px" && parseFloat(style.borderRadius)>0;
    },expected);
    assert(await framed(56),"larger framed shipment thumbnail on desktop");
    await shop.setViewportSize({width:320,height:850});
    assert(await framed(50) && await shop.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),"framed shipment thumbnail fits narrow mobile");
    await shop.setViewportSize({width:1440,height:950});
    await shop.locator(".buy-method-choice").first().click();
    const shipping=shop.locator(".buy-method-card.selected");
    assert(await shipping.locator(".buy-method-selected-label").innerText()==="انتخاب‌شده","shipping selection text");
    assert(await shipping.locator(".buy-method-title").evaluate(e=>getComputedStyle(e).backgroundImage.startsWith("linear-gradient")),"colored shipping header");
    await shipping.locator(".buy-delivery-days button").first().click();
    await shipping.locator(".buy-delivery-hours button").first().click();
    for(const group of (await shop.locator(".buy-shipping-group").all()).slice(1)) await group.locator(".buy-method-choice").first().click();
    await shop.getByRole("button",{name:"تأیید آدرس و ارسال؛ ادامه به پرداخت"}).click();
    await shop.getByRole("heading",{name:"پرداخت و ثبت سفارش",exact:true,level:2}).waitFor();
    assert((await current.innerText()).includes("پرداخت") && !(await shop.locator(".buy-delivery-confirmed").count()),"payment step has no confirmed address/shipping");
    const gateway=shop.locator(".buy-digipay-method");
    await gateway.locator(".buy-choice-trigger").click();
    assert(await gateway.locator(".buy-digipay-plans .buy-select-card").count()===3 && await bounds(gateway),"desktop plan containment");
    const plan=gateway.getByRole("button",{name:"۶ قسط دیجی‌پی",exact:true});
    await plan.click();
    await shop.waitForFunction(()=>document.querySelector(".buy-digipay-plans [aria-pressed=true]"));
    assert(await plan.getAttribute("aria-pressed")==="true","real selected plan state");
    assert(await plan.locator(".buy-select-badge").innerText()==="انتخاب‌شده" && !(await plan.locator(".buy-select-badge svg").count()),"selected label only");
    assert(await shop.locator(".buy-checkout-summary > h2").evaluate(e=>getComputedStyle(e).backgroundImage.startsWith("linear-gradient")),"summary header");
    await shop.setViewportSize({width:390,height:860});
    assert(await bounds(gateway) && await shop.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),"mobile plan containment");
    const summary=shop.locator(".buy-checkout-summary");
    const badge=summary.locator(".buy-sale-badge");
    const amount=n=>Number(n).toLocaleString("fa-IR");
    const row=name=>summary.locator(".buy-total").filter({has:shop.getByText(name,{exact:true})});
    assert(await badge.innerText()==="اعتباری","credit badge");
    const creditColor=await badge.evaluate(e=>getComputedStyle(e).backgroundColor);
    assert(await summary.locator(".buy-order-item").count()===3,"three individual line cards");
    assert(await summary.locator(".buy-order-thumbnail").first().evaluate(e=>e.getBoundingClientRect().width>=50),"larger thumbnail");
    assert(await summary.locator(".buy-order-item").first().evaluate(e=>getComputedStyle(e).borderTopWidth==="1px"),"subtle card border");
    assert((await summary.locator(".buy-order-item").nth(1).innerText()).includes(amount(210000)) &&
      (await summary.locator(".buy-order-item").nth(1).innerText()).includes(amount(420000)),"credit unit and line total");
    assert((await row("جمع کالاها").innerText()).includes(amount(1575000)),"credit subtotal includes markup");
    assert((await row("سود شما از خرید").innerText()).includes(amount(21000)),"credit savings follow markup");
    assert((await row("مبلغ قابل پرداخت").innerText()).includes(amount(1655000)),"credit amount due");
    assert(!/مارکاپ|مبلغ نهایی/.test(await summary.innerText()),"no separate markup or old label");
    const shippingRows=summary.locator(".buy-summary-shipping-method");
    assert(await shippingRows.count()===2 && (await shippingRows.filter({hasText:"پست آزمون"}).innerText()).includes("× ۲") &&
      (await shippingRows.filter({hasText:"پست آزمون"}).innerText()).includes(amount(40000)), "shipping groups repeated method");
    assert((await shippingRows.filter({hasText:"پیک آزمون"}).innerText()).includes(amount(40000)) &&
      (await row("جمع ارسال").innerText()).includes(amount(80000)),"shipping breakdown and total");
    const submit=summary.getByRole("button",{name:"ثبت سفارش و ادامه پرداخت",exact:true});
    await submit.click();
    await summary.getByRole("status").filter({hasText:"به‌روز شد"}).waitFor();
    assert(purchaseRequests.length===0 && (await current.innerText()).includes("پرداخت") && await gateway.isVisible(),"changed terms stay on payment without purchase");
    assert((await row("مبلغ قابل پرداخت").innerText()).includes(amount(1665000)),"new amount shown before ordering");
    assert(reviewRequests[0].payment_method_id==="plan-1" && reviewRequests[0].shipping_selections.store.window_id==="slot","quote carries payment and delivery");
    await submit.click();
    await shop.getByRole("alert").waitFor();
    assert(purchaseRequests.length===1 && purchaseRequests[0].accepted_total_toman==="1665000","explicit consent uses displayed fresh amount");
    await gateway.getByRole("button",{name:"وام دیجی‌پی",exact:true}).click();
    await badge.filter({hasText:"اقساطی"}).waitFor();
    assert(await badge.evaluate(e=>getComputedStyle(e).backgroundColor)!==creditColor,"installment badge uses different color");
    assert((await row("جمع کالاها").innerText()).includes(amount(1650000)) && (await row("سود شما از خرید").innerText()).includes(amount(22000)),"installment subtotal and savings");
    for (const width of [320,390,1440]) {
      await shop.setViewportSize({width,height:860});
      assert(await shop.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),"no checkout overflow at "+width);
      assert(await steps.locator("li").evaluateAll(items=>items.length===2&&items.every(i=>i.clientWidth>=i.scrollWidth)),"step labels fit at "+width);
    }
    await submit.click();
    await shop.getByRole("alert").waitFor();
    assert(reviewRequests.length===2 && purchaseRequests.length===2 && purchaseRequests[1].accepted_total_toman==="1730000","unchanged terms submit on first click");
    assert(blockedWrites===0 && errors.length===0,"no unexpected writes or runtime errors");
    return {steps:2, framedShipmentImages:true, groupShipping:true, distinctSaleBadges:true, updatedUnitLineAndTotals:true, changedTermsReconfirmed:true, viewports:[320,390,1440], simulatedPurchases:purchaseRequests.length,noActualWrites:true};
  } catch (cause) {
    const state=await shop.locator("main").textContent({timeout:1500}).catch(()=>"");
    throw Error((cause instanceof Error ? cause.message : String(cause))+" | "+errors.join(" / ")+" | "+(state??"").slice(0,480),{cause});
  } finally { await context.close(); }
}
