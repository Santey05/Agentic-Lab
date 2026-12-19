export const date = (s: string) => s.split("-").reverse().join(".");
export const money = (n: number, signed = false) =>
  (n < 0 ? "−" : signed && n ? "+" : "") +
  "₽ " +
  Math.floor(Math.abs(n) / 100).toLocaleString("ru-RU") +
  "," +
  String(Math.abs(n) % 100).padStart(2, "0");
