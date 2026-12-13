import { useEffect, useRef, useState } from "react";
import { Link } from "../../shared/router.jsx";
import Icon from "../../shared/ui/Icon.jsx";
import Avatar from "./Avatar.jsx";
import { useAccount } from "./AccountContext.jsx";

/** The profile picture in the top bar and the menu it opens. */
export default function UserMenu({ path, signOut }) {
  const { user } = useAccount();
  const [open, setOpen] = useState(false);
  const box = useRef(null);

  // Close after navigating, on Escape, and on a click anywhere else.
  useEffect(() => setOpen(false), [path]);
  useEffect(() => {
    if (!open) return;
    const onKey = (e) => e.key === "Escape" && setOpen(false);
    const onClick = (e) => !box.current?.contains(e.target) && setOpen(false);
    document.addEventListener("keydown", onKey);
    document.addEventListener("mousedown", onClick);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("mousedown", onClick);
    };
  }, [open]);

  const item =
    "flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-sm font-medium text-white no-underline hover:bg-white/10";

  return (
    <div className="relative" ref={box}>
      <button
        type="button"
        className="!rounded-full !border-white/20 !bg-transparent !p-0.5"
        aria-label="Account menu"
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        <Avatar user={user} className="size-9 text-sm" />
      </button>
      {open && (
        <div
          role="menu"
          className="absolute right-0 top-12 z-50 w-72 rounded-2xl border border-white/15 bg-neutral-950 p-2 text-white shadow-xl"
        >
          <div className="flex items-center gap-3 border-b border-white/10 px-3 pb-3 pt-2">
            <Avatar user={user} className="size-11 text-base" />
            <div className="min-w-0">
              <p className="m-0 truncate text-sm font-semibold">{user?.name || "Your account"}</p>
              <p className="m-0 truncate text-xs text-neutral-400">{user?.email}</p>
            </div>
          </div>
          <div className="grid gap-0.5 pt-2">
            <Link href="/dashboard/profile" role="menuitem" className={item}>
              <Icon name="user" className="size-4" /> Profile
            </Link>
            <Link href="/dashboard/settings" role="menuitem" className={item}>
              <Icon name="settings" className="size-4" /> Settings
            </Link>
            {user?.role === "admin" && (
              <Link href="/dashboard/admin" role="menuitem" className={item}>
                <Icon name="users" className="size-4" /> Manage users
              </Link>
            )}
            <button
              type="button"
              role="menuitem"
              className={item + " !justify-start !border-0 !bg-transparent"}
              onClick={() => signOut()}
            >
              <Icon name="logout" className="size-4" /> Sign out
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
