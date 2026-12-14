import { describe, expect, it } from 'vitest';
import { getRankPresentation } from './rank';

describe('rank presentation', () => {
  it.each([
    [1, 'rank-1-header', '👑'],
    [2, 'rank-2-header', '🥈'],
    [3, 'rank-3-header', '🥉'],
    [4, '', ''],
  ] as const)('styles place %i', (rank, rankClass, crownEmoji) => {
    expect(getRankPresentation(rank)).toEqual({ rankClass, crownEmoji });
  });
});
