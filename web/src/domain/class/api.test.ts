import { afterEach, describe, expect, it, vi } from 'vitest';
import { apiClient, classApi } from './api';

const score = { userId: 'alice', solved: [1, 2, 3, 4], solvedCount: 4 };

async function fetchUser(user: unknown) {
  vi.spyOn(apiClient, 'get').mockResolvedValue({
    data: { classCode: 'avanzados', users: [user] },
  });
  return (await classApi.fetchClass('avanzados')).users?.[0];
}

describe('classApi solve timestamps', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('distinguishes legacy exports from empty timestamp maps', async () => {
    expect(await fetchUser(score)).toStrictEqual(score);
    const empty = { ...score, solvedAt: {} };
    expect(await fetchUser(empty)).toStrictEqual(empty);
  });

  it('keeps only valid UTC timestamps for solved problems without changing totals', async () => {
    const valid = { 1: '2026-12-07T06:00:00Z', 2: '2026-12-07T06:00:00.123456789Z' };
    const solvedAt = {
      ...valid,
      3: '2026-02-30T00:00:00Z',
      4: '2026-12-07T00:00:00',
      5: valid[1],
    };
    expect(await fetchUser({ ...score, solvedAt })).toStrictEqual({
      ...score,
      solvedAt: valid,
    });
  });

  it('preserves cumulative scores when a timestamp map has no usable entries', async () => {
    const user = {
      ...score,
      solvedAt: {
        1: '2026-12-07T00:00:00+00:00',
        2: '2026-12-07T24:00:00Z',
        3: '2026-12-07T00:00:00.1234567890Z',
        4: 1796601600000,
      },
    };
    expect(await fetchUser(user)).toStrictEqual({ ...score, solvedAt: {} });
  });

  it('does not infer solved IDs from timestamps when the solved list is absent', async () => {
    expect(
      await fetchUser({
        userId: 'old',
        solvedCount: 1,
        solvedAt: { 1: '2026-12-07T00:00:00Z' },
      })
    ).toStrictEqual({ userId: 'old', solvedCount: 1, solvedAt: {} });
  });

  it.each([null, 'invalid', [123]])(
    'ignores malformed timestamp maps (%j)',
    async (solvedAt) => {
      expect(await fetchUser({ ...score, solvedAt })).toStrictEqual(score);
    }
  );
});
