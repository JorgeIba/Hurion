import { TZDateMini } from '@date-fns/tz';
import type { Problem, UserScore } from './types';

export interface WeeklyStanding {
  user: UserScore;
  problems: Problem[];
  score: number;
  rank: number;
}

export const STANDINGS_TIME_ZONE = 'America/Mexico_City';

export function standingsMonday(date: Date): Date {
  const start = new TZDateMini(date.getTime(), STANDINGS_TIME_ZONE);
  start.setDate(start.getDate() - ((start.getDay() + 6) % 7));
  start.setHours(0, 0, 0, 0);
  return new Date(start.getTime());
}

// Shift calendar dates in the standings zone, including historical clock changes.
export function shiftWeek(monday: Date, weeks: number): Date {
  const next = new TZDateMini(monday.getTime(), STANDINGS_TIME_ZONE);
  next.setDate(next.getDate() + 7 * weeks);
  return new Date(next.getTime());
}

/** Newest first, including inactive weeks. Null indicates a legacy export. */
export function getWeeklyMondays(users: UserScore[], today = new Date()): Date[] | null {
  if (users.length && users.every((user) => user.solvedAt === undefined)) {
    return null;
  }

  let earliest = today.getTime();
  for (const user of users) {
    for (const timestamp of Object.values(user.solvedAt ?? {})) {
      if (!timestamp) continue;
      const time = Date.parse(timestamp);
      if (time < earliest) earliest = time;
    }
  }

  const first = standingsMonday(new Date(earliest));
  const weeks: Date[] = [];
  for (let week = standingsMonday(today); week >= first; week = shiftWeek(week, -1)) {
    weeks.push(week);
  }
  return weeks;
}

export function getWeeklyStandings(
  users: UserScore[],
  problems: Problem[],
  date: Date
): WeeklyStanding[] {
  const start = standingsMonday(date);
  const end = shiftWeek(start, 1);
  const byId = new Map(problems.map((problem) => [problem.id, problem]));

  const rows = users.map((user) => {
    const solved: Problem[] = [];
    // The parser keeps one timestamp per solved ID, independent of problem creation.
    for (const [id, timestamp] of Object.entries(user.solvedAt ?? {})) {
      if (!timestamp) continue;
      const time = new Date(timestamp);
      if (time >= start && time < end) {
        const problem = byId.get(Number(id));
        if (problem) solved.push(problem);
      }
    }
    solved.sort((a, b) => a.id - b.id);
    return { user, problems: solved, score: solved.length, rank: 0 };
  });

  rows.sort((a, b) => {
    if (a.score !== b.score) return b.score - a.score;
    if (a.user.userId === b.user.userId) return 0;
    return a.user.userId < b.user.userId ? -1 : 1;
  });
  rows.forEach((row, index) => {
    const previous = rows[index - 1];
    row.rank = previous?.score === row.score ? previous.rank : index + 1;
  });
  return rows;
}
