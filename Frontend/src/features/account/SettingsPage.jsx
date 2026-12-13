import { Link } from "../../shared/router.jsx";
import Icon from "../../shared/ui/Icon.jsx";
import { useAccount } from "./AccountContext.jsx";
import Avatar from "./Avatar.jsx";
import Page, { when } from "./Page.jsx";

export default function SettingsPage({ signOut }) {
  const { user, error } = useAccount();
  if (!user) {
    return (
      <Page title="Settings">
        <p className="m-0 text-neutral-400">{error || "Loading…"}</p>
      </Page>
    );
  }
  return (
    <Page title="Settings" blurb="Your account, your sign-in and your data.">
      <section className="grid gap-3 rounded-xl border border-white/10 p-4" aria-label="Account">
        <h2 className="m-0 text-base font-semibold">Account</h2>
        <div className="flex items-center gap-3">
          <Avatar user={user} className="size-12 text-lg" />
          <div className="min-w-0">
            <p className="m-0 font-medium">{user.name || "No name set"}</p>
            <p className="m-0 break-all text-sm text-neutral-400">{user.email}</p>
          </div>
        </div>
        <dl className="m-0 grid gap-2 text-sm sm:grid-cols-2">
          <div>
            <dt className="text-neutral-400">Role</dt>
            <dd className="m-0">{user.role === "admin" ? "Admin" : "Member"}</dd>
          </div>
          <div>
            <dt className="text-neutral-400">Member since</dt>
            <dd className="m-0">{when(user.created_at)}</dd>
          </div>
          <div>
            <dt className="text-neutral-400">Last sign-in</dt>
            <dd className="m-0">{when(user.last_login)}</dd>
          </div>
        </dl>
        <div>
          <Link href="/dashboard/profile" className="button">
            <Icon name="edit" className="size-4" /> Edit profile
          </Link>
        </div>
      </section>

      <section className="grid gap-3 rounded-xl border border-white/10 p-4" aria-label="Privacy">
        <h2 className="m-0 text-base font-semibold">Your data</h2>
        <p className="m-0 text-sm text-neutral-300">
          Your tasks, categories, accounts and every money record belong to this account alone.
          Nobody else who signs in to SelfOps can see or change them
          {user.role === "admin" ? ", and that includes you when signed in as someone else" : ""}.
        </p>
      </section>

      <section className="grid gap-3 rounded-xl border border-white/10 p-4" aria-label="Sign-in">
        <h2 className="m-0 text-base font-semibold">Sign-in</h2>
        <p className="m-0 text-sm text-neutral-300">
          You sign in with Google. A session lasts up to 12 hours, then Google asks again. Signing
          out ends this session right away.
        </p>
        <div>
          <button type="button" className="primary" onClick={() => signOut()}>
            <Icon name="logout" className="size-4" /> Sign out
          </button>
        </div>
      </section>

      {user.role === "admin" && (
        <section className="grid gap-3 rounded-xl border border-white/10 p-4" aria-label="Admin">
          <h2 className="m-0 text-base font-semibold">Admin</h2>
          <p className="m-0 text-sm text-neutral-300">Choose who is allowed to sign in.</p>
          <div>
            <Link href="/dashboard/admin" className="button">
              <Icon name="users" className="size-4" /> Manage users
            </Link>
          </div>
        </section>
      )}
    </Page>
  );
}
