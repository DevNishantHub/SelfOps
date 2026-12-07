import { useEffect, useMemo, useState } from "react";
import { motion } from "motion/react";
import { useSearchParams } from "../../../shared/router.jsx";
import { useQuery } from "../../../shared/useQuery.js";
import Icon from "../../../shared/ui/Icon.jsx";
import Modal from "../../../shared/ui/Modal.jsx";
import Swatch from "../../../shared/ui/Swatch.jsx";
import { useFinApi } from "../api.js";
import { isoDate } from "../dates.js";
import FinLayout from "../layout/FinLayout.jsx";
import { formatMoney } from "../money.js";
import EntryForm from "./EntryForm.jsx";

const PAGE_SIZE = 20;

/**
 * One FinTrack entry page: a list of records with add, edit and delete, and
 * (for dated records) a date range and one extra filter kept in the address bar.
 *
 * Props:
 *   current    the page's address, for the sub-navigation
 *   title, blurb
 *   resource   API collection, e.g. "expenses"
 *   noun       "expense": used in buttons and messages
 *   fields     the form's fields (see entryForm.js)
 *   fixed      values always sent with a new record and used as a list filter, e.g. { kind: "earned" }
 *   dated      show the date range filter (default true)
 *   filter     { param, label, options: [[value, label]] }: an extra list filter
 *   row(item)  how a record looks: { title, sub, amount?, amountNote?, color? }
 *   ready      false disables "Add" while the form's options are still loading
 *   notice     text shown above the list (hints, such as "create a category first")
 *   deleteNote extra sentence in the delete confirmation
 *   reassign   { label, options(item) -> [[id, label]], orphan?: label } adds a "move its
 *              entries to..." choice to the delete dialog (sent as ?reassign_to=, or
 *              ?uncategorize=true for the orphan choice). The user must choose one.
 *   rowActions(item, { reload, toast }) extra buttons shown on each row
 */
export default function LedgerPage({
  token,
  signOut,
  current,
  title,
  blurb,
  resource,
  noun,
  fields,
  fixed,
  dated = true,
  filter,
  row,
  ready = true,
  notice,
  deleteNote,
  empty,
  reassign,
  rowActions,
}) {
  const api = useFinApi(token, signOut);
  const [params, setParams] = useSearchParams();
  const [today] = useState(() => isoDate(new Date()));
  const [page, setPage] = useState(0);
  const [dialog, setDialog] = useState(null); // { item } while the form is open (item is undefined when adding)
  const [removing, setRemoving] = useState(null);
  const [removeError, setRemoveError] = useState("");
  const [moveTo, setMoveTo] = useState("");
  const [toast, setToast] = useState("");

  const from = dated ? params.get("from") || "" : "";
  const to = dated ? params.get("to") || "" : "";
  const extra = filter ? params.get(filter.param) || "" : "";
  const fixedKey = JSON.stringify(fixed ?? {});
  const filterParam = filter?.param;

  const query = useMemo(() => {
    const q = new URLSearchParams({ limit: PAGE_SIZE, offset: page * PAGE_SIZE });
    for (const [key, value] of Object.entries(JSON.parse(fixedKey))) q.set(key, value);
    if (from) q.set("from", from);
    if (to) q.set("to", to);
    if (extra && filterParam) q.set(filterParam, extra);
    return q.toString();
  }, [fixedKey, from, to, extra, filterParam, page]);

  const list = useQuery(
    (signal) => api.paged(`${resource}?${query}`, signal),
    [api, resource, query],
  );
  const pages = Math.max(1, Math.ceil((list.data?.total ?? 0) / PAGE_SIZE));

  // Deleting the last row of the last page leaves the page past the end.
  useEffect(() => {
    if (list.data && page >= pages) setPage(pages - 1);
  }, [list.data, page, pages]);

  // Hide the confirmation message after a moment.
  useEffect(() => {
    if (!toast) return;
    const timer = setTimeout(() => setToast(""), 3000);
    return () => clearTimeout(timer);
  }, [toast]);

  const filtered = !!(from || to || extra);
  function changeFilter(next) {
    setPage(0);
    setParams(next);
  }

  async function save(body) {
    const item = dialog.item;
    await api(
      item ? `${resource}/${item.id}` : resource,
      item ? "PATCH" : "POST",
      item ? { original: item, changes: body } : body,
    );
    setDialog(null);
    setToast(item ? "Changes saved." : "Added.");
    list.reload();
  }

  async function remove() {
    setRemoveError("");
    if (reassign && !moveTo) {
      setRemoveError("Choose where its entries should go.");
      return;
    }
    try {
      const q = !reassign
        ? ""
        : moveTo === "orphan"
          ? "?uncategorize=true"
          : "?reassign_to=" + encodeURIComponent(moveTo);
      await api(`${resource}/${removing.id}${q}`, "DELETE");
      setRemoving(null);
      setToast("Deleted.");
      list.reload();
    } catch (e) {
      setRemoveError(e.message);
    }
  }

  const total = list.data?.total ?? 0;
  return (
    <FinLayout
      title={title}
      current={current}
      actions={
        <button type="button" className="primary" disabled={!ready} onClick={() => setDialog({})}>
          <Icon name="plus" className="size-4" />
          Add {noun}
        </button>
      }
    >
      {blurb && <p className="m-0 max-w-prose leading-relaxed text-neutral-300">{blurb}</p>}
      {notice}

      {(dated || filter) && (
        <div
          className="flex flex-wrap items-end gap-3 rounded-xl border border-neutral-700 bg-neutral-900 p-4"
          role="search"
          aria-label={"Filter " + title.toLowerCase()}
        >
          {dated && (
            <>
              <label className="grid gap-1 text-sm text-neutral-400">
                From
                <input
                  type="date"
                  value={from}
                  max={to || undefined}
                  onChange={(e) => changeFilter({ from: e.target.value })}
                />
              </label>
              <label className="grid gap-1 text-sm text-neutral-400">
                To
                <input
                  type="date"
                  value={to}
                  min={from || undefined}
                  onChange={(e) => changeFilter({ to: e.target.value })}
                />
              </label>
            </>
          )}
          {filter && (
            <label className="grid gap-1 text-sm text-neutral-400">
              {filter.label}
              <select
                value={extra}
                onChange={(e) => changeFilter({ [filter.param]: e.target.value })}
              >
                <option value="">All</option>
                {filter.options.map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
          )}
          {filtered && (
            <button
              type="button"
              className="ghost-button"
              onClick={() =>
                changeFilter({ from: "", to: "", ...(filter && { [filter.param]: "" }) })
              }
            >
              Clear filters
            </button>
          )}
        </div>
      )}

      {list.error && (
        <p role="alert" className="rounded-xl border border-candy/40 bg-candy/10 px-4 py-3">
          {list.error}{" "}
          <button type="button" className="ghost-button ml-2" onClick={list.reload}>
            Try again
          </button>
        </p>
      )}

      {!list.data ? (
        !list.error && (
          <p role="status" className="m-0">
            Loading…
          </p>
        )
      ) : list.data.items.length === 0 ? (
        <div className="empty raised-card rounded-2xl bg-neutral-900 px-6 py-10">
          <p className="m-0 text-lg font-semibold text-white">
            {filtered ? "Nothing matches these filters." : (empty ?? `No ${noun} entries yet.`)}
          </p>
          {!filtered && ready && (
            <button type="button" className="primary mt-4" onClick={() => setDialog({})}>
              <Icon name="plus" className="size-4" />
              Add {noun}
            </button>
          )}
        </div>
      ) : (
        <section
          aria-label={title}
          className="overflow-hidden raised-card rounded-2xl bg-neutral-900"
        >
          <ul className="m-0 list-none divide-y divide-white/10 p-0">
            {list.data.items.map((item) => {
              const r = row(item);
              return (
                <li key={item.id} className="flex items-center gap-3 px-4 py-3 sm:px-5">
                  {r.color !== undefined && <Swatch color={r.color} />}
                  <div className="min-w-0 flex-1">
                    <p className="m-0 truncate font-medium">{r.title}</p>
                    {r.sub && <p className="m-0 truncate text-sm text-neutral-400">{r.sub}</p>}
                  </div>
                  {r.amount !== undefined && (
                    <div className="text-right">
                      <p className="m-0 font-semibold tabular-nums">{formatMoney(r.amount)}</p>
                      {r.amountNote && (
                        <p className="m-0 text-xs text-neutral-400">{r.amountNote}</p>
                      )}
                    </div>
                  )}
                  {rowActions?.(item, { reload: list.reload, toast: setToast })}
                  <button
                    type="button"
                    className="icon-button"
                    aria-label={`Edit ${r.title}`}
                    onClick={() => setDialog({ item })}
                  >
                    <Icon name="edit" className="size-4" />
                  </button>
                  <button
                    type="button"
                    className="icon-button"
                    aria-label={`Delete ${r.title}`}
                    onClick={() => {
                      setRemoveError("");
                      setMoveTo("");
                      setRemoving(item);
                    }}
                  >
                    <Icon name="trash" className="size-4" />
                  </button>
                </li>
              );
            })}
          </ul>
        </section>
      )}

      {list.data && (
        <nav className="controls" aria-label={title + " pages"}>
          <span className="text-sm text-neutral-400">
            {total} {total === 1 ? "entry" : "entries"}
          </span>
          {pages > 1 && (
            <>
              <button type="button" disabled={page === 0} onClick={() => setPage(page - 1)}>
                Previous
              </button>
              <span aria-live="polite">
                Page {page + 1} of {pages}
              </span>
              <button type="button" disabled={page + 1 >= pages} onClick={() => setPage(page + 1)}>
                Next
              </button>
            </>
          )}
        </nav>
      )}

      <Modal
        open={!!dialog}
        onClose={() => setDialog(null)}
        title={dialog?.item ? `Edit ${noun}` : `Add ${noun}`}
      >
        {dialog && (
          <>
            <h2 className="mt-0">{dialog.item ? `Edit ${noun}` : `Add ${noun}`}</h2>
            <EntryForm
              fields={fields}
              item={dialog.item}
              fixed={fixed}
              today={today}
              submitLabel={dialog.item ? "Save changes" : `Add ${noun}`}
              onSubmit={save}
              onCancel={() => setDialog(null)}
            />
          </>
        )}
      </Modal>

      <Modal open={!!removing} onClose={() => setRemoving(null)} title={`Delete ${noun}?`}>
        {removing && (
          <>
            <h2 className="mt-0">Delete {noun}?</h2>
            <p>
              “{row(removing).title}” will be permanently deleted. {deleteNote}
            </p>
            {reassign && (
              <label className="grid gap-1 text-sm text-neutral-300">
                {reassign.label}
                <select value={moveTo} onChange={(e) => setMoveTo(e.target.value)}>
                  <option value="">Choose…</option>
                  {reassign
                    .options(removing)
                    .filter(([value]) => String(value) !== String(removing.id))
                    .map(([value, label]) => (
                      <option key={value} value={value}>
                        {label}
                      </option>
                    ))}
                  {reassign.orphan && <option value="orphan">{reassign.orphan}</option>}
                </select>
              </label>
            )}
            {removeError && <p role="alert">{removeError}</p>}
            <div className="form-actions">
              <button type="button" autoFocus onClick={() => setRemoving(null)}>
                Cancel
              </button>
              <button type="button" className="primary" onClick={remove}>
                Delete
              </button>
            </div>
          </>
        )}
      </Modal>

      {toast && (
        <motion.p
          role="status"
          initial={{ opacity: 0, y: 16 }}
          animate={{ opacity: 1, y: 0 }}
          className="fixed bottom-6 left-1/2 z-50 -translate-x-1/2 rounded-full border border-white/15 bg-neutral-900 px-5 py-2.5 text-sm font-medium text-white shadow-lg"
        >
          {toast}
        </motion.p>
      )}
    </FinLayout>
  );
}
