import { useEffect, useState } from "react";
import { motion } from "motion/react";
import Icon from "../../../shared/ui/Icon.jsx";
import GradientBackground from "../../../shared/ui/GradientBackground.jsx";
import MovingBorder from "../../../shared/ui/MovingBorder.jsx";
import { Link } from "../../../shared/router.jsx";
import { cn } from "../../../shared/ui/cn.js";

// Sidebar entries. `soon` ones are placeholders for features still to come.
const NAV = [
  { label: "Dashboard", href: "/dashboard", icon: "home", exact: true },
  { label: "Tasks", href: "/dashboard/tasks", icon: "tasks" },
  { label: "Calendar", icon: "calendar", href: "/dashboard/calendar" },
  { label: "FinTrack", icon: "wallet", href: "/dashboard/fintrack" },
  { label: "Chat Agent", icon: "chat", href: "/dashboard/chat" },
];

const today = new Date().toLocaleDateString(undefined, {
  weekday: "long",
  day: "numeric",
  month: "long",
});

/**
 * Layout for every signed-in page: fixed top navbar, a navigation sidebar that
 * expands on hover (and becomes a slide-in drawer on phones), and the page content.
 */
export default function AppShell({ path, signOut, children }) {
  const [hovered, setHovered] = useState(false); // desktop: pointer or focus inside the rail
  const [drawer, setDrawer] = useState(false); // phone: drawer open
  const wide = hovered || drawer;

  // Close the drawer whenever the page changes.
  useEffect(() => setDrawer(false), [path]);

  const isActive = (item) =>
    item.exact ? path.replace(/\/$/, "") === item.href : path.startsWith(item.href);

  return (
    <div className="app workspace-grid relative min-h-screen text-neutral-900">
      <GradientBackground />
      <div className="fixed inset-x-0 top-0 z-40 flex h-16 items-center gap-3 border-b border-white/10 bg-black px-4 backdrop-blur-xl sm:px-6">
        <button
          type="button"
          className="icon-button md:hidden"
          aria-label={drawer ? "Close menu" : "Open menu"}
          aria-expanded={drawer}
          onClick={() => setDrawer(!drawer)}
        >
          <Icon name={drawer ? "close" : "menu"} />
        </button>
        <a href="/" className="shrink-0">
          <img
            src="/selfops-logo.svg"
            width="118"
            alt="SelfOps home"
            className="rounded-md bg-white px-1.5 py-1"
          />
        </a>
        <span className="ml-3 hidden text-sm text-neutral-400 lg:inline">{today}</span>
        <div className="ml-auto flex items-center gap-2 sm:gap-3">
          <MovingBorder as={Link} href="/dashboard/tasks/new" className="text-sm font-semibold">
            <Icon name="plus" className="size-4" />
            New task
          </MovingBorder>
          <button
            type="button"
            className="ghost-button"
            aria-label="Sign out"
            onClick={() => signOut()}
          >
            <Icon name="logout" className="size-4" />
            <span className="hidden sm:inline">Sign out</span>
          </button>
        </div>
      </div>

      {drawer && (
        <button
          type="button"
          aria-label="Close menu"
          className="fixed inset-0 z-20 bg-black/60 backdrop-blur-sm md:hidden"
          onClick={() => setDrawer(false)}
        />
      )}

      <motion.aside
        aria-label="Main navigation"
        className={cn(
          "fixed left-3 top-[calc(50dvh+2rem)] z-30 max-h-[calc(100dvh-5.5rem)] -translate-y-1/2 overflow-x-hidden overflow-y-auto rounded-2xl bg-neutral-950/65 text-white shadow-md transition-transform duration-300 md:visible md:translate-x-0",
          drawer ? "visible translate-x-0" : "invisible -translate-x-[calc(100%+1rem)]",
        )}
        animate={{ width: wide ? 248 : 76 }}
        transition={{ type: "spring", stiffness: 420, damping: 38 }}
        onMouseEnter={() => setHovered(true)}
        onMouseLeave={() => setHovered(false)}
        onFocus={() => setHovered(true)}
        onBlur={(event) => !event.currentTarget.contains(event.relatedTarget) && setHovered(false)}
      >
        <nav className="flex flex-col gap-4 p-3" data-collapsed={!wide}>
          {NAV.map((item) => {
            const inner = (
              <>
                <Icon name={item.icon} className="size-5 shrink-0" />
                <span className={wide ? "whitespace-nowrap" : "sr-only"}>{item.label}</span>
                {item.soon && wide && (
                  <span className="ml-auto rounded-full bg-white/10 px-2 py-0.5 text-[0.65rem] font-semibold uppercase tracking-wide">
                    Soon
                  </span>
                )}
              </>
            );
            return item.soon ? (
              <span
                key={item.label}
                className="nav-item opacity-50"
                aria-disabled="true"
                title={item.label + " is coming soon"}
              >
                {inner}
              </span>
            ) : (
              <Link
                key={item.label}
                href={item.href}
                className="nav-item"
                aria-current={isActive(item) ? "page" : undefined}
              >
                {inner}
              </Link>
            );
          })}
        </nav>
      </motion.aside>

      <div className="relative z-10 px-4 pb-16 pt-24 sm:px-8 md:pl-[7rem]">
        <div className="mx-auto max-w-6xl">{children}</div>
      </div>
    </div>
  );
}
