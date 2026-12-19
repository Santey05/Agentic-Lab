import { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import {
  Search,
  Plus,
  FileText,
  Ellipsis,
  Trash2,
  X,
  Upload,
  Download,
  CalendarDays,
} from "lucide-react";
import "./app.css";
type Statement = {
  account_id: string;
  account: string;
  fee_difference: boolean;
  id: number;
  filename: string;
  start: string;
  end: string;
  opening: number;
  closing: number;
  income: number;
  expense: number;
  count: number;
  diff: number;
  status: string;
};
type Category = { id: number; name: string };
type Edit = { description: string; note: string; category_id: number | null };
type Op = {
  account: string;
  import_id: number;
  peer: null | { id: number; account: string; date: string; amount: number };
  id: number;
  transaction_date: string;
  effective: Edit;
  source: {
    description: string;
    processed: string;
    page_number: number;
    amount_kopecks: number;
    balance_kopecks: number | null;
  };
};
type List<T> = { items: T[]; total: number };
const date = (s: string) => s.split("-").reverse().join(".");
const period = (s: Statement) => date(s.start) + " – " + date(s.end);
const money = (n: number, signed = false) =>
  (n < 0 ? "−" : signed && n ? "+" : "") +
  "₽ " +
  Math.floor(Math.abs(n) / 100).toLocaleString("ru-RU") +
  "," +
  String(Math.abs(n) % 100).padStart(2, "0");
async function api<T>(url: string, method = "GET", body?: unknown): Promise<T> {
  const res = await fetch("/api/v1/" + url, {
    method,
    body: body instanceof FormData ? body : JSON.stringify(body),
  });
  const data = res.status === 204 ? null : await res.json();
  if (!res.ok) throw Error(data.error.message);
  return data;
}
async function statements() {
  const first = await api<List<Statement>>("imports?limit=500");
  for (let i = 2; first.items.length < first.total; i++) {
    const next = await api<List<Statement>>("imports?limit=500&page=" + i);
    if (!next.items.length) break;
    first.items.push(...next.items);
  }
  return first.items;
}
function App() {
  const [list, setList] = useState<Statement[]>([]),
    [cats, setCats] = useState<Category[]>([]),
    [id, select] = useState(0),
    [archive, show] = useState(false),
    [search, find] = useState(""),
    [error, report] = useState(""),
    [loading, load] = useState(true),
    [busy, setBusy] = useState(false);
  const file = useRef<HTMLInputElement>(null);
  const [scope, choose] = useState("");
  const accounts = new Map(
    list.filter((v) => v.account_id).map((v) => [v.account_id, v.account]),
  );
  const account = accounts.has(scope) ? scope : "";
  const selected = list.filter((v) => !account || v.account_id === account);
  const single =
    selected.find((v) => v.id === id) ??
    (list.length === 1 ? list[0] : undefined);
  const sorted = selected
    .slice()
    .sort((a, b) => a.start.localeCompare(b.start));
  const overlap = sorted.some((v, i) =>
    sorted
      .slice(0, i)
      .some(
        (other) => other.account_id === v.account_id && other.end >= v.start,
      ),
  );
  const current =
    single ??
    (selected.length
      ? {
          ...selected[0],
          id: 0,
          account_id: account,
          account: accounts.get(account) ?? "Все счета",
          start: sorted[0].start,
          end: selected.reduce((end, v) => (v.end > end ? v.end : end), ""),
          income: selected.reduce((n, v) => n + v.income, 0),
          expense: selected.reduce((n, v) => n + v.expense, 0),
          count: selected.reduce((n, v) => n + v.count, 0),
          status: selected.every((v) => v.status === "matched")
            ? "matched"
            : "mismatch",
        }
      : undefined);
  useEffect(() => {
    Promise.all([statements(), api<Category[]>("categories")])
      .then(([l, c]) => {
        setList(l);
        setCats(c);
      })
      .catch((e) => report(e.message))
      .finally(() => load(false));
  }, []);
  function open(key: number) {
    choose("");
    select(key);
    show(false);
    find("");
    report("");
  }
  async function upload(f: File) {
    const data = new FormData();
    data.append("file", f);
    setBusy(true);
    report("");
    try {
      const item = await api<Statement>("imports", "POST", data);
      setList(await statements());
      open(item.id);
    } catch (e) {
      report((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  async function remove(s: Statement) {
    if (
      !confirm(
        "Удалить «" +
          s.filename +
          "», исходный PDF, операции и все правки? Это действие нельзя отменить.",
      )
    )
      return;
    try {
      const r = await api<{ cleanup_pending: boolean } | null>(
        "imports/" + s.id,
        "DELETE",
      );
      setList((old) => old.filter((x) => x.id !== s.id));
      report(
        r?.cleanup_pending
          ? "Операции удалены. Удаление PDF повторится при запуске."
          : "",
      );
    } catch (e) {
      report((e as Error).message);
    }
  }
  const filtered = list.filter((s) =>
    (s.filename + " " + period(s)).toLowerCase().includes(search.toLowerCase()),
  );
  const button = (
    <button
      className="primary"
      disabled={busy || loading}
      onClick={() => file.current?.click()}
    >
      <Plus />
      {busy ? "Обработка…" : "Загрузить PDF"}
    </button>
  );
  return (
    <>
      <aside>
        <div className="brand">
          <b>AL</b>
          <div>
            Agentic Lab<small>Личный кабинет</small>
          </div>
        </div>
        <small>Рабочее пространство</small>
        <nav>
          <button className={!archive ? "active" : ""} onClick={() => open(0)}>
            <span>01</span>Обзор
          </button>
          <button
            className={archive ? "active" : ""}
            onClick={() => {
              show(true);
              find("");
            }}
          >
            <FileText />
            Выписки <i>{list.length}</i>
          </button>
        </nav>
        <section>
          <small>Хранение</small>
          <p>Данные на этом устройстве</p>
        </section>
        <footer>
          Локальный профиль<small>Один пользователь</small>
        </footer>
      </aside>
      <main>
        <header>
          <span>Рабочее пространство　/　{archive ? "Выписки" : "Обзор"}</span>
          <label className="search">
            <Search />
            <input
              placeholder="Найти выписку…"
              aria-label="Найти выписку"
              value={search}
              onChange={(e) => {
                find(e.target.value);
                show(true);
              }}
            />
          </label>
          <b>AL</b>
        </header>
        <article>
          <input
            hidden
            type="file"
            accept=".pdf,application/pdf"
            ref={file}
            onChange={(e) => {
              const f = e.target.files?.[0];
              e.target.value = "";
              if (f) void upload(f);
            }}
          />
          <div className="flex">
            <div>
              <h1>Выписки</h1>
              {current && !archive ? (
                <p>
                  {period(current)} · {current.account}{" "}
                  {single ? " · " + single.filename : ""}
                </p>
              ) : (
                <p>
                  Загружайте PDF, проверяйте операции и добавляйте свои
                  категории.
                </p>
              )}
            </div>
            {(current || archive) && button}
          </div>
          {error && <p role="alert">{error}</p>}
          {loading ? (
            <p>Загрузка…</p>
          ) : archive ? (
            <div className="panel">
              {filtered.map((s) => (
                <div className="flex entry" key={s.id}>
                  <button onClick={() => open(s.id)}>
                    {s.filename}
                    <p>
                      {s.account} · {period(s)} · {s.count} оп.
                    </p>
                  </button>
                  <span>
                    {s.status === "matched" ? "Сверено" : "Расхождение"}
                  </span>
                  <button
                    aria-label="Удалить выписку"
                    onClick={() => remove(s)}
                  >
                    <Trash2 />
                  </button>
                </div>
              ))}
              {!filtered.length && <p>Выписок не найдено</p>}
            </div>
          ) : current ? (
            <>
              <div className="scopes">
                <label>
                  Счёт
                  <select
                    value={single?.account_id || account}
                    onChange={(e) => {
                      choose(e.target.value);
                      select(0);
                    }}
                  >
                    <option value="">Все счета</option>
                    {Array.from(accounts, ([key, label]) => (
                      <option key={key} value={key}>
                        {label}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  Выписка
                  <select
                    value={single?.id ?? 0}
                    onChange={(e) => select(Number(e.target.value))}
                  >
                    <option value="0">Все выписки</option>
                    {selected.map((v) => (
                      <option key={v.id} value={v.id}>
                        {v.account} · {period(v)} · {v.filename}
                      </option>
                    ))}
                  </select>
                </label>
              </div>
              <Overview
                overlap={overlap}
                imports={selected.length}
                key={String(current.id) + ":" + account}
                s={current}
                cats={cats}
                add={(c) => setCats((old) => [...old, c])}
                remove={() => remove(current)}
              />
            </>
          ) : (
            <div className="empty panel">
              <Upload />
              <h2>Загрузите первую выписку</h2>
              <p>Выберите текстовый PDF из ВТБ. Скан не подойдёт.</p>
              {button}
            </div>
          )}
        </article>
      </main>
    </>
  );
}
const initial = {
  q: "",
  category_id: "",
  direction: "",
  from: "",
  to: "",
  page: "1",
};
type Options = { cats: Category[]; add: (c: Category) => void };
function Overview({
  s,
  overlap,
  imports,
  cats,
  add,
  remove,
}: Options & {
  s: Statement;
  overlap: boolean;
  imports: number;
  remove: () => void;
}) {
  const [filters, set] = useState(initial),
    [rows, update] = useState<List<Op>>({ total: 0, items: [] }),
    [op, edit] = useState<Op | null>(null),
    [error, report] = useState(""),
    [pending, wait] = useState(true);
  const names = new Map(cats.map((c) => [c.id, c.name]));
  function filter(values: Partial<typeof filters>) {
    set({ ...filters, page: "1", ...values });
  }
  useEffect(() => {
    let active = true;
    wait(true);
    report("");
    const timer = setTimeout(
      () =>
        api<List<Op>>(
          (s.id
            ? "imports/" + s.id + "/operations?"
            : "operations?account_id=" + s.account_id + "&") +
            new URLSearchParams(filters) +
            "&limit=50",
        )
          .then((r) => {
            if (active) update(r);
          })
          .catch((e) => {
            if (active) report(e.message);
          })
          .finally(() => {
            if (active) wait(false);
          }),
      filters.q ? 180 : 0,
    );
    return () => {
      clearTimeout(timer);
      active = false;
    };
  }, [filters, s.id, s.account_id, s.count]);
  const ok = s.status === "matched",
    page = Number(filters.page);
  return (
    <>
      <div className="stats">
        {[
          "Поступления",
          "Расходы",
          "Операции",
          s.id ? "Конечный баланс" : "Выписки",
        ].map((title, i) => (
          <div key={title}>
            <small>{title}</small>
            <strong>
              {
                [
                  money(s.income),
                  money(s.expense),
                  s.count,
                  s.id ? money(s.closing) : imports,
                ][i]
              }
            </strong>
            {
              [
                "По выпискам",
                "По выпискам",
                s.id ? "В выписке" : "По всем выбранным выпискам",
                s.id ? "На " + date(s.end) : "В выбранной группе",
              ][i]
            }
          </div>
        ))}
      </div>
      {!s.id ? (
        <div
          className={"status " + (overlap || !ok ? "warn" : "")}
          role="status"
        >
          <b>
            {overlap
              ? "Периоды выписок пересекаются"
              : ok
                ? "Все выписки сверены"
                : "Есть расхождения в выписках"}
          </b>
          <p>
            {overlap ? "В итогах возможен повторный учёт операций. " : ""}Суммы
            включают возможные переводы между счетами. Для сверки выберите одну
            выписку.
          </p>
        </div>
      ) : (
        <div className={"flex status " + (ok ? "" : "warn")} role="status">
          <div>
            <b>
              {ok ? "Баланс выписки совпадает" : "Расхождение в итогах выписки"}
            </b>
            <p>
              {ok
                ? "Контрольная сумма рассчитана по исходным данным"
                : s.diff
                  ? "Разница баланса " + money(s.diff)
                  : s.fee_difference
                    ? "Баланс совпадает. Разница по поступлениям и расходам равна указанной сумме комиссий."
                    : "Проверьте поступления и расходы"}
            </p>
          </div>
          <span>Начальный баланс　{money(s.opening)}</span>
        </div>
      )}
      <div className="filters">
        <label className="search">
          <Search />
          <input
            placeholder="Поиск по описанию или сумме"
            aria-label="Поиск операций"
            value={filters.q}
            onChange={(e) => filter({ q: e.target.value })}
          />
        </label>
        <details>
          <summary>
            <CalendarDays />
            {filters.from || filters.to ? "Даты выбраны" : "Период"}
          </summary>
          <div>
            {(["from", "to"] as const).map((k) => (
              <label key={k}>
                {k === "from" ? "С" : "По"}
                <input
                  type="date"
                  value={filters[k]}
                  onChange={(e) => filter({ [k]: e.target.value })}
                />
              </label>
            ))}
            <button
              onClick={(e) =>
                e.currentTarget.closest("details")?.removeAttribute("open")
              }
            >
              Готово
            </button>
          </div>
        </details>
        <select
          aria-label="Категория"
          value={filters.category_id}
          onChange={(e) => filter({ category_id: e.target.value })}
        >
          <option value="">Все категории</option>
          <option value="uncategorized">Без категории</option>
          {cats.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
        <select
          aria-label="Тип"
          value={filters.direction}
          onChange={(e) => filter({ direction: e.target.value })}
        >
          <option value="">Все операции</option>
          <option value="credit">Поступления</option>
          <option value="debit">Расходы</option>
          <option value="transfer">Возможные переводы</option>
          <option value="zero">Нулевая сумма</option>
        </select>
        <button onClick={() => set(initial)}>Сбросить</button>
        <span>{pending ? "Поиск…" : rows.total + " из " + s.count}</span>
      </div>
      <div className="panel">
        <div className="flex title">
          <div>
            <h2>Операции</h2>
            <p>Исходные значения хранятся отдельно от ваших правок</p>
          </div>
          {s.id !== 0 && (
            <>
              <a href={"/api/v1/imports/" + s.id + "/pdf"}>
                <Download /> PDF
              </a>
              <button onClick={remove} aria-label="Удалить выписку">
                <Trash2 />
              </button>
            </>
          )}
        </div>
        {filters.direction === "transfer" && (
          <p>
            Показаны обе стороны возможных переводов в пределах выбранных
            выписок. Совпадают суммы, даты отличаются не более чем на один день.
          </p>
        )}
        {error ? (
          <p role="alert">{error}</p>
        ) : (
          <table aria-busy={pending}>
            <thead>
              <tr>
                {[
                  "Дата",
                  "Операция",
                  "Категория",
                  "Тип",
                  "Сумма",
                  "Баланс",
                  "",
                ].map((x) => (
                  <th key={x}>{x}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.items.map((o) => {
                const n = o.source.amount_kopecks,
                  b = o.source.balance_kopecks;
                return (
                  <tr key={o.id} onClick={() => edit(o)}>
                    <td>{date(o.transaction_date)}</td>
                    <td>
                      <button>{o.effective.description}</button>
                      <div className="leg">
                        {o.account}
                        {o.peer && (
                          <em>
                            {" "}
                            · Возможный перевод {n < 0 ? "→" : "←"}{" "}
                            {o.peer.account}
                          </em>
                        )}
                      </div>
                    </td>
                    <td>
                      <span>
                        {names.get(o.effective.category_id ?? 0) ??
                          "Без категории"}
                      </span>
                    </td>
                    <td>{n > 0 ? "Поступление" : n ? "Расход" : "Нулевая"}</td>
                    <td className={n > 0 ? "credit" : n ? "debit" : ""}>
                      {money(n, true)}
                    </td>
                    <td>{b == null ? "—" : money(b)}</td>
                    <td>
                      <Ellipsis />
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
        {!pending && !error && !rows.total && (
          <p>Операций по этим условиям нет</p>
        )}
        {rows.total > 50 && (
          <div className="flex title">
            <button
              disabled={page === 1}
              onClick={() => filter({ page: String(page - 1) })}
            >
              Назад
            </button>
            {page} / {Math.ceil(rows.total / 50)}
            <button
              disabled={page * 50 >= rows.total}
              onClick={() => filter({ page: String(page + 1) })}
            >
              Далее
            </button>
          </div>
        )}
      </div>
      {op && (
        <Editor
          op={op}
          cats={cats}
          add={add}
          close={(saved) => {
            edit(null);
            if (saved)
              filter({ page: rows.items.length === 1 ? "1" : filters.page });
          }}
        />
      )}
    </>
  );
}
function Editor({
  op,
  cats,
  add,
  close,
}: Options & { op: Op; close: (saved: boolean) => void }) {
  const ref = useRef<HTMLDialogElement>(null),
    [v, set] = useState(op.effective),
    [name, type] = useState(""),
    [error, report] = useState(""),
    [busy, wait] = useState(false);
  useEffect(() => {
    const d = ref.current!;
    d.showModal();
    return () => d.close();
  }, []);
  function cancel() {
    if (
      !busy &&
      ((!name && JSON.stringify(v) === JSON.stringify(op.effective)) ||
        confirm("Закрыть без сохранения изменений?"))
    )
      close(false);
  }
  async function save() {
    wait(true);
    report("");
    try {
      let value = v;
      if (name.trim()) {
        const c = await api<Category>("categories", "POST", { name });
        add(c);
        value = { ...v, category_id: c.id };
        set(value);
        type("");
      }
      await api("operations/" + op.id + "/edit", "PUT", value);
      close(true);
    } catch (e) {
      report((e as Error).message);
      wait(false);
    }
  }
  return (
    <dialog
      ref={ref}
      aria-label="Операция"
      onCancel={(e) => {
        e.preventDefault();
        cancel();
      }}
      onClick={(e) => {
        if (
          e.target === ref.current &&
          e.clientX < ref.current.getBoundingClientRect().left
        )
          cancel();
      }}
    >
      <div className="flex">
        <h2>Операция</h2>
        <button aria-label="Закрыть" onClick={cancel}>
          <X />
        </button>
      </div>
      <h1>{money(op.source.amount_kopecks, true)}</h1>
      <p>
        Дата операции　{date(op.transaction_date)}
        <br />
        Обработка　{date(op.source.processed)} · Стр. {op.source.page_number}
      </p>
      <p>Счёт {op.account}</p>
      {op.peer && (
        <div className="pair">
          <b>Возможный перевод между счетами</b>
          <p>
            {op.source.amount_kopecks < 0
              ? op.account + " → " + op.peer.account
              : op.peer.account + " → " + op.account}
          </p>
          <p>
            Встречная операция · {date(op.peer.date)} ·{" "}
            {money(op.peer.amount, true)}
          </p>
          <p>
            Суммы совпадают, даты отличаются не более чем на один день. Это
            предположение.
          </p>
        </div>
      )}
      <small>Исходное описание</small>
      <p>{op.source.description}</p>
      <label>
        Описание
        <textarea
          value={v.description}
          onChange={(e) => set({ ...v, description: e.target.value })}
        />
      </label>
      <label>
        Категория
        <select
          disabled={!!name.trim()}
          value={v.category_id ?? ""}
          onChange={(e) =>
            set({ ...v, category_id: Number(e.target.value) || null })
          }
        >
          <option value="">Без категории</option>
          {cats.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
      </label>
      <label>
        Создать категорию при сохранении
        <input
          placeholder="Название новой категории"
          value={name}
          onChange={(e) => type(e.target.value)}
        />
      </label>
      <label>
        Заметка
        <textarea
          value={v.note}
          onChange={(e) => set({ ...v, note: e.target.value })}
        />
      </label>
      {error && <p role="alert">{error}</p>}
      <div className="flex">
        <button disabled={busy} onClick={cancel}>
          Отмена
        </button>
        <button
          disabled={busy || !v.description.trim()}
          className="primary"
          onClick={save}
        >
          Сохранить
        </button>
      </div>
    </dialog>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
