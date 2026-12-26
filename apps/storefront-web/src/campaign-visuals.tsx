import { useEffect, useId, useRef, useState, type CSSProperties } from "react";
import "./campaign-visuals.css";

const campaignStyles = {
  audio: {
    title: "صدای مسیر، صدای تو",
    image: "/images/campaign/headphones-cutout.png",
    width: 351,
    height: 450,
    action: "مشاهدهٔ شنیدنی‌ها",
  },
  watch: {
    title: "زمان به سبک تو",
    image: "/images/campaign/watch-cutout.png",
    width: 254,
    height: 448,
    action: "مشاهدهٔ ساعت‌های هوشمند",
  },
} as const;

export function CampaignBanners({ audio, watch }: { audio?: string; watch?: string }) {
  const links = { audio, watch };
  const id = useId();
  const section = useRef<HTMLElement>(null);
  const [entered, setEntered] = useState(false);
  useEffect(() => {
    if (!section.current || entered || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) {
        setEntered(true);
        observer.disconnect();
      }
    }, { threshold: .22 });
    observer.observe(section.current);
    return () => observer.disconnect();
  }, [audio, watch, entered]);
  if (!audio && !watch) return null;
  return <section ref={section} className="lh-campaign-examples" data-entered={entered} aria-labelledby={id}>
    <h2 id={id}>منتخب چریوا</h2>
    <div className="lh-campaign-grid">
      {(["audio", "watch"] as const).map(kind => {
        const link = links[kind];
        if (!link) return null;
        const { title, image, width, height, action } = campaignStyles[kind];
        return <a className="lh-campaign-banner" href={link + "?in_stock=1"} data-campaign={kind} key={kind}>
          <div className="lh-campaign-copy">
            <h3>{title}</h3>
            <span>{action} <span aria-hidden="true">‹</span></span>
          </div>
          <div className="lh-campaign-art" aria-hidden="true">
            <img src={image} alt="" width={width} height={height} loading="lazy" decoding="async" />
          </div>
        </a>;
      })}
    </div>
  </section>;
}

export function LocalGoldStudy() {
  const [open, setOpen] = useState(false);
  const [angle, setAngle] = useState(0);
  const id = useId();
  return <section className="plp-gold-study" aria-label="نمونهٔ نمایش سه‌بعدی شمش طلا">
    <div>
      <h2>نمای سه‌بعدی شمش طلا</h2>
      <p>مدل نمایشی برای بررسی حرکت و زاویهٔ دید.</p>
      <button className="lh-primary" type="button" onClick={() => setOpen(value => !value)}
        aria-expanded={open} aria-controls={id}>{open ? "بستن نمای سه‌بعدی" : "باز کردن نمای سه‌بعدی"}</button>
    </div>
    <div id={id} hidden={!open}>
      {open && <>
        <div className="gold-study-stage" aria-hidden="true">
          <div className="gold-study-model" style={{ "--gold-study-angle": angle + "deg" } as CSSProperties}>
            <span className="gold-study-face"><bdi>CHERRIVA</bdi><b>◆</b><bdi>GOLD STUDY</bdi></span>
            <span className="gold-study-back" />
            <span className="gold-study-side" />
            <span className="gold-study-side gold-study-side-end" />
            <span className="gold-study-cap" />
            <span className="gold-study-cap gold-study-cap-end" />
          </div>
        </div>
        <label className="gold-study-control">زاویهٔ چرخش
          <input type="range" min={-70} max={70} value={angle} onChange={event => setAngle(Number(event.target.value))} />
        </label>
      </>}
    </div>
  </section>;
}
