import { useCallback, useState } from "react";
import { useQuery } from "../../shared/useQuery.js";
import Icon from "../../shared/ui/Icon.jsx";
import Modal from "../../shared/ui/Modal.jsx";
import { useAccount } from "./AccountContext.jsx";
import Avatar from "./Avatar.jsx";
import Page, { when } from "./Page.jsx";
import { useAccountApi } from "./api.js";

export default function AdminPage({ token, signOut }) {
  const api = useAccountApi(token, signOut);
  const { user } = useAccount();
  const isAdmin = user?.role === "admin";
  const load = useCallback(
    (signal) => (isAdmin ? api.users(signal) : Promise.resolve([])),
    [api, isAdmin],
  );
  const { data, error, loading, reload } = useQuery(load, [load]);
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const [removing, setRemoving] = useState(null);

  if (!user) {
    return (
      <Page title="Manage users">
        <p className="m-0 text-neutral-400">Loading…</p>
      </Page>
    );
  }
  if (!isAdmin) {
    return (
      <Page title="Manage users">
        <p role="alert" className="m-0 text-neutral-300">
          Only the admin can manage who has access.
        </p>
      </Page>
    );
  }

  async function act(action) {
    setBusy(true);
    setProblem("");
    try {
      await action();
      reload();
      return true;
    } catch (e) {
      if (e.name !== "SignedOut") setProblem(e.message);
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function add(event) {
    event.preventDefault();
    if (await act(() => api.addUser(email.trim()))) setEmail("");
  }

  const people = data ?? [];
  return (
    <Page
      title="Manage users"
      blurb="Only the Gmail addresses listed here can sign in. Everyone sees just their own data."
    >
      <form onSubmit={add} className="flex flex-wrap items-end gap-3">
        <label htmlFor="new-user" className="!my-0 min-w-64 flex-1 !normal-case">
          Give access to a Gmail address
          <input
            id="new-user"
            type="email"
            required
            value={email}
            placeholder="name@gmail.com"
            autoComplete="off"
            onChange={(e) => setEmail(e.target.value)}
          />
        </label>
        <button className="primary" disabled={busy || !email.trim()}>
          <Icon name="plus" className="size-4" /> Add user
        </button>
      </form>
      <p className="m-0 text-xs text-neutral-400">
        Type it exactly as the Google account is registered. They then sign in with Google as usual.
      </p>

      {(problem || error) && (
        <p role="alert" className="m-0 text-sm text-red-400">
          {problem || error}
        </p>
      )}

      <ul
        className="m-0 grid list-none gap-2 p-0"
        aria-label="People with access"
        aria-busy={loading}
      >
        {people.map((p) => (
          <li
            key={p.id}
            className="flex flex-wrap items-center gap-3 rounded-xl border border-white/10 p-3"
          >
            <Avatar user={p} className="size-10 text-sm" />
            <div className="min-w-0 flex-1">
              <p className="m-0 truncate font-medium">
                {p.name || p.email}
                {p.role === "admin" && (
                  <span className="ml-2 rounded-full bg-white/15 px-2 py-0.5 text-xs">Admin</span>
                )}
                {p.role !== "admin" && !p.active && (
                  <span className="ml-2 rounded-full bg-red-500/20 px-2 py-0.5 text-xs text-red-300">
                    Disabled
                  </span>
                )}
              </p>
              <p className="m-0 truncate text-xs text-neutral-400">
                {p.name ? p.email + " · " : ""}Last sign-in: {when(p.last_login)}
              </p>
            </div>
            {p.role !== "admin" && (
              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => act(() => api.setActive(p.id, !p.active))}
                >
                  {p.active ? "Disable" : "Enable"}
                </button>
                <button
                  type="button"
                  disabled={busy}
                  aria-label={"Remove " + p.email}
                  onClick={() => setRemoving(p)}
                >
                  <Icon name="trash" className="size-4" />
                </button>
              </div>
            )}
          </li>
        ))}
        {!loading && people.length === 0 && <li className="empty">No users yet.</li>}
      </ul>

      <Modal open={!!removing} onClose={() => setRemoving(null)} title="Remove user">
        <h2 className="m-0 text-lg font-semibold">Remove {removing?.email}?</h2>
        <p className="text-sm text-neutral-300">
          They lose access and everything they saved (tasks, categories, accounts and money records)
          is deleted for good. To keep their data, use Disable instead.
        </p>
        <div className="flex justify-end gap-2">
          <button type="button" onClick={() => setRemoving(null)}>
            Cancel
          </button>
          <button
            type="button"
            className="primary"
            disabled={busy}
            onClick={async () => {
              const target = removing;
              setRemoving(null);
              await act(() => api.removeUser(target.id));
            }}
          >
            Remove and delete data
          </button>
        </div>
      </Modal>
    </Page>
  );
}
