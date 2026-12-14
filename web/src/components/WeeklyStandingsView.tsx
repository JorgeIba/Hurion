import { useEffect, useId, useMemo, useState } from 'react';
import { URL_PARAMS } from '@/app/routing/navigation';
import { useQueryParam } from '@/app/routing/useQueryParam';
import {
  localMonday,
  getWeeklyMondays,
  getWeeklyStandings,
  type Problem,
  type UserScore,
  type WeeklyStanding,
} from '@/domain/class';
import type { PriorityPresentationTable } from '@/presentation/priorityConfig';
import { getRankPresentation } from '@/presentation/rank';
import { ProblemRow } from './problems/ProblemRow';

interface WeeklyProps {
  users: UserScore[];
  problems: Problem[];
  priorityPresentation: PriorityPresentationTable;
}

const dateFormat = new Intl.DateTimeFormat('en-US', {
  month: 'short',
  day: 'numeric',
  year: 'numeric',
});

function weekOption(start: Date) {
  const end = new Date(start);
  end.setDate(start.getDate() + 6);
  const month = String(start.getMonth() + 1).padStart(2, '0');
  const day = String(start.getDate()).padStart(2, '0');
  return {
    start,
    key: `${start.getFullYear()}-${month}-${day}`,
    label: `${dateFormat.format(start)} – ${dateFormat.format(end)}`,
  };
}

function useCurrentMonday() {
  const [monday, setMonday] = useState(() => localMonday(new Date()).getTime());

  useEffect(() => {
    let timer: number;
    function refresh() {
      window.clearTimeout(timer);
      const start = localMonday(new Date());
      setMonday(start.getTime());
      // Calendar arithmetic keeps the next boundary at local midnight across DST.
      const next = new Date(start.getFullYear(), start.getMonth(), start.getDate() + 7);
      timer = window.setTimeout(refresh, next.getTime() - Date.now());
    }

    refresh();
    document.addEventListener('visibilitychange', refresh);
    window.addEventListener('pageshow', refresh);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener('visibilitychange', refresh);
      window.removeEventListener('pageshow', refresh);
    };
  }, []);

  return monday;
}

export function WeeklyStandingsView({
  users,
  problems,
  priorityPresentation,
}: WeeklyProps) {
  const monday = useCurrentMonday();
  const weeks = useMemo(
    () => getWeeklyMondays(users, new Date(monday))?.map(weekOption),
    [users, monday]
  );
  const [week, setWeek] = useQueryParam(URL_PARAMS.WEEK, (raw) => raw ?? '', '');
  const index = Math.max(0, weeks?.findIndex((option) => option.key === week) ?? 0);
  const selected = weeks?.[index];
  const rows = useMemo(
    () => (selected ? getWeeklyStandings(users, problems, selected.start) : []),
    [users, problems, selected]
  );

  return (
    <section
      className="weekly"
      role="tabpanel"
      id="tabpanel-weekly"
      aria-labelledby="tab-weekly"
    >
      {weeks && selected ? (
        <>
          <div className="week-selector">
            <button
              type="button"
              aria-label="Previous week"
              disabled={index === weeks.length - 1}
              onClick={() => setWeek(weeks[index + 1].key)}
            >
              ‹
            </button>
            <select
              aria-label="Week"
              value={selected.key}
              onChange={(event) => setWeek(event.target.value)}
            >
              {weeks.map((option) => (
                <option key={option.key} value={option.key}>
                  {option.label}
                </option>
              ))}
            </select>
            <button
              type="button"
              aria-label="Next week"
              disabled={index === 0}
              onClick={() => setWeek(weeks[index - 1].key)}
            >
              ›
            </button>
          </div>
          {rows[0]?.score ? (
            <div className="weekly-list" key={selected.key}>
              <div className="weekly-grid weekly-heading">
                <span>#</span>
                <span>User</span>
                <span>Score</span>
              </div>
              {rows.map((row) => (
                <WeeklyStudentRow
                  key={row.user.userId}
                  row={row}
                  priorityPresentation={priorityPresentation}
                />
              ))}
            </div>
          ) : (
            <p role="status">No problems solved this week.</p>
          )}
        </>
      ) : (
        <p role="status">Weekly history is unavailable for this class.</p>
      )}
    </section>
  );
}

function WeeklyStudentRow({
  row,
  priorityPresentation,
}: {
  row: WeeklyStanding;
  priorityPresentation: PriorityPresentationTable;
}) {
  const [open, setOpen] = useState(false);
  const id = useId();
  const { user, rank, score } = row;
  const { rankClass, crownEmoji } = getRankPresentation(score ? rank : 0);
  return (
    <div className="weekly-student">
      <button
        type="button"
        className={`weekly-grid weekly-row ${rankClass}`}
        disabled={!score}
        aria-expanded={score ? open : undefined}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen(!open)}
      >
        <span>{rank}</span>
        <span className="weekly-user">
          <span aria-hidden="true">{crownEmoji}</span>
          <span>{user.displayName || user.userId}</span>
        </span>
        <strong>{score}</strong>
        {score > 0 && <span className="weekly-chevron" aria-hidden="true" />}
      </button>
      {open && (
        <div role="list" id={id} className="weekly-problems">
          {row.problems.map((problem) => (
            <ProblemRow
              key={problem.id}
              problem={problem}
              variant="weekly"
              priorityPresentation={priorityPresentation}
            />
          ))}
        </div>
      )}
    </div>
  );
}
