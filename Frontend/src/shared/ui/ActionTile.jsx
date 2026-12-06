import { cn } from "./cn.js";

export default function ActionTile({ as: Tag = "div", className, children, ...props }) {
  return (
    <Tag
      {...props}
      className={cn(
        "group block raised-card rounded-2xl bg-neutral-900 p-5 text-left hover:border-candy focus-visible:outline-candy",
        className,
      )}
    >
      {children}
    </Tag>
  );
}
