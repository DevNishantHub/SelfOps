import { label } from "../constants.js";
import { activeFilterCount } from "./taskQuery.js";

function Select({ name, text, values, value, children }) {
  return (
    <label>
      {text}
      <select name={name} defaultValue={value}>
        {children}
        {values?.map((v) => (
          <option key={v} value={v}>
            {label(v)}
          </option>
        ))}
      </select>
    </label>
  );
}

/**
 * Search and filter form. The current filters live in the page URL (`params`),
 * so they survive a refresh and can be shared as a link. `setParams` writes them back.
 */
export default function TaskFilters({ params, setParams, options, categories }) {
  const active = activeFilterCount(params);

  function apply(event) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    setParams({
      q: form.get("q")?.trim(),
      type: form.get("type"),
      status: form.get("status"),
      category: form.get("category"),
      due_after: form.get("due_after"),
      due_before: form.get("due_before"),
      overdue: form.get("overdue"),
      page: null,
    });
  }

  function clear() {
    setParams({
      q: null,
      type: null,
      status: null,
      category: null,
      due_after: null,
      due_before: null,
      overdue: null,
      page: null,
    });
  }

  return (
    <details open={active ? true : undefined}>
      <summary>
        {active ? `Search and filters (${active} active)` : "Search and filter tasks"}
      </summary>
      {/* Re-keyed on the URL so the fields always show what is applied. */}
      <form
        key={params.toString()}
        onSubmit={apply}
        onReset={(e) => {
          e.preventDefault();
          clear();
        }}
      >
        <label>
          Search titles
          <input name="q" type="search" defaultValue={params.get("q") ?? ""} />
        </label>
        <Select name="type" text="Type" values={options?.types} value={params.get("type") ?? ""}>
          <option value="">All</option>
        </Select>
        <Select
          name="status"
          text="Status"
          values={options?.statuses}
          value={params.get("status") ?? ""}
        >
          <option value="">All</option>
        </Select>
        <label>
          Category
          <select name="category" defaultValue={params.get("category") ?? ""}>
            <option value="">All</option>
            <option value="none">Uncategorized</option>
            {categories?.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        </label>
        <label>
          Due from
          <input
            type="datetime-local"
            name="due_after"
            defaultValue={params.get("due_after") ?? ""}
          />
        </label>
        <label>
          Due through
          <input
            type="datetime-local"
            name="due_before"
            defaultValue={params.get("due_before") ?? ""}
          />
        </label>
        <label>
          <input
            type="checkbox"
            name="overdue"
            value="true"
            defaultChecked={params.get("overdue") === "true"}
          />{" "}
          Overdue only
        </label>
        <div className="controls">
          <button>Apply</button>
          <button type="reset">Clear</button>
        </div>
      </form>
    </details>
  );
}
