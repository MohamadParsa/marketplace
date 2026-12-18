
import { useState, type ReactNode } from "react";
import HelpOutline from "@mui/icons-material/HelpOutline";
import { Button, Dialog, DialogActions, DialogContent, DialogTitle, IconButton, Tooltip, type DialogTitleProps } from "@mui/material";
import { useLocation } from "react-router-dom";
import { getGuide, type Guide } from "./guide-content";
import { useWorkspace } from "./workspace";

function GuidedSteps({ guide, seller, close }: { guide: Guide; seller: boolean; close: () => void }) {
  const [step, setStep] = useState(0);
  const [zoom, setZoom] = useState(false);
  const [title, detail, stepImage] = guide.steps[step];
  const image = stepImage ?? guide.image;
  const fallbackImage = stepImage ? undefined : guide.fallbackImage;
  const useFallback = (event: React.SyntheticEvent<HTMLImageElement>) => {
    if (!fallbackImage) return;
    const fallback = "/guides/assets/" + fallbackImage;
    if (!event.currentTarget.src.endsWith(fallback)) event.currentTarget.src = fallback;
  };
  const last = step === guide.steps.length - 1;
  const manual = seller ? "seller-guide" : "backoffice-guide";

  return <>
    <DialogTitle>راهنمای {guide.title}</DialogTitle>
    <DialogContent dividers>
      <nav className="guided-help-steps" aria-label="قدم‌های راهنما">
        {guide.steps.map(([name], index) => (
          <button key={name} type="button" aria-current={index === step ? "step" : undefined} onClick={() => setStep(index)}>
            <b>{(index + 1).toLocaleString("fa-IR")}</b>{name}
          </button>
        ))}
      </nav>
      <div className="guided-help-main">
        <section>
          <div aria-live="polite">
            <h2>{title}</h2>
            <p>{detail}</p>
          </div>
          <details className="guided-help-terms" open>
            <summary>معنی عبارت‌های این بخش</summary>
            <dl>{guide.terms.map(([term, meaning]) => (
              <div key={term}><dt>{term}</dt><dd>{meaning}</dd></div>
            ))}</dl>
          </details>
        </section>
        <figure>
          <button className="guided-help-image" type="button" onClick={() => setZoom(true)} aria-label="بزرگ کردن تصویر راهنما">
            <img src={"/guides/assets/" + image} onError={useFallback} alt={"تصویر نمونه برای " + guide.title} />
          </button>
          <figcaption>تصویر نمونه · برای بزرگ‌نمایی انتخاب کنید</figcaption>
        </figure>
      </div>
    </DialogContent>
    <DialogActions className="guided-help-actions">
      <Button href={"/guides/" + manual + ".html" + (guide.reference ? "#" + guide.reference : "")} target="_blank" rel="noopener">راهنمای کامل</Button>
      <div>
        {step > 0 && <Button onClick={() => setStep(step - 1)}>قدم قبل</Button>}
        <Button variant="contained" onClick={() => last ? close() : setStep(step + 1)}>{last ? "بازگشت به فرم" : "قدم بعد"}</Button>
      </div>
    </DialogActions>
    {zoom && <Dialog open fullWidth maxWidth="lg" onClose={() => setZoom(false)}>
      <DialogTitle>تصویر راهنمای {guide.title}</DialogTitle>
      <DialogContent><img className="guided-help-full-image" src={"/guides/assets/" + image} onError={useFallback} alt={"نمای بزرگ " + guide.title} /></DialogContent>
      <DialogActions><Button onClick={() => setZoom(false)}>بستن تصویر</Button></DialogActions>
    </Dialog>}
  </>;
}

export function PageGuide({ seller, label = "راهنمای این صفحه", section, icon = false }: {
  seller: boolean; label?: string; section?: string; icon?: boolean;
}) {
  const { pathname, search } = useLocation();
  const [open, setOpen] = useState(() => !icon && new URLSearchParams(search).get("help") === "1");
  const guide = getGuide(pathname, search, seller, section);
  return <>
    {icon ? <Tooltip title={label}>
      <IconButton type="button" onClick={() => setOpen(true)} aria-label={label}><HelpOutline /></IconButton>
    </Tooltip> : <button className="panel-utility" type="button" onClick={() => setOpen(true)} aria-label={label}>
      <HelpOutline fontSize="small" /><span>راهنما</span>
    </button>}
    {open && <Dialog open fullWidth maxWidth="md" onClose={() => setOpen(false)}>
      <GuidedSteps key={guide.title} guide={guide} seller={seller} close={() => setOpen(false)} />
    </Dialog>}
  </>;
}

export function SectionHelp({ section, label }: {section: string; label: string}) {
  const { surface } = useWorkspace();
  return <PageGuide label={label} section={section} seller={surface === "seller"} icon />;
}


export function GuidedFormTitle({ children, section = "", className, ...props }: DialogTitleProps & {section?: string}) {
  return <DialogTitle {...props} className={["form-guide-title",className].filter(Boolean).join(" ")}><span>{children}</span>
    <SectionHelp section={section} label="راهنمای این فرم" />
  </DialogTitle>;
}