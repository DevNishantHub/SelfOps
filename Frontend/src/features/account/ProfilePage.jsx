import { useRef, useState } from "react";
import Icon from "../../shared/ui/Icon.jsx";
import { useAccount } from "./AccountContext.jsx";
import Avatar from "./Avatar.jsx";
import Page from "./Page.jsx";
import { useAccountApi } from "./api.js";
import { squareJpeg } from "./avatar.js";

export default function ProfilePage({ token, signOut }) {
  const api = useAccountApi(token, signOut);
  const { user, setUser, error: loadError } = useAccount();
  const [name, setName] = useState(null); // null = untouched, show the saved name
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState({ text: "", bad: false });
  const picker = useRef(null);

  if (!user) {
    return (
      <Page title="Profile">
        <p className="m-0 text-neutral-400">{loadError || "Loading…"}</p>
      </Page>
    );
  }

  const shown = name ?? user.name;
  const say = (text, bad = false) => setMessage({ text, bad });

  async function run(action, done) {
    setBusy(true);
    say("");
    try {
      setUser(await action());
      say(done);
    } catch (e) {
      if (e.name !== "SignedOut") say(e.message, true);
    } finally {
      setBusy(false);
    }
  }

  async function pick(event) {
    const file = event.target.files?.[0];
    event.target.value = ""; // allow choosing the same file again
    if (!file) return;
    await run(async () => api.setAvatar(await squareJpeg(file)), "Photo updated.");
  }

  async function saveName(event) {
    event.preventDefault();
    await run(() => api.saveName(shown.trim()), "Name saved.");
    setName(null);
  }

  return (
    <Page title="Profile" blurb="How you appear in SelfOps. Only you can see your photo and name.">
      <section className="flex flex-wrap items-center gap-5" aria-label="Photo">
        <Avatar user={user} className="size-24 text-3xl" />
        <div className="grid gap-2">
          <div className="flex flex-wrap gap-2">
            <button type="button" disabled={busy} onClick={() => picker.current.click()}>
              <Icon name="camera" className="size-4" />
              {user.avatar ? "Change photo" : "Add photo"}
            </button>
            {user.avatar && (
              <button
                type="button"
                disabled={busy}
                onClick={() => run(() => api.removeAvatar(), "Photo removed.")}
              >
                Remove
              </button>
            )}
          </div>
          <p className="m-0 text-xs text-neutral-400">
            PNG, JPEG, WebP or GIF. It is cropped to a square and shrunk for you.
          </p>
          <input
            ref={picker}
            type="file"
            accept="image/png,image/jpeg,image/webp,image/gif"
            className="sr-only"
            aria-label="Choose a profile photo"
            onChange={pick}
          />
        </div>
      </section>

      <form onSubmit={saveName} className="grid max-w-md gap-1">
        <label htmlFor="display-name" className="!normal-case">
          Display name
          <input
            id="display-name"
            value={shown}
            maxLength={80}
            placeholder="Your name"
            autoComplete="name"
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <div>
          <button className="primary" disabled={busy || shown.trim() === user.name}>
            Save name
          </button>
        </div>
      </form>

      <dl className="m-0 grid max-w-md gap-3 text-sm">
        <div>
          <dt className="text-neutral-400">Google account</dt>
          <dd className="m-0 break-all">{user.email}</dd>
        </div>
        <div>
          <dt className="text-neutral-400">Role</dt>
          <dd className="m-0">{user.role === "admin" ? "Admin" : "Member"}</dd>
        </div>
      </dl>

      <p
        role={message.bad ? "alert" : "status"}
        className={"m-0 min-h-5 text-sm " + (message.bad ? "text-red-400" : "text-emerald-400")}
      >
        {message.text}
      </p>
    </Page>
  );
}
