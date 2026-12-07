import { useState } from "react";
import { useFinApi } from "../api.js";
import { FREQUENCIES, RULE_KINDS, labelOf } from "../constants.js";
import { formatDate, isoDate } from "../dates.js";
import LedgerPage from "../ledger/LedgerPage.jsx";
import { useOptions } from "../ledger/useOptions.js";

/** Creates the entries of every rule that is due now (the dashboard also does this on load). */
function RunNow({ token, signOut, onDone }) {
  const api = useFinApi(token, signOut);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  async function run() {
    setBusy(true);
    try {
      const r = await api("recurring/run?today=" + isoDate(new Date()), "POST");
      setMessage(
        r.created === 0
          ? "Nothing is due."
          : `Created ${r.created} entr${r.created === 1 ? "y" : "ies"}.`,
      );
      onDone();
    } catch (e) {
      setMessage(e.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <p className="m-0 flex flex-wrap items-center gap-3 text-sm text-neutral-300">
      Due items become real entries when you open the dashboard, so a missed month is caught up.
      <button type="button" className="ghost-button" disabled={busy} onClick={run}>
        Create due entries now
      </button>
      {message && <span role="status">{message}</span>}
    </p>
  );
}

export default function RecurringPage({ token, signOut }) {
  const categories = useOptions(token, signOut, "categories");
  const sources = useOptions(token, signOut, "income-sources");
  const holdings = useOptions(token, signOut, "holdings");
  const accounts = useOptions(token, signOut, "accounts");
  const [refresh, setRefresh] = useState(0);

  const fields = [
    {
      name: "name",
      label: "Name",
      type: "text",
      required: true,
      max: 80,
      placeholder: "Rent, Netflix, SIP, Salary",
    },
    { name: "kind", label: "What is it", type: "select", required: true, options: RULE_KINDS },
    { name: "amount_minor", label: "Amount (₹)", type: "money", required: true },
    {
      name: "frequency",
      label: "Repeats",
      type: "select",
      required: true,
      options: FREQUENCIES,
      defaultValue: "monthly",
    },
    { name: "next_due_on", label: "Next due", type: "date", required: true },
    {
      name: "category_id",
      label: "Category (for expenses)",
      type: "select",
      numeric: true,
      options: categories.options,
    },
    {
      name: "source_id",
      label: "Source (for income)",
      type: "select",
      numeric: true,
      options: sources.options,
    },
    {
      name: "holding_id",
      label: "Investment (for a SIP)",
      type: "select",
      numeric: true,
      options: holdings.options,
    },
    {
      name: "account_id",
      label: "Account",
      type: "select",
      numeric: true,
      options: accounts.options,
      hint: "Optional. Moves this account's balance each time.",
    },
    {
      name: "active",
      label: "Active",
      type: "select",
      required: true,
      boolean: true,
      defaultValue: "true",
      options: [
        ["true", "Yes"],
        ["false", "Paused"],
      ],
    },
  ];
  return (
    <LedgerPage
      key={refresh}
      token={token}
      signOut={signOut}
      current="/dashboard/fintrack/recurring"
      title="Recurring"
      blurb="Things that repeat: rent, subscriptions, a monthly SIP, your salary."
      resource="recurring"
      noun="recurring item"
      fields={fields}
      dated={false}
      ready={categories.ready && sources.ready && holdings.ready && accounts.ready}
      notice={<RunNow token={token} signOut={signOut} onDone={() => setRefresh((n) => n + 1)} />}
      row={(r) => ({
        title: r.name + (r.active ? "" : " (paused)"),
        sub: [
          labelOf(RULE_KINDS, r.kind).split(" (")[0],
          labelOf(FREQUENCIES, r.frequency).toLowerCase(),
          "next " + formatDate(r.next_due_on),
          r.category_name || r.source_name || r.holding_name,
          r.account_name && "via " + r.account_name,
        ]
          .filter(Boolean)
          .join(" · "),
        amount: r.amount_minor,
      })}
      empty="Nothing recurring yet. Add rent, a subscription, a SIP or your salary."
    />
  );
}
