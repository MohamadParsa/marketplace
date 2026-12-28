export function parsePercent(input: string): number {
  const value = input
    .trim()
    .replace(/[۰-۹]/g, (c) => String(c.charCodeAt(0) - 1776))
    .replace(/[٠-٩]/g, (c) => String(c.charCodeAt(0) - 1632))
    .replace(/٫/g, ".");
  if (!/^\d{1,3}(\.\d{1,2})?$/.test(value) || Number(value) > 100)
    throw Error("درصد باید از صفر تا صد و حداکثر دو رقم اعشار باشد.");
  return Math.round(Number(value) * 100);
}
