import { useState } from "react";
import { useQuery } from "../../shared/useQuery.js";
import EntryForm from "../fintrack/ledger/EntryForm.jsx";
import { formatMoney } from "../fintrack/money.js";
import {
  ACCOUNT_KINDS,
  TXN_KINDS,
  RULE_KINDS,
  SOURCE_KINDS,
  FREQUENCIES,
  INVESTMENT_TYPES,
} from "../fintrack/constants.js";

const fieldsByCollection = {
  expenses: "category amount spent_on account note",
  income: "kind source amount received_on account holding category note",
  transfers: "from_account to_account amount transferred_on note",
  savings: "account from_account amount saved_on note",
  investments: "holding kind account amount txn_on note",
  holdings: "name type current_value interest_rate_bp maturity_date note",
  accounts: "name kind opening_balance",
  recurring: "name kind amount frequency next_due_on active account category source holding",
  categories: "name color",
  "income-sources": "name kind",
  budgets: "category amount",
};
const refs = {
  account: "accounts",
  from_account: "accounts",
  to_account: "accounts",
  source: "income-sources",
  category: "categories",
  holding: "holdings",
};
const kinds = {
  accounts: ACCOUNT_KINDS,
  investments: TXN_KINDS,
  recurring: RULE_KINDS,
  "income-sources": SOURCE_KINDS,
  income: [...SOURCE_KINDS, ["return", "Return"], ["refund", "Refund"]],
};
const card = "raised-card w-full max-w-xl rounded-xl p-4 space-y-3";
function describe(r) {
  return (
    [
      r.name,
      r.kind,
      r.type,
      r.frequency,
      typeof r.active === "boolean" && (r.active ? "Active" : "Paused"),
      r.current_value_minor != null && "Value " + formatMoney(r.current_value_minor),
      r.interest_rate_bp != null && "Interest " + r.interest_rate_bp / 100 + "%",
      r.maturity_date,
      r.color,
      r.opening_balance_minor != null && "Opening " + formatMoney(r.opening_balance_minor),
      r.category_name,
      r.source_name,
      r.holding_name,
      r.from_account_name,
      r.to_account_name,
      r.account_name,
      r.spent_on ?? r.received_on ?? r.transferred_on ?? r.txn_on ?? r.saved_on ?? r.next_due_on,
      r.note,
      r.amount_minor != null && formatMoney(r.amount_minor),
    ]
      .filter(Boolean)
      .join(" · ") || "Record " + r.id
  );
}
export function MoneyConfirmation({ money }) {
  return (
    <div className={card} role="status">
      <strong>Saved to {money.collection}</strong>
      <div>{describe(money.record)}</div>
      {money.balances?.map((a) => (
        <div key={a.id}>
          {a.name} {a.liability ? (a.balance_minor > 0 ? "credit" : "owed") : "balance"} ·{" "}
          {formatMoney(a.liability ? Math.abs(a.balance_minor) : a.balance_minor)}
        </div>
      ))}
      {money.drift_minor != null && (
        <div>Reconciliation difference · {formatMoney(money.drift_minor)}</div>
      )}
      {money.balance_warning}
    </div>
  );
}
function Summary({ m }) {
  const money = (v) => formatMoney(Math.round(v * 100));
  return (
    <section aria-label="Money summary" className={card}>
      <h3>Money summary · {m.period}</h3>
      <dl>
        {[
          ["Income", money(m.income)],
          ["Spending", money(m.spending)],
          ["Savings rate", m.savings_rate_percent == null ? "—" : m.savings_rate_percent + "%"],
          ["Current net worth", money(m.net_worth)],
        ].map(([k, v]) => (
          <div key={k} className="flex justify-between">
            <dt>{k}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
      {m.spending_by_category?.map((c) => (
        <div key={c.category}>
          {c.category} · {money(c.spent)}{" "}
          <progress
            aria-label={c.category + " spending"}
            value={Math.max(0, c.spent)}
            max={Math.max(1, ...m.spending_by_category.map((x) => x.spent))}
          />
        </div>
      ))}
      {m.budgets_this_month?.map((b) => (
        <div key={b.category}>
          {b.category} budget this month · {money(b.spent_this_month)} / {money(b.budget)}{" "}
          <progress
            aria-label={b.category + " budget"}
            value={Math.max(0, b.spent_this_month)}
            max={Math.max(b.budget, 1)}
          />
        </div>
      ))}
    </section>
  );
}
function ReconcilePreview({ requestKey, m, api, onSaved, onConflict }) {
  const [state, setState] = useState({ busy: false, error: "" });
  const [dismissed, setDismissed] = useState(false);
  const a = m.account;
  // Direction matters for cards and loans: owing 5,000 and being 5,000 in credit
  // are opposite balances. Books: positive = credit. Typed amount: positive = owed.
  const direction = (v, positiveWord, negativeWord) =>
    v === 0
      ? formatMoney(0)
      : (v > 0 ? positiveWord : negativeWord) + " " + formatMoney(Math.abs(v));
  const booksText = a.liability
    ? direction(a.balance_minor, "credit", "owed")
    : formatMoney(a.balance_minor);
  const enteredText = a.liability
    ? direction(m.entered_minor, "owed", "credit")
    : formatMoney(m.entered_minor);
  if (dismissed)
    return (
      <section className={card}>
        <p>Reconciliation dismissed. Nothing was changed.</p>
      </section>
    );
  async function confirm() {
    setState({ busy: true, error: "" });
    try {
      const r = await api(
        "/fintrack/accounts/" + a.id + "/reconcile",
        "POST",
        { balance_minor: m.entered_minor, checked_on: m.checked_on },
        undefined,
        requestKey ? { "Idempotency-Key": requestKey } : undefined,
      );
      onSaved({
        collection: "accounts",
        record: r.account,
        balances: [r.account],
        drift_minor: r.drift_minor,
      });
    } catch (e) {
      if (e.status === 409) onConflict?.();
      setState({ busy: false, error: e.message });
    }
  }
  return (
    <section className={card} aria-label="Reconcile account">
      <h3>Reconcile · {a.name}</h3>
      <div>Books show · {booksText}</div>
      <div>
        You entered · {enteredText} on {m.checked_on}
      </div>
      <p>
        Confirming moves this account&apos;s opening balance so the books match. Nothing has been
        changed yet.
      </p>
      {state.error && <p role="alert">{state.error}</p>}
      <div className="flex gap-2">
        <button type="button" disabled={state.busy} onClick={confirm}>
          Confirm
        </button>
        <button type="button" disabled={state.busy} onClick={() => setDismissed(true)}>
          Dismiss
        </button>
      </div>
    </section>
  );
}
function Editor({ requestKey, onConflict, api, collection, record, onSaved, onCancel }) {
  const keys = fieldsByCollection[collection].split(" ");
  const query = useQuery(
    async (signal) => {
      const options = {};
      await Promise.all(
        [...new Set(keys.map((k) => refs[k]).filter(Boolean))].map(async (ref) => {
          let rows = [];
          for (;;) {
            const page = await api(
              "/fintrack/" + ref + "?limit=200&offset=" + rows.length,
              "GET",
              undefined,
              signal,
            );
            rows = rows.concat(page);
            if (page.length < 200) break;
          }
          options[ref] = rows.map((r) => [r.id, r.name]);
        }),
      );
      const item = record.id
        ? await api("/fintrack/" + collection + "/" + record.id, "GET", undefined, signal)
        : record;
      return { options, item };
    },
    [api, collection, record.id],
  );
  if (query.error)
    return (
      <p role="alert">
        {query.error} <button onClick={query.reload}>Retry</button>
      </p>
    );
  if (!query.data) return <p>Loading entry…</p>;
  const fields = keys.map((k) => {
    let label = k.replaceAll("_", " ");
    label = label[0].toUpperCase() + label.slice(1);
    if (refs[k])
      return {
        name: k + "_id",
        label,
        type: "select",
        numeric: true,
        options: query.data.options[refs[k]],
        requiredWhen: (values) =>
          (collection === "income" &&
            { earned: "source", other: "source", return: "holding", refund: "category" }[
              values.kind
            ] === k) ||
          (collection === "recurring" &&
            { expense: "category", income: "source", investment: "holding" }[values.kind] === k),
        required:
          (collection === "savings" && k === "account") ||
          ((collection === "expenses" || collection === "budgets") && k === "category") ||
          collection === "transfers" ||
          (collection === "investments" && k === "holding"),
      };
    if (["amount", "opening_balance", "current_value"].includes(k))
      return {
        name: k + "_minor",
        label: label + " (₹)",
        type: "money",
        required: k === "amount",
        allowZero: k !== "amount",
        signed: k === "opening_balance",
      };
    const options =
      k === "kind"
        ? kinds[collection]
        : k === "type"
          ? INVESTMENT_TYPES
          : k === "frequency"
            ? FREQUENCIES
            : k === "active"
              ? [
                  ["true", "Active"],
                  ["false", "Paused"],
                ]
              : null;
    if (options)
      return { name: k, label, type: "select", options, boolean: k === "active", required: true };
    if (k === "interest_rate_bp") return { name: k, label: "Interest rate (%)", type: "percent" };
    return {
      name: k,
      label,
      type:
        k.endsWith("_on") || k === "maturity_date"
          ? "date"
          : k === "color"
            ? "color"
            : k === "note"
              ? "textarea"
              : "text",
      required: k === "name" || k.endsWith("_on"),
    };
  });
  async function submit(body) {
    const path = "/fintrack/" + collection;
    let saved;
    try {
      saved = await api(
        record.id ? path + "/" + record.id : path,
        record.id ? "PATCH" : collection === "budgets" ? "PUT" : "POST",
        record.id ? { original: query.data.item, changes: body } : body,
        ...(!record.id && requestKey ? [undefined, { "Idempotency-Key": requestKey }] : []),
      );
    } catch (e) {
      // 409 = the server cannot tell whether the first try saved. The error tells
      // the user to check; the next Save then uses a fresh key.
      if (e.status === 409) onConflict?.();
      throw e;
    }
    const ids = [
      ...new Set(
        [query.data.item, saved]
          .flatMap((r) => [r.account_id, r.from_account_id, r.to_account_id])
          .filter(Boolean),
      ),
    ];
    const balances = collection === "accounts" ? [saved] : [];
    let balance_warning;
    for (const id of ids) {
      try {
        balances.push(await api("/fintrack/accounts/" + id));
      } catch {
        balance_warning = "Record saved. Balance refresh unavailable.";
      }
    }
    onSaved({ collection, record: saved, balances, balance_warning });
  }
  return (
    <EntryForm
      fields={fields}
      item={query.data.item}
      submitLabel="Save"
      onSubmit={submit}
      onCancel={onCancel}
    />
  );
}
export default function MoneyWidget({ requestKey, widget, api, onSaved, expired = false }) {
  const m = widget.money;
  const [attempt, setAttempt] = useState(0);
  const key = requestKey ? requestKey + (attempt ? "-r" + attempt : "") : undefined;
  const conflict = () => setAttempt((n) => n + 1);
  const [editing, setEditing] = useState(null);
  const [draftOpen, setDraftOpen] = useState(true);
  if (widget.kind === "finance_summary") return <Summary m={m} />;
  if (widget.kind === "money_saved") return <MoneyConfirmation money={m} />;
  if (expired && (widget.kind === "draft_entry" || widget.kind === "reconcile_preview"))
    return (
      <section className={card}>
        <p>This card is too old to save safely. Ask again to get a fresh one.</p>
      </section>
    );
  if (widget.kind === "reconcile_preview")
    return (
      <ReconcilePreview requestKey={key} onConflict={conflict} m={m} api={api} onSaved={onSaved} />
    );
  if (!fieldsByCollection[m.collection]) return null;
  const editor = (r) => (
    <Editor
      requestKey={key}
      onConflict={conflict}
      key={r.id}
      api={api}
      collection={m.collection}
      record={r}
      onSaved={(v) => {
        setEditing(null);
        onSaved(v);
      }}
      onCancel={() => {
        setEditing(null);
        setDraftOpen(false);
      }}
    />
  );
  if (widget.kind === "draft_entry")
    return (
      <section className={card}>
        <h3>Draft · {m.collection}</h3>
        {draftOpen ? (
          editor(m.record)
        ) : (
          <button onClick={() => setDraftOpen(true)}>Edit draft</button>
        )}
      </section>
    );
  return (
    <section className={card}>
      <h3>
        {m.collection} · {m.total} matching
      </h3>
      {m.confirmation && <MoneyConfirmation money={m.confirmation} />}
      {m.expired && <p>Records are not kept after a reload. Ask again to see them.</p>}
      {(m.records ?? []).map((r) => (
        <div key={r.id}>
          {describe(r)}{" "}
          {editing === r.id ? editor(r) : <button onClick={() => setEditing(r.id)}>Edit</button>}
        </div>
      ))}
    </section>
  );
}
