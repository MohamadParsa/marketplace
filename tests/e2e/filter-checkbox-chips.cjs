/* Uses the real loopback catalog. Guest cart is intercepted and never mutated. */
async page => {
  const ctx=await page.context().browser().newContext();
  await ctx.addInitScript(()=>localStorage.setItem("cherriva:guest-cart","fixture-guest"));
  page=await ctx.newPage();
  const checks=[],errors=[];
  const check=(id,ok)=>{
    checks.push({id,pass:!!ok});
    if(!ok) throw Error(id);
  };
  const wait=async (id,fn,arg)=>{
    try { await page.waitForFunction(fn,arg,{timeout:8500}); }
    catch (cause) { throw Error(id+" | "+page.url(),{cause}); }
  };
  page.on("pageerror",e=>errors.push(e.message));
  try {
    await page.route("**/storefront/cart",r=>r.fulfill({json:{items:[],version:1,item_count:0,subtotal_toman:"0"}}));
    await page.setViewportSize({width:1440,height:1000});
    await page.goto("http://localhost:5197/category/mobile");
    await page.locator(".plp-attribute").first().waitFor();
    const d=await(await page.request.get("http://localhost:5197/storefront/catalog?category=mobile")).json();
    const f=d.filters.find(f=>f.options.length>10);
    check("has-enough-real-options-to-scroll",!!f);
    const g=page.locator('[data-filter-id="'+f.id+'"]');
    const options=g.locator(".plp-attribute-options");
    const more=g.getByRole("button",{name:/موارد بیشتر/});
    check("attributes-use-checkboxes",await g.getByRole("checkbox").count()===5&&await g.getByRole("switch").count()===0);
    check("stock-keeps-switch",await page.getByRole("switch",{name:"فقط کالاهای موجود",exact:true}).count()===1);
    const first=g.getByRole("checkbox",{name:f.options[0],exact:true});
    await first.focus();
    await first.press("Space");
    await wait("first-option-in-url",id=>new URLSearchParams(location.search).getAll("attr."+id).length===1,f.id);
    check("keyboard-selects-checkbox",await first.isChecked());
    check("styled-primary-marker",await first.evaluate(e=>getComputedStyle(e.nextElementSibling).backgroundColor==="rgb(181, 31, 70)"));
    check("attribute-has-own-visible-frame",await g.evaluate(e=>{
      const style=getComputedStyle(e);
      return parseFloat(style.borderBlockStartWidth)>0&&style.borderBlockStartStyle==="solid"&&parseFloat(style.borderRadius)>0;
    }));
    check("selected-option-soft-background",await first.evaluate(e=>{
      const style=getComputedStyle(e.closest("label"));
      return style.backgroundColor==="rgb(246, 232, 240)"&&style.color==="rgb(113, 48, 76)"&&parseFloat(style.minHeight)<40;
    }));
    await more.click();
    check("expanded-options-are-compact-and-scrollable",await options.evaluate(e=>{
      const style=getComputedStyle(e);
      return e.clientHeight<=208&&e.scrollHeight>e.clientHeight&&style.overflowY==="auto"&&parseFloat(style.rowGap)<=3;
    }));
    check("can-scroll-options-within-box",await options.evaluate(e=>{e.scrollTop=100;return e.scrollTop>0;}));
    const sixth=f.options[5];
    const sixthOption=g.getByRole("checkbox",{name:sixth,exact:true});
    await sixthOption.focus();
    await sixthOption.press("Space");
    await wait("second-option-in-url",id=>new URLSearchParams(location.search).getAll("attr."+id).length===2,f.id);
    await g.getByRole("button",{name:"موارد کمتر",exact:true}).click();
    const chip=g.getByRole("button",{name:"حذف فیلتر "+f.name+": "+sixth,exact:true});
    check("hidden-sixth-selection-visible-chip",await chip.isVisible());
    check("chips-above-same-attribute-options",await g.evaluate(e=>!!(e.querySelector(".plp-filter-selected").compareDocumentPosition(e.querySelector(".plp-attribute-options"))&Node.DOCUMENT_POSITION_FOLLOWING)));
    await page.reload();
    await g.waitFor();
    check("refresh-preserves-two-values",new URL(page.url()).searchParams.getAll("attr."+f.id).length===2&&await g.locator(".plp-filter-selected button").count()===2);
    await chip.click();
    await wait("chip-removed-from-url",id=>new URLSearchParams(location.search).getAll("attr."+id).length===1,f.id);
    check("chip-removes-only-own-value",new URL(page.url()).searchParams.getAll("attr."+f.id)[0]===f.options[0]);
    await page.goBack();
    await g.waitFor();
    check("back-restores-value",new URL(page.url()).searchParams.getAll("attr."+f.id).includes(sixth));
    await page.evaluate(()=>scrollTo(0,0));
    await page.screenshot({path:"output/playwright/issue-80/filters-desktop.png",animations:"disabled"});
    await page.setViewportSize({width:390,height:844});
    await page.getByRole("button",{name:"فیلترها",exact:true}).click();
    const dialog=page.getByRole("dialog",{name:"فیلتر کالاها",exact:true});
    check("mobile-checkboxes-and-chips",await dialog.getByRole("checkbox").count()>0&&await chip.isVisible());
    await more.click();
    check("mobile-options-scrollable",await options.evaluate(e=>e.clientHeight<=208&&e.scrollHeight>e.clientHeight));
    check("mobile-no-page-overflow",await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
    await page.screenshot({path:"output/playwright/issue-80/filters-mobile.png",animations:"disabled"});
    await dialog.getByRole("button",{name:"پاک کردن",exact:true}).click();
    await wait("cleared-url",()=>!location.search);
    check("clear-removes-chips",await page.locator(".plp-filter-selected").count()===0);
    check("no-runtime-errors",!errors.length);
    return {checks,errors,actual_catalog_filters:true,no_private_writes:true};
  } finally { await ctx.close(); }
}
