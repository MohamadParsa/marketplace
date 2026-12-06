/* Run with playwright-cli on the configured loopback review catalog. */
async page => {
  const origin="http://localhost:5197";
  const home=await (await page.request.get(origin+"/storefront/home")).json();
  const sections=home.managed_sections;
  const check=(condition,label)=>{if(!condition)throw Error(label);};
  check(sections?.length && sections.every(item=>!item.legacy_source), "published layout still relies on legacy sources");
  check(sections[0].kind==="slideshow","hero is not a section");
  const tiles=sections.find(x=>x.kind==="category-tiles");
  const special=sections.find(x=>x.kind==="special-offers");
  const found=sections.filter(x=>x.kind==="products").map(x=>x.title);
  check(tiles?.circles.length===6 && tiles.circles.every(x=>x.icon&&x.appearance.accent), "six configured icons and colors");
  check(special?.appearance.tone==="cherry" && special.rail.products.every(x=>x.regular_price>x.price),"discount source or style");
  check(found.includes("گزیدهٔ شنیدنی چریوا")&&found.includes("گوشی موبایل"),"both independent rails");
  await page.emulateMedia({reducedMotion:"reduce"});
  const featured=page.locator(".lh-rail-featured .lh-product").first();
  const plp=page.locator(".plp-grid .lh-product").first();
  async function checkPrice(card, discounted=false){
    check(await card.evaluate((element,discounted)=>{
      const rect=element.getBoundingClientRect();
      const footer=element.querySelector(".lh-product-price");
      const amount=footer?.querySelector(".lh-price strong");
      if(!amount)return false;
      const price=amount.getBoundingClientRect(), bottom=footer.getBoundingClientRect();
      const labelVisible=price.height>0 && price.bottom<=rect.bottom && price.top>=bottom.top &&
        price.left>=rect.left && price.right<=rect.right && bottom.bottom<=rect.bottom;
      const luminance=color=>{
        const rgb=color.match(/[0-9.]+/g).slice(0,3).map(v=>{
          const n=Number(v)/255;
          return n<=0.04045?n/12.92:((n+0.055)/1.055)**2.4;
        });
        return 0.2126*rgb[0]+0.7152*rgb[1]+0.0722*rgb[2];
      };
      const tint=luminance(getComputedStyle(footer).backgroundColor);
      const body=luminance(getComputedStyle(element).backgroundColor);
      const priceInk=luminance(getComputedStyle(amount).color);
      if(!labelVisible || tint>=body || body-tint>0.15 || (tint+0.05)/(priceInk+0.05)<4.5)return false;
      if(!discounted)return true;
      const before=footer.querySelector(".lh-before-price del")?.getBoundingClientRect();
      const percent=footer.querySelector(".lh-before-price b")?.getBoundingClientRect();
      return before && percent && Math.abs((before.top+before.bottom-percent.top-percent.bottom)/2)<3 &&
        (before.left>=percent.right || percent.left>=before.right) &&
        Math.max(before.left-percent.right,percent.left-before.right)<14 && before.bottom<price.top;
    },discounted),"price is clipped, low-contrast or discount is not adjacent");
  }
  for(const [width,height] of [[1440,1000],[390,920],[320,850]]){
    await page.setViewportSize({width,height});
    await page.goto(origin+"/");
    await featured.waitFor();
    check(await page.locator(".lh-category-tiles-list > li").count()===6,"rectangular tiles");
    check(await page.locator(".lh-all-categories,.lh-category-toggle").count()===0,"expand all categories remains");
    check(await page.locator("main > [data-home-section]").count()===sections.length,"non-managed home object");
    check(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),"home overflow");
    check(await featured.locator(".lh-card-features li").count()<=3,"card feature limit");
    await checkPrice(featured);
    const discount=page.locator(`[data-home-section="${special.id}"] .lh-product`).first();
    if(await discount.count())await checkPrice(discount,true);
    const homeBox=await featured.boundingBox();
    await page.goto(origin+"/category/headphone");
    await plp.waitFor();
    await checkPrice(plp);
    const listBox=await plp.boundingBox();
    check(Math.abs(homeBox.height-listBox.height)<1 && Math.abs(homeBox.width-listBox.width)<=2,
      "rail and PLP sizes diverge at "+width+" "+JSON.stringify([homeBox,listBox]));
  }
  await page.route("**/storefront/home", route=>route.fulfill({json:{...home,managed_sections:[]}}));
  await page.goto(origin+"/");
  await page.waitForFunction(()=>!document.querySelector(".sf-home-skeleton"));
  check((await page.locator("main > section, main > [data-home-section]").count())===0,"fixed content in empty configured home");
  await page.unroute("**/storefront/home");
  return { sections:sections.length, tiles:6, sameCardGeometry:true, emptyLayout:true };
}
