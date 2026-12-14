import DownloadOutlined from "@mui/icons-material/DownloadOutlined";
import ExpandMore from "@mui/icons-material/ExpandMore";
import Refresh from "@mui/icons-material/Refresh";
import { PersianDateInput } from "../../../../packages/date-controls/persian-date-field";
import { useWorkspace } from "./workspace";
import { FilterPanel } from "./filter-panel";
import { xlsxBlob } from "./xlsx";
import {
  Fragment,
  useRef,
  useId,
  useEffect,
  useDeferredValue,
  useMemo,
  isValidElement,
  useState,
  type ReactNode,
} from "react";
import {
  Alert,
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  IconButton,
  Menu,
  MenuItem,
  TextField,
  Tooltip,
} from "@mui/material";
import { PaginationControls, usePagedRows } from "./pagination";
import { labels } from "./format";
import { ApiError, showTestOTP } from "./api";
export function Status({ value }: { value: string }) {
  const color = ["success", "published", "delivered", "confirmed"].includes(
    value,
  )
    ? "success"
    : ["failure", "rejected", "on-hold"].includes(value)
      ? "error"
      : "default";
  return (
    <Chip
      size="small"
      color={color}
      variant="outlined"
      label={labels[value] ?? value}
    />
  );
}
export interface Column<T> {
  exportValue?: (row: T) => string | number;
  exportable?: boolean;
  title: string;
  render: (row: T) => ReactNode;
}
function cellText(node: ReactNode): string {
  if (node == null || typeof node === "boolean") return "";
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(cellText).join(" ");
  if (
    isValidElement<{ children?: ReactNode; value?: string; label?: ReactNode }>(
      node,
    )
  ) {
    if (node.type === Status && node.props.value)
      return labels[node.props.value] ?? node.props.value;
    return cellText(node.props.children ?? node.props.label);
  }
  return "";
}
const actionColumn = (title: string) =>
  ["عملیات", "جزئیات", "رسیدگی", "تلاش مجدد"].includes(title);
const forbiddenExport =
  /(عملیات|رمز|گذرواژه|کد.?ملی|بانک|شماره.?کارت|شبا|password|national.?id|iban)/i;
export function DataTable<T extends { id: string }>({
  rows,
  columns,
  empty = "موردی برای نمایش وجود ندارد.",
  searchable = true,
  searchPlacement = "collapsible",
  remote,
  selectionActions,
  mobileRow,
  rowDetails,
  showExport = true,
  filters,
  actions,
  refresh,
  filterKey,
}: {
  rows: T[];
  columns: Column<T>[];
  empty?: string;
  searchable?: boolean;
  searchPlacement?: "collapsible" | "inline";
  selectionActions?: (ids: readonly string[]) => ReactNode;
  mobileRow?: (row: T) => ReactNode;
  rowDetails?: (row: T) => ReactNode;
  showExport?: boolean;
  filters?: ReactNode;
  actions?: ReactNode;
  refresh?: true | (() => Promise<unknown>);
  filterKey?: string;
  remote?: {
    controls: Parameters<typeof PaginationControls>[0];
    filterKey: string;
    exportRows: (ids?: string[], signal?: AbortSignal) => Promise<T[]>;
  };
}) {
  const { authToken, surface, refreshWorkspace } = useWorkspace();
  const refreshList = refresh === true ? refreshWorkspace : refresh;
  const [refreshing, setRefreshing] = useState(false);
  const [exportAnchor, setExportAnchor] = useState<HTMLElement | null>(null);
  const exportMenuID = useId();
  const [expanded, setExpanded] = useState<string>();
  const selectable = showExport || !!selectionActions;
  const exportAbort = useRef<AbortController>();
  useEffect(() => () => exportAbort.current?.abort(), []);
  const [search, setSearch] = useState(""),
    [searchDraft, setSearchDraft] = useState(""),
    [sort, setSort] = useState<{ column: number; desc: boolean }>(),
    [selected, setSelected] = useState<string[]>([]),
    [exporting, setExporting] = useState(false),
    [error, setError] = useState("");
  const appliedFilter = remote?.filterKey ?? filterKey;
  useEffect(() => {
    setSelected([]);
    setExpanded(undefined);
  }, [appliedFilter]);
  const deferred = useDeferredValue(searchable ? search : "");
  const cells = useMemo(
    () =>
      rows.map((row) => ({
        row,
        text: columns.map((c) => cellText(c.render(row))),
      })),
    [rows, columns],
  );
  const norm = (value: string) =>
    value.trim().replace(/ي/g, "ی").replace(/ك/g, "ک").toLocaleLowerCase();
  const filtered = useMemo(() => {
    const out = cells.filter(
      (x) => !deferred || norm(x.text.join(" ")).includes(norm(deferred)),
    );
    if (sort)
      out.sort((a, b) => {
        const n = a.text[sort.column].localeCompare(b.text[sort.column], "fa", {
          numeric: true,
        });
        return (sort.desc ? -n : n) || a.row.id.localeCompare(b.row.id);
      });
    return out;
  }, [cells, deferred, sort]);
  const paged = usePagedRows(filtered.map((x) => x.row));
  const selectedVisible = filtered.filter((x) => selected.includes(x.row.id));
  const shown = remote ? rows : paged.rows;
  const selection = remote ? selected : selectedVisible.map(item => item.row.id);
  const total = remote?.controls.total ?? filtered.length;
  const toggle = (id: string) => setSelected(current => current.includes(id) ? current.filter(item => item !== id) : [...current, id]);
  const exportRows = async (onlySelected: boolean) => {
    if (exporting) return;
    const controller = new AbortController();
    exportAbort.current = controller;
    setExporting(true);
    setError("");
    try {
      const exportColumns = columns
        .map((c, i) => ({ c, i }))
        .filter(
          ({ c }) =>
            c.exportable !== false &&
            !actionColumn(c.title) &&
            !forbiddenExport.test(c.title),
        );
      let target = onlySelected ? selectedVisible : filtered;
      if (remote) {
        const records = await remote.exportRows(
          onlySelected ? selected : undefined,
          controller.signal,
        );
        target = records.map((row) => ({
          row,
          text: columns.map((c) => cellText(c.render(row))),
        }));
      }
      if (!target.length) throw Error("ردیفی برای خروجی انتخاب نشده است.");
      if (target.length > 10000)
        throw Error(
          "حداکثر ۱۰هزار ردیف در هر خروجی مجاز است؛ فیلتر را محدودتر کنید.",
        );
      const auth = await fetch(
        (import.meta.env.VITE_API_BASE_URL ?? "") +
          `/${surface}/grids/export-authorize`,
        {
          method: "POST",
          signal: controller.signal,
          cache: "no-store",
          headers: { Authorization: `Bearer ${authToken}` },
        },
      );
      if (!auth.ok)
        throw Error(
          auth.status === 403
            ? "مجوز خروجی گرید ندارید؛ از ادمین درخواست دسترسی کنید."
            : "نشست یا ارتباط معتبر نیست؛ دوباره تلاش کنید.",
        );
      const blob = await xlsxBlob(
        exportColumns.map(({ c }) => c.title),
        target.map((x) =>
          exportColumns.map(({ c, i }) =>
            String(c.exportValue ? c.exportValue(x.row) : x.text[i]),
          ),
        ),
        controller.signal,
      );
      const url = URL.createObjectURL(blob),
        link = document.createElement("a");
      link.href = url;
      link.download = "cherriva-grid.xlsx";
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (e) {
      setError(
        controller.signal.aborted ? "خروجی لغو شد." : (e as Error).message,
      );
    } finally {
      setExporting(false);
    }
  };
  async function reload() {
    if (!refreshList || refreshing) return;
    setError("");
    setRefreshing(true);
    try {
      await refreshList();
    } catch (e) {
      setError(e instanceof Error ? e.message : "به‌روزرسانی فهرست انجام نشد.");
    } finally {
      setRefreshing(false);
    }
  }
  const gridSearch = <form
            className="admin-search-form grid-search-form"
            onSubmit={(e) => {
              e.preventDefault();
              setSearch(searchDraft);
            }}
          >
            <TextField
              size="small" label="جست‌وجو در نتایج"
              value={searchDraft}
              onChange={(e) => setSearchDraft(e.target.value)}
            />
            <Button type="submit" variant="contained">
              جست‌وجو
            </Button>
            <Button
              onClick={() => {
                setSearchDraft("");
                setSearch("");
                setSort(undefined);
                setSelected([]);
              }}
            >
              پاک‌کردن
            </Button>
          </form>;
  return (
    <section className="data-grid" aria-label="نتایج جدول">
      {filters && <div className="grid-filters">{filters}</div>}
      {!filters && !remote && searchable && (
        <div className="grid-filters">
          {searchPlacement === "inline" ? gridSearch : <FilterPanel>{gridSearch}</FilterPanel>}
        </div>
      )}
      <div className="grid-tools">
        <span className="grid-count" aria-live="polite">
          {total.toLocaleString("fa-IR")} نتیجه
          {selection.length > 0 && " · " + selection.length.toLocaleString("fa-IR") + " انتخاب"}
        </span>
        <div className="grid-tool-actions">
          {selection.length > 0 && selectionActions?.(selection)}
          {refreshList && (
            <Tooltip title="به‌روزرسانی فهرست">
              <span>
                <IconButton className="grid-reload" aria-label="به‌روزرسانی فهرست"
                  size="small" disabled={refreshing} onClick={() => void reload()}>
                  <Refresh fontSize="small" />
                </IconButton>
              </span>
            </Tooltip>
          )}
          {showExport && (
            <>
              <Button className="grid-export" size="small" variant="outlined"
                startIcon={<DownloadOutlined />} endIcon={<ExpandMore />}
                disabled={exporting || !total} aria-haspopup="menu"
                aria-expanded={Boolean(exportAnchor)} aria-controls={exportAnchor ? exportMenuID : undefined}
                onClick={(event) => setExportAnchor(event.currentTarget)}>
                خروجی اکسل
              </Button>
              <Menu id={exportMenuID} anchorEl={exportAnchor} open={Boolean(exportAnchor)}
                onClose={() => setExportAnchor(null)}
                anchorOrigin={{ vertical: "bottom", horizontal: "left" }}
                transformOrigin={{ vertical: "top", horizontal: "left" }}>
                <MenuItem onClick={() => { setExportAnchor(null); void exportRows(false); }}>
                  همهٔ نتایج فیلترشده
                </MenuItem>
                {selection.length > 0 && (
                  <MenuItem onClick={() => { setExportAnchor(null); void exportRows(true); }}>
                    ردیف‌های انتخاب‌شده
                  </MenuItem>
                )}
              </Menu>
            </>
          )}
          {exporting && <Button onClick={() => exportAbort.current?.abort()}>لغو خروجی</Button>}
          {actions}
        </div>
      </div>
      {error && (
        <Alert severity="error" role="alert">
          {error}
        </Alert>
      )}
      {mobileRow && <div className="mobile-grid-rows">
        {shown.map(row => <article className="mobile-grid-row" key={row.id}>
          {(showExport || selectionActions) && <label className="mobile-grid-select">
            <input type="checkbox" checked={selected.includes(row.id)} onChange={() => toggle(row.id)} /> انتخاب
          </label>}
          {mobileRow(row)}
          {rowDetails && <><Button size="small" aria-expanded={expanded === row.id} onClick={() => setExpanded(current => current === row.id ? undefined : row.id)}>{expanded === row.id ? "بستن اقلام" : "نمایش اقلام"}</Button>{expanded === row.id && rowDetails(row)}</>}
        </article>)}
        {!shown.length && <p className="mobile-grid-empty">{empty}</p>}
      </div>}
      <div className={"table-scroll" + (mobileRow ? " has-mobile-rows" : "")} tabIndex={0} aria-label="جدول اطلاعات">
        <table className="data-table">
          <thead>
            <tr>
              {rowDetails && <th className="grid-expand-header" scope="col">اقلام</th>}
              {selectable && <th className="grid-selection">
                <input
                  type="checkbox"
                  aria-label="انتخاب ردیف‌های این صفحه"
                  checked={
                    (remote ? rows : paged.rows).length > 0 &&
                    (remote ? rows : paged.rows).every((r) =>
                      selected.includes(r.id),
                    )
                  }
                  onChange={(e) =>
                    setSelected(
                      e.target.checked
                        ? [
                            ...new Set([
                              ...selected,
                              ...(remote ? rows : paged.rows).map((r) => r.id),
                            ]),
                          ]
                        : selected.filter(
                            (id) =>
                              !(remote ? rows : paged.rows).some(
                                (r) => r.id === id,
                              ),
                          ),
                    )
                  }
                />
              </th>}
              {columns.map((c, i) => (
                <th
                  key={c.title}
                  className={
                    actionColumn(c.title) ? "table-actions-cell" : undefined
                  }
                  aria-sort={
                    sort?.column === i
                      ? sort.desc
                        ? "descending"
                        : "ascending"
                      : undefined
                  }
                >
                  {actionColumn(c.title) || remote ? (
                    c.title
                  ) : (
                    <button
                      className="grid-sort"
                      onClick={() =>
                        setSort({
                          column: i,
                          desc: sort?.column === i ? !sort.desc : false,
                        })
                      }
                    >
                      {c.title}
                      {sort?.column === i ? (sort.desc ? " ↓" : " ↑") : ""}
                    </button>
                  )}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {(remote ? rows : paged.rows).map((row, rowIndex) => (
              <Fragment key={row.id}><tr>
                {rowDetails && <td className="grid-expand"><Button size="small" variant="text"
                  aria-expanded={expanded === row.id} onClick={() => setExpanded(current => current === row.id ? undefined : row.id)}>
                  {expanded === row.id ? "بستن" : "اقلام"}
                </Button></td>}
                {selectable && <td>
                  <input
                    type="checkbox"
                    aria-label={`انتخاب ردیف ${(rowIndex + 1).toLocaleString("fa-IR")}`}
                    checked={selected.includes(row.id)}
                    onChange={(e) =>
                      setSelected(
                        e.target.checked
                          ? [...selected, row.id]
                          : selected.filter((id) => id !== row.id),
                      )
                    }
                  />
                </td>}
                {columns.map((c) => (
                  <td
                    key={c.title}
                    className={
                      actionColumn(c.title) ? "table-actions-cell" : undefined
                    }
                  >
                    {actionColumn(c.title) ? (
                      <div className="table-row-actions">{c.render(row)}</div>
                    ) : (
                      c.render(row)
                    )}
                  </td>
                ))}
              </tr>
              {rowDetails && expanded === row.id && <tr className="grid-details-row"><td colSpan={columns.length + Number(selectable) + 1}>{rowDetails(row)}</td></tr>}
              </Fragment>
            ))}
          </tbody>
        </table>
        {!filtered.length && <div className="empty">{empty}</div>}
      </div>
      <PaginationControls {...(remote?.controls ?? paged.controls)} />
    </section>
  );
}
export function PageHeader({
  title,
  description,
  action,
}: {
  title: string;
  description: string;
  action?: ReactNode;
}) {
  return (
    <div className="page-heading">
      <div>
        <h1>{title}</h1>
        <p>{description}</p>
      </div>
      {action}
    </div>
  );
}
export interface Field {
  name: string;
  label: string;
  options?: { value: string; label: string }[];
  type?: string;
  default?: string;
}
export function ActionDialog({
  title,
  fields,
  open,
  onClose,
  onSubmit,
  requestAdminCode,
}: {
  title: string;
  fields: Field[];
  open: boolean;
  onClose: () => void;
  onSubmit: (
    values: Record<string, string>,
    reauthentication?: { request_id: string; code: string },
  ) => Promise<void>;
  requestAdminCode?: () => Promise<{ request_id: string; test_code?: string }>;
}) {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [pendingValues, setPendingValues] = useState<Record<
    string,
    string
  > | null>(null);
  const [challenge, setChallenge] = useState<{
    request_id: string;
    test_code?: string;
  } | null>(null);
  const [code, setCode] = useState("");
  async function sendAdminCode() {
    if (!requestAdminCode) return;
    setBusy(true);
    setError("");
    try {
      setChallenge(await requestAdminCode());
      setCode("");
    } catch (error) {
      setError(error instanceof Error ? error.message : "خطا در ارسال کد");
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog
      open={open}
      onClose={busy ? undefined : onClose}
      fullWidth
      maxWidth={fields.length > 3 ? "lg" : "md"}
    >
      <Box
        component="form"
        onSubmit={async (event) => {
          event.preventDefault();
          const values = Object.fromEntries(
            new FormData(event.currentTarget).entries(),
          ) as Record<string, string>;
          setBusy(true);
          setError("");
          try {
            await onSubmit(
              pendingValues ?? values,
              challenge
                ? { request_id: challenge.request_id, code }
                : undefined,
            );
            onClose();
          } catch (error) {
            if (
              requestAdminCode &&
              error instanceof ApiError &&
              error.code === "reauthentication_required"
            ) {
              setPendingValues(values);
              await sendAdminCode();
            } else {
              setError(error instanceof Error ? error.message : "خطا در ثبت");
            }
          } finally {
            setBusy(false);
          }
        }}
      >
        <DialogTitle>{title}</DialogTitle>
        <DialogContent>
          <Alert severity="info" sx={{ mb: 2 }}>
            این عملیات روی داده آزمون اجرا و در سابقه فعالیت ثبت می‌شود.
          </Alert>
          {fields.map((field) => (
            field.type === "date" || field.type === "datetime-local" ? <PersianDateInput key={field.name} name={field.name} label={field.label} dateTime={field.type === "datetime-local"} defaultValue={field.default ?? ""} required disabled={!!pendingValues || busy}/> : <TextField
              key={field.name}
              name={field.name}
              label={field.label}
              type={field.type ?? "text"}
              select={!!field.options}
              required
              disabled={!!pendingValues || busy}
              fullWidth
              margin="normal"
              defaultValue={field.default ?? field.options?.[0]?.value ?? ""}
              inputProps={field.type === "number" ? { min: 0 } : undefined}
            >
              {field.options?.map((option) => (
                <MenuItem key={option.value} value={option.value}>
                  {option.label}
                </MenuItem>
              ))}
            </TextField>
          ))}
          {pendingValues && (
            <>
              <Alert severity="info" sx={{ mt: 2 }}>
                برای اعطای اختیار ادمین، کد تأیید حساب خودتان را وارد کنید.
              </Alert>
              {challenge && (
                <TextField
                  label="کد تأیید ادمین"
                  value={code}
                  onChange={(event) => setCode(event.target.value)}
                  helperText={
                    showTestOTP && challenge.test_code
                      ? `کد آزمون: ${challenge.test_code}`
                      : undefined
                  }
                  autoComplete="one-time-code"
                  inputProps={{ inputMode: "numeric", maxLength: 6 }}
                  required
                  fullWidth
                  margin="normal"
                />
              )}
              <Button type="button" onClick={sendAdminCode} disabled={busy}>
                {challenge ? "ارسال دوباره کد" : "ارسال کد تأیید"}
              </Button>
            </>
          )}
          {error && <Alert severity="error">{error}</Alert>}
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose} disabled={busy}>
            انصراف
          </Button>
          <Button
            variant="contained"
            type="submit"
            disabled={busy || (!!pendingValues && !challenge)}
          >
            {busy ? "در حال ثبت…" : "ثبت و تأیید"}
          </Button>
        </DialogActions>
      </Box>
    </Dialog>
  );
}
