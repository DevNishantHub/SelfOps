import { Link, useSearchParams } from "../../../shared/router.jsx";
import { useQuery } from "../../../shared/useQuery.js";
import { useApi } from "../api.js";
import { label } from "../constants.js";
import {
  dayKey,
  firstDayOfWeek,
  leadingBlanks,
  monthTasks,
  parseDay,
  shiftMonth,
  weekdayLabels,
} from "./dates.js";
import "./calendar.css";

/** Month view with a per-day agenda. The selected day is kept in the URL (?date=YYYY-MM-DD). */
export default function Calendar({ token, signOut }) {
  const api = useApi(token, signOut);
  const [params, setParams] = useSearchParams();
  const selected = parseDay(params.get("date")) || new Date();
  const pick = (date) => setParams({ date: dayKey(date) });

  const year = selected.getFullYear();
  const month = selected.getMonth();
  const key = dayKey(selected);
  const today = dayKey(new Date());

  const {
    data: days,
    error,
    loading,
    reload,
  } = useQuery((signal) => monthTasks(api, year, month, signal), [api, year, month]);
  const agenda = days?.get(key) || [];

  const first = firstDayOfWeek();
  const leading = leadingBlanks(year, month, first);
  const length = new Date(year, month + 1, 0).getDate();

  return (
    <main className="deadline-calendar">
      <header className="calendar-panel calendar-intro">
        <h1>Calendar</h1>
        <p>Choose a day to see its task deadlines.</p>
      </header>
      <div className="calendar-layout">
        <section className="calendar-panel" aria-label="Month view">
          <header>
            <h2 aria-live="polite">
              {selected.toLocaleDateString(undefined, { month: "long", year: "numeric" })}
            </h2>
            <div>
              <button aria-label="Previous month" onClick={() => pick(shiftMonth(selected, -1))}>
                ‹
              </button>
              <button onClick={() => pick(new Date())}>Today</button>
              <button aria-label="Next month" onClick={() => pick(shiftMonth(selected, 1))}>
                ›
              </button>
            </div>
          </header>
          <div className="calendar-grid">
            {weekdayLabels(first).map((name, i) => (
              <small key={i}>{name}</small>
            ))}
            {Array.from({ length: leading }, (_, i) => (
              <span key={"gap" + i} />
            ))}
            {Array.from({ length }, (_, i) => {
              const date = new Date(year, month, i + 1);
              const id = dayKey(date);
              const count = days?.get(id)?.length || 0;
              return (
                <button
                  key={id}
                  aria-label={date.toDateString() + (days ? ", " + count + " tasks" : "")}
                  aria-current={id === today ? "date" : undefined}
                  aria-pressed={id === key}
                  onClick={() => pick(date)}
                >
                  {i + 1}
                  {count > 0 && <small>{count}</small>}
                </button>
              );
            })}
          </div>
        </section>
        <section className="calendar-panel" aria-label="Daily agenda">
          <h2>
            {selected.toLocaleDateString(undefined, {
              weekday: "long",
              month: "short",
              day: "numeric",
            })}
          </h2>
          {error ? (
            <p role="alert">
              {error} <button onClick={reload}>Retry</button>
            </p>
          ) : !days || loading ? (
            <p role="status">Loading deadlines…</p>
          ) : agenda.length ? (
            <ul>
              {agenda.map((task) => (
                <li key={task.id}>
                  <Link href={"/dashboard/tasks/" + task.id}>
                    <strong>{task.title}</strong>
                    <small>
                      {new Date(task.deadline).toLocaleTimeString(undefined, {
                        hour: "numeric",
                        minute: "2-digit",
                      })}
                      {" · "}
                      {label(task.status)}
                    </small>
                  </Link>
                </li>
              ))}
            </ul>
          ) : (
            <p>No tasks due on this day.</p>
          )}
          {key >= today && (
            <Link className="calendar-add" href={"/dashboard/tasks/new?date=" + key}>
              Add task
            </Link>
          )}
        </section>
      </div>
    </main>
  );
}
