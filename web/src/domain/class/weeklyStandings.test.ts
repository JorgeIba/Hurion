import { describe, expect, it } from 'vitest';
import type { UserScore } from './types';
import { getWeeklyMondays, getWeeklyStandings, standingsMonday } from './weeklyStandings';

const problems = [10, 4, 3, 2, 1].map((id) => ({
  id,
  name: String(id),
  createdAt: '2020-01-01T00:00:00Z',
}));
const monday = new Date('2026-12-07T06:00:00Z');
const ac = monday.toISOString();

function participant(userId: string, count: number): UserScore {
  const solved = problems.slice(0, count).map((p) => p.id);
  return {
    userId,
    solved,
    solvedCount: count,
    solvedAt: Object.fromEntries(solved.map((id) => [id, ac])),
  };
}

describe('weekly calendar', () => {
  it('finds the Mexico City Monday across a year boundary without changing the input', () => {
    const sunday = new Date('2027-01-04T05:59:00Z');
    expect(standingsMonday(sunday)).toEqual(new Date('2026-12-28T06:00:00Z'));
    expect(sunday).toEqual(new Date('2027-01-04T05:59:00Z'));
  });

  it('includes gaps through the current week, newest first', () => {
    expect(
      getWeeklyMondays([participant('a', 1)], new Date('2026-12-23T06:00:00Z'))
    ).toEqual([
      new Date('2026-12-21T06:00:00Z'),
      new Date('2026-12-14T06:00:00Z'),
      monday,
    ]);
  });

  it('distinguishes legacy exports from no activity', () => {
    expect(getWeeklyMondays([{ userId: 'old', solved: [1] }], monday)).toBeNull();
    expect(getWeeklyMondays([participant('a', 0)], monday)).toEqual([monday]);
    expect(getWeeklyMondays([], monday)).toEqual([monday]);
  });
});

describe('weekly standings', () => {
  it('ranks by catalog solves with recorded times even when some users have no history', () => {
    const users: UserScore[] = [
      { userId: 'legacy', solved: [1, 2, 3, 4], solvedCount: 4 },
      { userId: 'removed', solved: [99], solvedCount: 1, solvedAt: { 99: ac } },
      participant('recorded', 1),
    ];

    expect(getWeeklyMondays(users, monday)).toEqual([monday]);
    const rows = getWeeklyStandings(users, problems, monday);
    expect(
      rows.map(({ user, score, rank, problems }) => ({
        userId: user.userId,
        score,
        rank,
        ids: problems.map(({ id }) => id),
      }))
    ).toEqual([
      { userId: 'recorded', score: 1, rank: 1, ids: [10] },
      { userId: 'legacy', score: 0, rank: 2, ids: [] },
      { userId: 'removed', score: 0, rank: 2, ids: [] },
    ]);
  });

  it.each([
    ['2026-12-07T06:00:00Z', '2026-12-14T06:00:00Z'],
    ['2026-07-06T06:00:00Z', '2026-07-13T06:00:00Z'],
    ['2022-03-28T06:00:00Z', '2022-04-04T05:00:00Z'],
    ['2022-10-24T05:00:00Z', '2022-10-31T06:00:00Z'],
  ])('uses Mexico City midnight from %s to %s', (from, to) => {
    const start = new Date(from);
    const end = new Date(to);
    const user = {
      userId: 'a',
      solved: [1, 10, 2, 2, 4],
      solvedCount: 4,
      solvedAt: {
        1: new Date(start.getTime() - 1).toISOString(),
        10: start.toISOString(),
        2: new Date(end.getTime() - 1).toISOString(),
        4: end.toISOString(),
      },
    };
    const [row] = getWeeklyStandings([user], problems, new Date(end.getTime() - 1));
    expect(row.problems.map((p) => p.id)).toEqual([2, 10]);
    expect(row.score).toBe(2);
    expect(
      getWeeklyStandings([user], problems, end)[0].problems.map((p) => p.id)
    ).toEqual([4]);
    expect(user.solvedCount).toBe(4);
  });

  it.each([
    { scores: [5, 5, 4], ranks: [1, 1, 3] },
    { scores: [5, 4, 4, 3], ranks: [1, 2, 2, 4] },
    { scores: [5, 5, 5, 4], ranks: [1, 1, 1, 4] },
    { scores: [5, 4, 3, 3, 0, 0], ranks: [1, 2, 3, 3, 5, 5] },
    { scores: [0, 0], ranks: [1, 1] },
  ])('assigns competition ranks for $scores', ({ scores, ranks }) => {
    const users = scores.map((score, i) => participant(String(i), score)).reverse();
    const rows = getWeeklyStandings(users, problems, monday);
    expect(rows.map((r) => r.rank)).toEqual(ranks);
    expect(rows.map((r) => r.user.userId)).toEqual(scores.map((_, i) => String(i)));
    expect(users[0].userId).toBe(String(scores.length - 1));
  });
});
