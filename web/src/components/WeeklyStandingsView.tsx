import { useEffect, useId, useMemo, useState } from 'react';
import { URL_PARAMS } from '@/app/routing/navigation';
import { useQueryParam } from '@/app/routing/useQueryParam';
import {
  standingsMonday,
  shiftWeek,
  STANDINGS_TIME_ZONE,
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
  timeZone: STANDINGS_TIME_ZONE,
  month: 'short',
  day: 'numeric',
  year: 'numeric',
});

function weekOption(start: Date) {
  const end = new Date(shiftWeek(start, 1).getTime() - 1);
  // Mexico City midnight always falls on the same UTC calendar date.
  return {
    start,
    key: start.toISOString().slice(0, 10),
    label: `${dateFormat.format(start)} – ${dateFormat.format(end)}`,
  };
}

function useCurrentMonday() {
  const [monday, setMonday] = useState(() => standingsMonday(new Date()).getTime());

  useEffect(() => {
    let timer: number;
    function refresh() {
      window.clearTimeout(timer);
      const start = standingsMonday(new Date());
      setMonday(start.getTime());
      const next = shiftWeek(start, 1);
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
          <div className="week-picker">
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
                aria-describedby="week-zone"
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
            <span id="week-zone">Mexico City time</span>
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
