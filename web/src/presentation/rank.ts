import { CLASS_LABELS } from '@/domain/class/constants';

/** Use the one-based rank, which may be shared by multiple students. */
export function getRankPresentation(rank: number) {
  switch (rank) {
    case 1:
      return { rankClass: 'rank-1-header', crownEmoji: CLASS_LABELS.MEDALS.GOLD };
    case 2:
      return { rankClass: 'rank-2-header', crownEmoji: CLASS_LABELS.MEDALS.SILVER };
    case 3:
      return { rankClass: 'rank-3-header', crownEmoji: CLASS_LABELS.MEDALS.BRONZE };
    default:
      return { rankClass: '', crownEmoji: '' };
  }
}
