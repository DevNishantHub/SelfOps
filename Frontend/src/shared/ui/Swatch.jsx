/** The small color dot shown next to a category. "No color" is a hollow ring. */
export default function Swatch({ color }) {
  return <i className="swatch" style={{ background: color || "transparent" }} aria-hidden="true" />;
}
