import { useId, useState, type CSSProperties } from "react";
import "./campaign-visuals.css";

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
