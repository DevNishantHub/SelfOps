import { cn } from "../../shared/ui/cn.js";
import { initialsOf } from "./avatar.js";

/** A round profile picture, or the person's initials when there is none. */
export default function Avatar({ user, className = "size-9 text-sm" }) {
  return user?.avatar ? (
    <img src={user.avatar} alt="" className={cn("shrink-0 rounded-full object-cover", className)} />
  ) : (
    <span
      aria-hidden="true"
      className={cn(
        "inline-flex shrink-0 items-center justify-center rounded-full bg-neutral-700 font-semibold text-white",
        className,
      )}
    >
      {user ? initialsOf(user) : ""}
    </span>
  );
}
