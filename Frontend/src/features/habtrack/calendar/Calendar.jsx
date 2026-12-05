import { useEffect, useState } from "react";
import { Link } from "../../../shared/nav.jsx";
import { useApi } from "../api.js";
import { dayKey, monthTasks, parseDay } from "./dates.js";
import "./calendar.css";

export default function Calendar({token, logout}) {
  const api = useApi(token, logout);
  const [selected, select] = useState(() => parseDay(new URLSearchParams(location.search).get("date")) || new Date());
  const [result, setResult] = useState(null);
  const [retry, reload] = useState(0);
  const year = selected.getFullYear(), month = selected.getMonth();
  const monthKey = year + "-" + month;
  const key = dayKey(selected), today = dayKey(new Date());
  useEffect(() => {
    const controller = new AbortController();
    setResult(null);
    monthTasks(api, year, month, controller.signal)
      .then(days => { if (!controller.signal.aborted) setResult({monthKey, days}); })
      .catch(e => { if (!controller.signal.aborted) setResult({monthKey, error:e.message}); });
    return () => controller.abort();
  }, [api, year, month, monthKey, retry]);
  function pick(date) {
    select(date);
    history.replaceState(null, "", "?date=" + dayKey(date));
  }
  const current = result?.monthKey === monthKey ? result : null;
  const days = current?.days;
  const agenda = days?.get(key) || [];
  const leading = (new Date(year,month,1).getDay()+6)%7;
  const length = new Date(year,month+1,0).getDate();
  return <main className="deadline-calendar"><h1>Calendar</h1><p>Choose a day to see its task deadlines.</p>
    <div className="calendar-layout"><section className="calendar-panel" aria-label="Month view">
      <header><h2 aria-live="polite">{selected.toLocaleDateString(undefined,{month:"long",year:"numeric"})}</h2>
        <div><button aria-label="Previous month" onClick={()=>pick(new Date(year,month-1,1))}>‹</button>
        <button onClick={()=>pick(new Date())}>Today</button>
        <button aria-label="Next month" onClick={()=>pick(new Date(year,month+1,1))}>›</button></div></header>
      <div className="calendar-grid">{["Mon","Tue","Wed","Thu","Fri","Sat","Sun"].map(d=><small key={d}>{d}</small>)}
        {Array.from({length:leading},(_,i)=><span key={"gap"+i}/>)}
        {Array.from({length},(_,i)=>{
          const date = new Date(year,month,i+1), id = dayKey(date), count = days?.get(id)?.length || 0;
          return <button key={id} aria-label={date.toDateString() + (days ? ", "+count+" tasks" : "")}
            aria-current={id===today?"date":undefined} aria-pressed={id===key} onClick={()=>pick(date)}>
            {i+1}{count>0 && <small>{count}</small>}</button>;
        })}
      </div></section>
      <section className="calendar-panel" aria-label="Daily agenda"><h2>{selected.toLocaleDateString(undefined,{weekday:"long",month:"short",day:"numeric"})}</h2>
        {!current ? <p role="status">Loading deadlines…</p> : current.error ? <p role="alert">{current.error} <button onClick={()=>reload(n=>n+1)}>Retry</button></p> :
        agenda.length ? <ul>{agenda.map(task=><li key={task.id}><Link href={"/dashboard/tasks/"+task.id}><strong>{task.title}</strong>
          <small>{new Date(task.deadline).toLocaleTimeString(undefined,{hour:"numeric",minute:"2-digit"})} · {task.status.replaceAll("_"," ")}</small></Link></li>)}</ul> : <p>No tasks due on this day.</p>}
        {key>=today && <Link className="calendar-add" href={"/dashboard/tasks/new?date="+key}>Add task</Link>}
      </section></div></main>;
}
