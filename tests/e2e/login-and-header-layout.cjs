/* Browser-only auth fixture. No OTP or credentials are sent to the server. */
async page => {
  const origin="http://localhost:5197";
  const ctx=await page.context().browser().newContext();
  const shop=await ctx.newPage();
  const errors=[];
  const log=[];
  shop.on("pageerror",error=>errors.push(error.message));
  const assert=(ok,label)=>{if(!ok)throw Error(label);};
  try {
    await shop.route("**/storefront/**", route=>{
      const r=route.request(), path=new URL(r.url()).pathname;
      switch(path){
        case "/storefront/cart":
          return route.fulfill({json:{id:"cart",version:1,items:[],item_count:0,subtotal_toman:"0"}});
        case "/storefront/account/me":
          return route.fulfill({json:{name:"کاربر آزمون",phone:"09000000031"}});
        case "/storefront/account/wishlist":
          return route.fulfill({json:{items:[],total:0}});
        case "/storefront/auth/request-otp":
          log.push("otp-fixture");
          return route.fulfill({json:{request_id:"otp",test_code:"123456"}});
        case "/storefront/auth/verify-otp":
          log.push("login-fixture");
          return route.fulfill({json:{token:"fixture-customer"}});
        case "/storefront/cart/merge":
          return route.fulfill({json:{id:"cart",version:1,items:[],item_count:0,subtotal_toman:"0"}});
        case "/storefront/auth/logout":
          log.push("logout-fixture");
          return route.fulfill({json:{}});
      }
      if(r.method()!=="GET") return route.fulfill({status:403,json:{}});
      return route.continue();
    });
    const main=shop.locator(".sf-login-page");
    const noSiteChrome=async()=>!await shop.locator(".lh-header,.lh-nav,.lh-topline,.lh-footer").count();
    await shop.goto(origin+"/login?return=%2F");
    await main.getByRole("heading",{name:"ورود به چریوا"}).waitFor();
    assert(await noSiteChrome(),"sign-in has no header, menus or footer");
    for(const width of [320,390,1440]){
      await shop.setViewportSize({width,height:820});
      assert(await shop.locator(".sf-login-shell .buy-auth").evaluate(e=>{
        const r=e.getBoundingClientRect();
        return r.left>=0 && r.right<=innerWidth && r.width<=411 && getComputedStyle(e).borderTopWidth==="4px";
      }),"responsive authentication card "+width);
    }
    await main.getByRole("button",{name:"رمز عبور را فراموش کرده‌ام",exact:true}).click();
    assert(await main.getByRole("heading",{name:"بازیابی رمز عبور",exact:true}).isVisible() && await noSiteChrome(),"recovery uses the same shell");
    await main.getByRole("button",{name:/بازگشت/}).click();
    await main.getByRole("textbox",{name:"موبایل یا ایمیل",exact:true}).fill("09000000031");
    await main.getByRole("button",{name:"ورود با OTP / ثبت‌نام",exact:true}).click();
    await main.getByRole("button",{name:"دریافت کد تأیید",exact:true}).click();
    await main.getByRole("textbox",{name:"کد تأیید",exact:true}).fill("123456");
    await main.getByRole("button",{name:"تأیید و ورود",exact:true}).click();
    const actions=shop.locator(".lh-header-actions");
    const profile=actions.locator(".lh-profile-menu summary");
    const menu=actions.getByRole("navigation",{name:"منوی حساب",exact:true});
    await actions.locator('.lh-profile-menu[data-authenticated="true"]').waitFor();
    const itemOrder=()=>actions.evaluate(el=>{
      const positions=Array.from(el.querySelectorAll(".header-action"))
        .sort((a,b)=>a.getBoundingClientRect().left-b.getBoundingClientRect().left)
        .map(e=>e.getAttribute("aria-label"));
      return positions.join("|");
    });
    const atLeftEdge=()=>actions.evaluate(el=>Math.abs(el.getBoundingClientRect().left-el.parentElement.getBoundingClientRect().left)<=2);
    for(const width of [320,390,1440,1920]){
      await shop.setViewportSize({width,height:820});
      assert(await atLeftEdge(),"signed-in action group stays at the left edge "+width);
      assert(await itemOrder()==="حساب کاربری|سبد خرید|علاقه‌مندی‌ها","signed-in left-to-right visual order "+width);
      assert(!await actions.getByRole("button",{name:/خروج/}).count(),"logout is hidden when profile menu is closed");
      await profile.click();
      assert(await menu.getByRole("button",{name:"خروج",exact:true}).isVisible(),"logout inside profile menu");
      const frame=await menu.evaluate(e=>{const r=e.getBoundingClientRect();return [r.left,r.right,innerWidth,getComputedStyle(e).width];}); assert(frame[0]>=0&&frame[1]<=frame[2],"profile menu remains in viewport "+width+" "+JSON.stringify(frame));
      await shop.keyboard.press("Escape");
    }
    await profile.click();
    await menu.getByRole("button",{name:"خروج",exact:true}).click();
    await actions.locator('.lh-profile-menu[data-authenticated="false"]').waitFor();
    for(const width of [320,390,1440,1920]){
      await shop.setViewportSize({width,height:820});
      assert(await atLeftEdge(),"guest action group stays at the left edge "+width);
      assert(await itemOrder()==="حساب کاربری|سبد خرید","guest left-to-right order without wishlist "+width);
    }
    assert(log.join("|")==="otp-fixture|login-fixture|logout-fixture" && !errors.length,"fixture-only auth and no runtime errors");
    return {simpleLogin:true,recovery:true,otpUsingFixture:true,profileCartWishlistOrder:true,headerGroupStaysAtLeftEdge:true,logoutInProfileMenu:true,viewports:[320,390,1440,1920]};
  } finally { await ctx.close(); }
}
