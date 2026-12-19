import { useMemo, useState } from "react";
import {
  ChevronRight,
  ArrowDownLeft,
  ArrowUpRight,
  Wallet,
} from "lucide-react";
import type { Op, Statement } from "./main";
import { date, money } from "./format";
import { SymbolFor } from "./categories";
import "./analytics.css";
const day = 86400000;
function shift(iso: string, n: number) {
  return new Date(Date.parse(iso) + n * day).toISOString().slice(0, 10);
}
function length(a: string, b: string) {
  return Math.round((Date.parse(b) - Date.parse(a)) / day) + 1;
}
function totals(items: Op[]) {
  let income = 0,
    expense = 0;
  for (const o of items) {
    const n = o.source.amount_kopecks;
    if (n > 0) income += n;
    else expense -= n;
  }
  return [income, expense, income - expense];
}
function buckets(from: string, to: string, items: Op[]) {
  const days = length(from, to),
    step = days <= 16 ? 1 : days <= 98 ? 7 : Math.ceil(days / 12);
  const series = Array.from({ length: Math.ceil(days / step) }, (_, i) => {
    const start = shift(from, i * step),
      end = shift(from, Math.min(days - 1, (i + 1) * step - 1));
    return { start, end, income: 0, expense: 0, count: 0 };
  });
  for (const row of items) {
    const b =
      series[Math.floor((length(from, row.transaction_date) - 1) / step)];
    const n = row.source.amount_kopecks;
    b.count++;
    if (n > 0) b.income += n;
    else b.expense -= n;
  }
  return series;
}
function extremes(n: number) {
  const unit = 10 ** Math.floor(Math.log10(Math.max(n, 1)));
  return Math.ceil(n / unit) * unit;
}
const label = (n: number) =>
  new Intl.NumberFormat("ru-RU", {
    notation: "compact",
    maximumFractionDigits: 1,
  }).format(n / 100);
const pct = (n: number, base: number) =>
  ((100 * n) / base).toLocaleString("ru-RU", { maximumFractionDigits: 1 }) +
  "%";
type Props = {
  data: Op[];
  s: Statement;
  names: Map<number, string>;
  overlap: boolean;
  edit: (o: Op) => void;
};
export function Analytics({ data, s, names, overlap, edit }: Props) {
  const [from, setFrom] = useState(s.start),
    [to, setTo] = useState(s.end),
    [internal, include] = useState(false),
    [side, setSide] = useState(1),
    [group, setGroup] = useState("category"),
    [pick, select] = useState(""),
    [focus, zoom] = useState(""),
    [hover, point] = useState(""),
    [limit, more] = useState(10),
    [expand, show] = useState(false);
  const valid = !!from && !!to && from <= to && from >= s.start && to <= s.end;
  const first = valid ? from : s.start,
    last = valid ? to : s.end;
  const days = length(first, last),
    prev = shift(first, -days),
    before = shift(first, -1);
  const source = useMemo(
    () => data.filter((o) => internal || !o.peer),
    [data, internal],
  );
  const range = useMemo(
    () =>
      source.filter(
        (o) => o.transaction_date >= first && o.transaction_date <= last,
      ),
    [source, first, last],
  );
  const previous = useMemo(
    () =>
      source.filter(
        (o) => o.transaction_date >= prev && o.transaction_date <= before,
      ),
    [source, prev, before],
  );
  const series = useMemo(
    () => buckets(first, last, range),
    [first, last, range],
  );
  const max = extremes(
    Math.max(...series.flatMap((b) => [b.income, b.expense])),
  );
  const selected = series.find((b) => b.start === focus);
  const active = series.find((b) => b.start === hover) ?? selected;
  function reset() {
    zoom("");
    point("");
    select("");
    more(10);
    show(false);
  }
  function period(a: string, b: string) {
    setFrom(a);
    setTo(b);
    reset();
  }
  const scoped = selected
    ? range.filter(
        (o) =>
          o.transaction_date >= selected.start &&
          o.transaction_date <= selected.end,
      )
    : range;
  const current = totals(range),
    prior = totals(previous),
    compare = prev >= s.start && previous.length > 0;
  const cat = (o: Op) =>
    names.get(o.effective.category_id ?? 0) ??
    (o.peer ? "Между счетами" : "Без категории");
  function key(o: Op) {
    if (group === "category") return cat(o);
    const party = o.source.description.split(" · ").at(1);
    return party || o.effective.description;
  }
  const groups = new Map<string, number>();
  const matching = scoped.filter((o) =>
    side ? o.source.amount_kopecks < 0 : o.source.amount_kopecks > 0,
  );
  for (const o of matching) {
    const k = key(o);
    groups.set(k, (groups.get(k) ?? 0) + Math.abs(o.source.amount_kopecks));
  }
  const sorted = Array.from(groups).sort((a, b) => b[1] - a[1]);
  const total = totals(matching)[side];
  const entries = matching.filter((o) => !pick || key(o) === pick);

  const nTransfers = data.filter(
    (o) => o.peer && o.transaction_date >= first && o.transaction_date <= last,
  ).length;
  const switchSide = (n: number) => {
    setSide(n);
    select("");
    more(10);
  };
  return (
    <div className="analytics">
      <div className="range">
        <div className="switch">
          {[7, 30, 90].map((n) => (
            <button
              key={n}
              disabled={length(s.start, s.end) < n}
              aria-pressed={days === n && last === s.end}
              onClick={() => period(shift(s.end, 1 - n), s.end)}
            >
              {n} дн.
            </button>
          ))}
          <button
            aria-pressed={first === s.start && last === s.end}
            onClick={() => period(s.start, s.end)}
          >
            Весь период
          </button>
        </div>
        <label>
          С
          <input
            aria-label="Начало периода"
            type="date"
            min={s.start}
            max={s.end}
            value={from}
            onChange={(e) => period(e.target.value, to)}
          />
        </label>
        <label>
          По
          <input
            aria-label="Конец периода"
            type="date"
            min={s.start}
            max={s.end}
            value={to}
            onChange={(e) => period(from, e.target.value)}
          />
        </label>
        <label className="include">
          <input
            type="checkbox"
            checked={internal}
            onChange={(e) => {
              include(e.target.checked);
              reset();
            }}
          />
          Учитывать переводы между счетами ({nTransfers} оп.)
        </label>
      </div>
      {!valid ? (
        <p role="alert">
          Выберите даты внутри периода выписок. Начало должно быть не позже
          окончания.
        </p>
      ) : (
        <>
          {overlap && (
            <p role="alert">
              Периоды выписок пересекаются. Операции могут повторяться.
            </p>
          )}
          {s.status !== "matched" && (
            <p className="note">
              В сверке есть расхождение. Аналитика рассчитана по строкам
              операций.
            </p>
          )}
          <div className="metrics">
            {["Поступления", "Расходы", "Разница"].map((title, i) => {
              const Icon = [ArrowDownLeft, ArrowUpRight, Wallet][i];
              const delta = current[i] - prior[i];
              return (
                <div key={title}>
                  <span>
                    <Icon />
                    {title}
                  </span>
                  <strong>{money(current[i], i === 2)}</strong>
                  <p>
                    {compare
                      ? money(delta, true) + " к прошлому периоду"
                      : i === 2
                        ? "Поступления минус расходы"
                        : range.filter((o) =>
                            i
                              ? o.source.amount_kopecks < 0
                              : o.source.amount_kopecks > 0,
                          ).length + " оп."}
                  </p>
                </div>
              );
            })}
          </div>
          <p className="compare">
            {compare
              ? "Сравнение с " +
                date(prev) +
                " – " +
                date(before) +
                " по загруженным операциям."
              : "Для сравнения выберите период, перед которым есть данные за такое же число дней."}
          </p>
          <div className="panel flow">
            <div className="flex">
              <h2>Движение денег</h2>
              <div className="legend">
                <span>Поступления</span>
                <span>Расходы</span>
              </div>
            </div>
            <p className="readout">
              {active
                ? date(active.start) +
                  (active.start === active.end
                    ? ""
                    : " – " + date(active.end)) +
                  "　+" +
                  money(active.income) +
                  "　−" +
                  money(active.expense)
                : "Суммы в рублях · Нажмите на столбец для детализации"}
            </p>
            <div className="plot">
              <div className="axis">
                {[1, 0.5, 0].map((x) => (
                  <span key={x}>{label(x * max)}</span>
                ))}
              </div>
              <div className="bars">
                {series.map((b, i) => {
                  const title =
                    date(b.start) +
                    " – " +
                    date(b.end) +
                    ", поступления " +
                    money(b.income) +
                    ", расходы " +
                    money(b.expense);
                  return (
                    <button
                      key={b.start}
                      aria-label={title}
                      aria-pressed={focus === b.start}
                      onMouseEnter={() => point(b.start)}
                      onMouseLeave={() => point("")}
                      onFocus={() => point(b.start)}
                      onBlur={() => point("")}
                      onClick={() => {
                        zoom(focus === b.start ? "" : b.start);
                        select("");
                        more(10);
                      }}
                    >
                      <svg
                        viewBox="0 0 100 200"
                        preserveAspectRatio="none"
                        aria-hidden="true"
                      >
                        {[b.income, b.expense].map((n, j) => (
                          <rect
                            key={j}
                            x={j ? 53 : 12}
                            y={200 - (200 * n) / max}
                            width="35"
                            height={(200 * n) / max}
                            rx="2"
                            fill={j ? "#ff8c8c" : "#51dfb1"}
                          />
                        ))}
                      </svg>
                      <span
                        className={
                          i % Math.ceil(series.length / 5) === 0 ? "major" : ""
                        }
                      >
                        {date(b.start).slice(0, 5)}
                      </span>
                    </button>
                  );
                })}
              </div>
            </div>
          </div>
          <div className="flex breakdown">
            <h2>{side ? "Куда ушли деньги" : "Откуда поступили деньги"}</h2>
            <div className="switch">
              {["Поступления", "Расходы"].map((v, i) => (
                <button
                  key={v}
                  aria-pressed={side === i}
                  onClick={() => switchSide(i)}
                >
                  {v}
                </button>
              ))}
            </div>
          </div>
          {selected && (
            <button className="clear" onClick={reset}>
              {date(selected.start)} – {date(selected.end)}　×
            </button>
          )}
          <div className="split">
            <div className="panel groups">
              <div className="flex">
                <select
                  aria-label="Группировка"
                  value={group}
                  onChange={(e) => {
                    setGroup(e.target.value);
                    select("");
                    show(false);
                    more(10);
                  }}
                >
                  <option value="category">По категориям</option>
                  <option value="party">
                    {side ? "Получатели и описания" : "Отправители и описания"}
                  </option>
                </select>
                <b>{money(total)}</b>
              </div>
              {sorted.slice(0, expand ? undefined : 7).map(([name, value]) => (
                <button
                  className="groupRow"
                  key={name}
                  title={name}
                  aria-pressed={pick === name}
                  onClick={() => {
                    select(name === pick ? "" : name);
                    more(10);
                  }}
                >
                  <SymbolFor name={name} />
                  <span>{name}</span>
                  <small>{pct(value, total)}</small>
                  <b>{money(value)}</b>
                  <svg
                    viewBox="0 0 100 5"
                    preserveAspectRatio="none"
                    aria-hidden="true"
                  >
                    <rect width="100" height="5" fill="#263346" />
                    <rect
                      width={(value / total) * 100}
                      height="5"
                      fill={side ? "#79adff" : "#51dfb1"}
                    />
                  </svg>
                </button>
              ))}
              {!sorted.length && <p>Нет операций за выбранный период</p>}
              {sorted.length > 7 && (
                <button onClick={() => show(!expand)}>
                  {expand ? "Свернуть" : "Все группы (" + sorted.length + ")"}
                </button>
              )}
            </div>
            <div className="panel entries">
              <div className="flex">
                <h2>
                  {pick || "Операции"} · {entries.length}
                </h2>
                {pick && <button onClick={() => select("")}>Сбросить</button>}
              </div>
              {entries.slice(0, limit).map((o) => (
                <button key={o.id} onClick={() => edit(o)}>
                  <SymbolFor name={cat(o)} />
                  <div>
                    <span>{o.effective.description}</span>
                    <small>
                      {date(o.transaction_date)} · {o.account} · {cat(o)}
                    </small>
                  </div>
                  <b>{money(o.source.amount_kopecks, true)}</b>
                  <ChevronRight />
                </button>
              ))}
              {!entries.length && <p>Нет операций для отображения</p>}
              {entries.length > limit && (
                <button onClick={() => more(limit + 20)}>Показать ещё</button>
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
}
