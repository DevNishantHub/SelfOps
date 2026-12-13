/** Frame shared by the account pages (profile, settings, user management). */
export default function Page({ title, blurb, children }) {
  return (
    <div className="grid min-w-0 max-w-3xl gap-6 rounded-2xl bg-neutral-950 p-4 text-white sm:p-6">
      <div>
        <h1 className="m-0 text-2xl font-semibold">{title}</h1>
        {blurb && <p className="m-0 mt-1 text-sm text-neutral-400">{blurb}</p>}
      </div>
      {children}
    </div>
  );
}

export const when = (iso) => (iso ? new Date(iso).toLocaleString() : "Never");
