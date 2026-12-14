import { memo } from 'react';
import { Link, useLocation } from 'react-router';
import { getSolvedStudentsLocation } from '@/app/routing/navigation';
import {
  Problem,
  ProblemSolveStats,
  formatTopicTitle,
  getProblemDifficultyMetadata,
  CLASS_CONFIG,
} from '@/domain/class';
import { PriorityLabel } from './PriorityLabel';
import { getPriorityPresentation } from '@/presentation/priority';
import type { PriorityPresentationTable } from '@/presentation/priorityConfig';

interface CatalogProgress {
  stats?: ProblemSolveStats;
  totalStudents: number;
}

export type ProblemRowProps = {
  priorityPresentation: PriorityPresentationTable;
  problem: Problem;
} & ({ variant: 'weekly' } | ({ variant?: 'catalog' } & CatalogProgress));

export const ProblemRow = memo(function ProblemRow(props: ProblemRowProps) {
  const { priorityPresentation, problem } = props;
  const { badgeClassName, label: diffLabel } = getProblemDifficultyMetadata(
    problem.difficulty
  );

  const problemTitle = problem.name || CLASS_CONFIG.DEFAULT_PROBLEM_NAME;
  const cleanUrl = problem.url?.trim();
  const formattedId = `[#${String(problem.id).padStart(2, '0')}]`;

  return (
    <div className="problem-list-row" role="listitem">
      {/* Col 1: Difficulty-Colorized Problem ID Badge */}
      <div className="problem-list-id">
        <span
          className={`problem-code-badge ${badgeClassName}`}
          title={`Difficulty: ${diffLabel}`}
          aria-label={`Difficulty: ${diffLabel}`}
        >
          {formattedId}
        </span>
      </div>

      <div className="problem-list-details">
        {cleanUrl ? (
          <a
            href={cleanUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="problem-list-title-link"
            title={`Open ${problemTitle} in new tab`}
          >
            <span className="problem-list-title-text">{problemTitle}</span>
            <span className="external-link-icon" aria-hidden="true">
              ↗
            </span>
          </a>
        ) : (
          <div className="problem-list-title-plain">
            <span className="problem-list-title-text">{problemTitle}</span>
          </div>
        )}
        <PriorityLabel
          presentation={getPriorityPresentation(problem.priority, priorityPresentation)}
        />
      </div>

      {props.variant === 'weekly' ? (
        <span className="problem-list-topic">{formatTopicTitle(problem.topic)}</span>
      ) : (
        <ProblemProgress
          problemId={problem.id}
          problemTitle={problemTitle}
          stats={props.stats}
          totalStudents={props.totalStudents}
        />
      )}
    </div>
  );
});

function ProblemProgress({
  problemId,
  problemTitle,
  stats,
  totalStudents,
}: CatalogProgress & { problemId: number; problemTitle: string }) {
  const location = useLocation();
  const solvedCount = stats?.solvedCount ?? 0;
  const effectiveTotalStudents = stats?.totalStudents ?? totalStudents;
  const solveRate = effectiveTotalStudents > 0 ? solvedCount / effectiveTotalStudents : 0;
  const solvePercent = Math.round(solveRate * 100);

  return (
    <Link
      to={getSolvedStudentsLocation(location, problemId)}
      state={{ focusStandings: true }}
      className="problem-list-solves-link"
      aria-label={`View students who solved ${problemTitle}: ${solvedCount} of ${effectiveTotalStudents}`}
      title={`View students who solved ${problemTitle}`}
    >
      <div
        className="problem-list-solves-badge"
        role="meter"
        aria-valuenow={solvedCount}
        aria-valuemin={0}
        aria-valuemax={effectiveTotalStudents}
        aria-label={`${solvedCount} of ${effectiveTotalStudents} students solved`}
        title={`${solvedCount} of ${effectiveTotalStudents} students solved (${solvePercent}%)`}
      >
        <div
          className="solves-progress-fill"
          style={{ transform: `scaleX(${solveRate})` }}
        />
        <span className="solves-badge-text">
          <strong>{solvedCount}</strong>/{effectiveTotalStudents}
          <span className="solves-badge-percent"> ({solvePercent}%)</span>
        </span>
      </div>
    </Link>
  );
}
