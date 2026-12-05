import { Link } from "../shared/router.jsx";

/** Shown for unknown addresses, inside or outside the signed-in app. */
export default function NotFound({ inApp }) {
  return (
    <main className="form-page">
      <div className="page-heading">
        <h1>
          Page not found<span>.</span>
        </h1>
      </div>
      <p>We couldn’t find anything at this address.</p>
      <Link className="button primary" href={inApp ? "/dashboard" : "/"}>
        {inApp ? "Back to the dashboard" : "Go to the home page"}
      </Link>
    </main>
  );
}
