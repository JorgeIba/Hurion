import { WeeklyStandingsView } from '@/components/WeeklyStandingsView';
import { useMemo, useState } from 'react';
import { useScoreboardData } from '@/hooks/useScoreboardData';
import { useClassCodeParam, useTabParam } from '@/app/routing/useQueryParam';
import { HeaderBar } from '@/components/HeaderBar';
import { StandingsRoute } from '@/app/routing/routes';
import { ProblemsView } from '@/components/ProblemsView';
import { AppErrorBoundary } from '@/components/AppErrorBoundary';
import { BrandLogoLink } from '@/components/BrandLogoLink';
import {
  sortUsersBySolved,
  CLASS_LABELS,
  CLASS_CONFIG,
  DEFAULT_PROBLEM_VIEW_OPTIONS,
  type ProblemViewOptions,
} from '@/domain/class';
import { resolvePriorityPresentation } from '@/presentation/priority';

/**
 * ScoreboardContent Component
 *
 * Fetches and renders class standings or problem catalog for the active class code:
 * 1. Reads `classCode` from URL search parameters via `useClassCodeParam`.
 * 2. Reads `activeTab` from URL search parameters via `useTabParam` ('standings' | 'weekly' | 'problems').
 * 3. Fetches class scoreboard JSON payload via `useScoreboardData`.
 * 4. Sorts students descending by total solved AC count using `sortUsersBySolved`.
 * 5. Renders HeaderBar (with Tab Navigation) and the active class view.
 */
function ScoreboardContent({ classCode }: { classCode: string }) {
  const [activeTab, setActiveTab] = useTabParam(CLASS_CONFIG.DEFAULT_TAB);
  const [options, setOptions] = useState<ProblemViewOptions>(
    DEFAULT_PROBLEM_VIEW_OPTIONS
  );
  const { data, loading, error } = useScoreboardData(classCode);

  // Sort students descending by total solved AC count
  const sortedUsers = useMemo(() => {
    if (!data?.users) return [];
    return sortUsersBySolved(data.users);
  }, [data?.users]);

  // Loading UI Skeleton
  if (loading) {
    return (
      <div className="app-container">
        <header className="header-bar">
          <div className="brand-section">
            <BrandLogoLink />
            <h1 className="header-title">{CLASS_CONFIG.DEFAULT_PAGE_TITLE}</h1>
          </div>
        </header>
        <main className="card-container">
          <div className="state-row">{CLASS_LABELS.LOADING}</div>
        </main>
      </div>
    );
  }

  // Error UI Guard (Network or HTTP 404)
  if (error || !data) {
    return (
      <div className="app-container">
        <header className="header-bar">
          <div className="brand-section">
            <BrandLogoLink />
            <h1 className="header-title">{CLASS_CONFIG.DEFAULT_PAGE_TITLE}</h1>
          </div>
        </header>
        <main className="card-container">
          <div className="state-row">{error || CLASS_LABELS.ERROR_FALLBACK}</div>
        </main>
      </div>
    );
  }

  const priorityPresentation = resolvePriorityPresentation(data.classCode);

  return (
    <div className="app-container" data-active-tab={activeTab}>
      <HeaderBar
        title={data.className || data.classCode}
        users={sortedUsers}
        problems={data.problems || []}
        activeTab={activeTab}
        onTabChange={setActiveTab}
      />
      <main className="tabpanels-main-container">
        <div className="tabpanel-wrapper" hidden={activeTab !== 'standings'}>
          <StandingsRoute
            key={classCode}
            priorityPresentation={priorityPresentation}
            problems={data.problems || []}
            users={sortedUsers}
            options={options}
            onOptionsChange={setOptions}
          />
        </div>
        <div className="tabpanel-wrapper" hidden={activeTab !== 'weekly'}>
          {activeTab === 'weekly' && (
            <WeeklyStandingsView
              users={sortedUsers}
              problems={data.problems ?? []}
              priorityPresentation={priorityPresentation}
            />
          )}
        </div>
        <div className="tabpanel-wrapper" hidden={activeTab !== 'problems'}>
          <ProblemsView
            priorityPresentation={priorityPresentation}
            problems={data.problems || []}
            users={sortedUsers}
            options={options}
            onOptionsChange={setOptions}
          />
        </div>
      </main>
    </div>
  );
}

/**
 * Scoreboard Page Component
 * Wraps ScoreboardContent inside AppErrorBoundary to catch uncaught runtime exceptions.
 */
export function ScoreboardPage() {
  const [classCode] = useClassCodeParam(CLASS_CONFIG.DEFAULT_CLASS_CODE);
  return (
    <AppErrorBoundary>
      <ScoreboardContent key={classCode} classCode={classCode} />
    </AppErrorBoundary>
  );
}
