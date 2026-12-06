/* Run with playwright-cli run-code on a loopback review storefront with a published slideshow. */
async page => {
  const origin = "http://localhost:5197";
  const home = await (await page.request.get(origin + "/storefront/home")).json();
  const show = home.managed_sections.find(section => section.kind === "slideshow");
  if (!show || show.banners.length < 3) throw Error("Publish at least three review slides first");

  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  const section = page.getByRole("region", { name: show.title, exact: true });
  const picture = section.locator(".lh-slideshow-link img");
  const incoming = section.locator(".lh-slideshow-link picture");
  const dots = section.locator(".lh-slideshow-dot");
  async function expectSlide(index, device) {
    const slide = show.banners[index];
    await page.waitForFunction(({ alt, image }) => Array.from(document.querySelectorAll(".lh-slideshow img"))
      .some(element => element.alt === alt && element.currentSrc.endsWith(image) && element.naturalWidth > 0),
    { alt: slide.alt, image: slide[device + "_url"] });
    if (await section.locator(".lh-slideshow-link").getAttribute("href") !== slide.link) throw Error("wrong destination");
    if (!await picture.isVisible()) throw Error("slide image not visible");
    if (await dots.nth(index).getAttribute("aria-current") !== "true") throw Error("wrong active dot");
  }

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.clock.install();
  await page.goto(origin);
  await section.scrollIntoViewIfNeeded();
  await expectSlide(0, "desktop");
  if (await dots.count() !== show.banners.length || await section.getByRole("button").count() !== show.banners.length) throw Error("only slide dots should remain");
  const activeSize = await dots.first().evaluate(dot => parseFloat(getComputedStyle(dot, "::before").width));
  const inactiveSize = await dots.nth(1).evaluate(dot => parseFloat(getComputedStyle(dot, "::before").width));
  if (activeSize <= inactiveSize) throw Error("active dot is not larger");
  const interval = show.interval_seconds * 1000;
  await page.clock.fastForward(interval + 300);
  await expectSlide(1, "desktop");
  await section.locator('[data-motion="slide"]').waitFor();
  if (await incoming.evaluate(e => getComputedStyle(e).animationName) !== "lh-slide-in") throw Error("automatic advance did not slide in");
  if (await section.locator(".lh-slideshow-previous").evaluate(e => getComputedStyle(e).animationName) !== "lh-slide-out") throw Error("the old image did not slide out");
  await page.clock.runFor(interval / 2);
  await dots.nth(1).click(); // Choosing the active slide gives it a full new interval.
  await page.clock.runFor(interval / 2 + 200);
  await expectSlide(1, "desktop");
  const last = show.banners.length - 1;
  await dots.last().click();
  await expectSlide(last, "desktop");
  if (await incoming.evaluate(e => getComputedStyle(e).animationName) !== "none") throw Error("manual jump should remain immediate");
  await page.clock.fastForward(interval + 300); // Cursor stays over the selected dot.
  await expectSlide(0, "desktop");

  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setViewportSize({ width: 390, height: 860 });
  await page.reload();
  await section.scrollIntoViewIfNeeded();
  await expectSlide(0, "mobile");
  await page.clock.fastForward(interval + 300);
  await expectSlide(1, "mobile");
  if (await incoming.evaluate(e => getComputedStyle(e).animationName) !== "none") throw Error("reduce-motion preference should suppress the animation");
  await dots.last().focus();
  await page.keyboard.press("Enter");
  await expectSlide(last, "mobile");
  await page.clock.fastForward(interval + 300); // Keyboard focus must not stop cycling.
  await expectSlide(0, "mobile");
  if (!await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)) throw Error("mobile overflow");
  if (errors.length) throw Error(errors.join("\n"));
  return { slides: show.banners.length, timer: true, navigation: true, continuesAfterSelection: true, wraps: true, automaticSlideAnimation: true, responsiveMedia: true, reducedMotionStillCycles: true, keyboard: true };
}
