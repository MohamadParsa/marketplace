const colorSwatches: Record<string, string> = {
  "آبی": "#3579c9",
  "آبی تیره": "#244674",
  "آبی روشن": "#79bdec",
  "آبی آسمانی": "#8ccdea",
  "بنفش": "#8757ad",
  "بژ": "#d9c7aa",
  "تیتانیومی": "#aaa399",
  "خاکستری": "#81848c",
  "خاکی": "#a99875",
  "ذغالی": "#44464b",
  "زغالی": "#44464b",
  "رز گلد": "#c89593",
  "زرد": "#e9c34e",
  "سبز": "#50825b",
  "سبز تیره": "#2d5947",
  "سرخابی": "#c53977",
  "سرمه ای": "#253653",
  "سرمه": "#253653",
  "سفید": "#fff",
  "سفید قرمز": "linear-gradient(135deg, #fff 50%, #c83d42 50%)",
  "سفید نقره ای": "linear-gradient(135deg, #fff 50%, #b4bac2 50%)",
  "صورتی": "#eb9db6",
  "طلایی": "#c39947",
  "طوسی": "#81848c",
  "فیروزه ای": "#4caca8",
  "قرمز": "#c83d42",
  "قهوه ای": "#84594a",
  "کرم": "#efe2c8",
  "مشکی": "#24262c",
  "مشکی براق": "#24262c",
  "مشکی مات": "#3f4146",
  "مشکی خاکستری": "linear-gradient(135deg, #24262c 50%, #81848c 50%)",
  "مشکی قرمز": "linear-gradient(135deg, #24262c 50%, #c83d42 50%)",
  "نارنجی": "#e08a42",
  "نقره ای": "#b4bac2",
  "نقره ای آبی": "linear-gradient(135deg, #b4bac2 50%, #3579c9 50%)",
  "هلویی": "#f0ac90",
  black: "#24262c",
  white: "#fff",
  blue: "#3579c9",
  green: "#50825b",
  gray: "#81848c",
  grey: "#81848c",
  navy: "#253653",
  purple: "#8757ad",
  pink: "#eb9db6",
  red: "#c83d42",
  orange: "#e08a42",
  gold: "#c39947",
  silver: "#b4bac2",
};

const labels = new Intl.NumberFormat("fa-IR");
const visibleSwatches = 6;

function swatchFor(color: string) {
  const name = color.normalize("NFKC").toLowerCase().replace(/\p{M}/gu, "")
    .replace(/[‌‍_-]+/g, " ").replace(/[يى]/g, "ی").replace(/ك/g, "ک")
    .trim().replace(/\s+/g, " ");
  return Object.prototype.hasOwnProperty.call(colorSwatches, name) ? colorSwatches[name] : undefined;
}

export function CardColorSwatches({ colors }: { colors?: string[] }) {
  if (!colors || colors.length < 2) return null;
  const names = colors.join("، ");
  const overflow = colors.length - visibleSwatches;
  return (
    <span className="lh-card-colors" role="img" aria-label={`رنگ‌های موجود، ${names}`} title={names}>
      {colors.slice(0, visibleSwatches).map(color => (
        <span key={color} className="lh-card-color" title={color} aria-hidden="true"
          style={{ background: swatchFor(color) }} />
      ))}
      {overflow > 0 && <bdi dir="ltr" aria-hidden="true">+{labels.format(overflow)}</bdi>}
    </span>
  );
}