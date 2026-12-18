import { createContext, useContext, useId, useState, type ReactNode } from "react";
import { Alert, Button, LinearProgress, Menu, MenuItem } from "@mui/material";
import MoreHoriz from "@mui/icons-material/MoreHoriz";
import { Link } from "react-router-dom";

export type WorkLink = { to: string; label: string; current?: boolean };

export const WorkAreaContext = createContext<{ label: string; items: readonly WorkLink[] } | null>(null);

export function WorkAreaNavigation() {
  const links = useContext(WorkAreaContext);
  return links && links.items.length > 1 ? <div className="work-area-nav"><WorkNavigation label={links.label} items={links.items}/></div> : null;
}

export function WorkNavigation({ label, items }: { label: string; items: readonly WorkLink[] }) {
  return <nav className="work-sibling-nav" aria-label={label}>
    {items.map(item => <Link key={item.to} to={item.to} aria-current={item.current ? "page" : undefined}>{item.label}</Link>)}
  </nav>;
}

export function WorkQueue({ title, children, navigation, filters, actions, footer, busy, error, empty } : {
  title: string;
  children?: ReactNode;
  navigation?: ReactNode;
  filters?: ReactNode;
  actions?: ReactNode;
  footer?: ReactNode;
  busy?: boolean;
  error?: string;
  empty?: ReactNode;
}) {
  return <section className="work-queue" aria-label={title} aria-busy={!!busy}>
    {navigation}
    {(filters || actions) && <div className="work-queue-toolbar">{filters}{actions}</div>}
    {busy && <LinearProgress aria-label="در حال دریافت فهرست"/>}
    {error ? <Alert severity="error">{error}</Alert> : <>
      {children}
      {!busy && empty && <div className="work-queue-empty">{empty}</div>}
      {footer && <div className="work-queue-footer">{footer}</div>}
    </>}
  </section>;
}

export function WorkQueueRow({ icon, title, description, status, action }: {
  icon: ReactNode;
  title: ReactNode;
  description?: ReactNode;
  status?: ReactNode;
  action?: ReactNode;
}) {
  return <article className="work-queue-row">
    <i className="work-topic-icon" aria-hidden>{icon}</i>
    <div className="work-queue-row-main"><h3>{title}</h3>{description && <div className="work-queue-row-caption">{description}</div>}</div>
    {status && <div className="work-queue-row-status">{status}</div>}
    {action && <div className="work-queue-row-action">{action}</div>}
  </article>;
}

export function WorkMenu({ label = "عملیات بیشتر", items }: {
  label?: string;
  items: ({ label: string; disabled?: boolean } & ({ to: string } | { run: () => void }))[];
}) {
  const [anchor,setAnchor] = useState<HTMLElement | null>(null);
  const menuID = useId();
  if (!items.length) return null;
  return <>
    <Button className="work-more" variant="outlined" size="small" type="button" aria-label={label}
      aria-haspopup="menu" aria-expanded={Boolean(anchor)} aria-controls={anchor ? menuID : undefined}
      onClick={event => setAnchor(event.currentTarget)}><MoreHoriz fontSize="small"/></Button>
    <Menu id={menuID} anchorEl={anchor} open={Boolean(anchor)} onClose={() => setAnchor(null)}>
      {items.map(item => "to" in item
        ? <MenuItem key={item.label} component={Link} to={item.to} disabled={item.disabled} onClick={() => setAnchor(null)}>{item.label}</MenuItem>
        : <MenuItem key={item.label} disabled={item.disabled} onClick={() => {setAnchor(null);item.run();}}>{item.label}</MenuItem>)}
    </Menu>
  </>;
}

export function WorkTopics({ label, items }: {
  label: string;
  items: readonly { to: string; label: string; description: string; icon: ReactNode }[];
}) {
  return <nav className="work-topic-grid" aria-label={label}>
    {items.map(item => <Link key={item.to} to={item.to}>
      <i className="work-topic-icon" aria-hidden>{item.icon}</i>
      <span><strong>{item.label}</strong><small>{item.description}</small></span>
    </Link>)}
  </nav>;
}
