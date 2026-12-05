import { cn } from "./cn.js";

/**
 * Button or link with a light that travels around its border (the "moving
 * border" pattern). The animation lives in workspace.css (.moving-border).
 */
export default function MovingBorder({ as: Tag = "button", className, children, ...props }) {
  return (
    <Tag {...props} className={cn("moving-border", className)}>
      <span>{children}</span>
    </Tag>
  );
}
