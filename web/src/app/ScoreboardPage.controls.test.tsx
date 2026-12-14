// @vitest-environment jsdom
import { transferableAbortController } from 'node:util';
import { act, StrictMode } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { createMemoryRouter } from 'react-router';
import { RouterProvider } from 'react-router/dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ScoreboardPage } from './ScoreboardPage';
import { apiClient } from '@/domain/class/api';
import type { ClassData } from '@/domain/class/types';
import * as problemRows from '@/components/ScoreboardProblemRow';

const classData: ClassData = {
  classCode: 'basicos',
  className: 'Básicos',
  problems: [
    {
      id: 1,
      name: 'Legacy',
      topic: 'dp',
      difficulty: 'hard',
      priority: 'discouraged',
      createdAt: '2026-01-01',
    },
    {
      id: 4,
      name: 'Starter',
      topic: 'dp',
      difficulty: 'easy',
      priority: 'recommended',
      createdAt: '2026-01-01',
    },
    {
      id: 5,
      name: 'Must',
      topic: 'dp',
      difficulty: 'hard',
      priority: 'essential',
      createdAt: '2026-01-02',
    },
    {
      id: 8,
      name: 'Core',
      topic: 'dp',
      difficulty: 'medium',
      priority: 'essential',
      createdAt: '2026-01-01',
    },
    {
      id: 2,
      name: 'BFS',
      topic: 'grafos',
      difficulty: 'easy',
      priority: 'recommended',
      createdAt: '2026-01-01',
    },
    {
      id: 3,
      name: 'Flow',
      topic: 'grafos',
      difficulty: 'hard',
      priority: 'essential',
      createdAt: '2026-01-01',
    },
    { id: 20, name: 'Unknown', topic: 'math', createdAt: '2026-01-01' },
  ],
  users: [
    { userId: 'jorge', displayName: 'Jorge', solved: [1, 8, 2, 3], solvedCount: 4 },
    { userId: 'luis', displayName: 'Luis', solved: [4], solvedCount: 1 },
  ],
};

let container: HTMLDivElement;
let root: Root;
let router: ReturnType<typeof createMemoryRouter>;
let previousAdapter: typeof apiClient.defaults.adapter;

async function mount(url = '/?tab=problems') {
  router = createMemoryRouter([{ path: '*', element: <ScoreboardPage /> }], {
    initialEntries: [url],
  });
  await act(async () => {
    root.render(
      <StrictMode>
        <RouterProvider router={router} />
      </StrictMode>
    );
  });
}

function panel() {
  const active = container.querySelector<HTMLElement>(
    '.tabpanel-wrapper:not([hidden]) [role="tabpanel"]'
  );
  expect(active).not.toBeNull();
  return active!;
}

function control(label: string) {
  const element = Array.from(panel().querySelectorAll('label'))
    .find((candidate) => candidate.querySelector('span')?.textContent === label)
    ?.querySelector('select');
  expect(element, `Missing control: ${label}`).toBeDefined();
  return element!;
}

async function select(label: string, value: string) {
  const element = control(label);
  await act(async () => {
    element.value = value;
    element.dispatchEvent(new Event('change', { bubbles: true }));
  });
}

async function switchTab(tab: 'standings' | 'problems') {
  await act(async () => {
    container.querySelector<HTMLButtonElement>(`#tab-${tab}`)!.click();
  });
}

function names() {
  return Array.from(
    panel().querySelectorAll('.problem-name-text, .problem-list-title-text')
  )
    .filter((element) => !element.closest('[hidden]'))
    .map((element) => element.textContent);
}

async function clickStudent(name: string) {
  const button = Array.from(
    panel().querySelectorAll<HTMLButtonElement>('.student-sort-button')
  ).find((element) => element.querySelector('.student-name-text')?.textContent === name);
  expect(button).toBeDefined();
  await act(async () => button!.click());
}

async function toggleAllTopics() {
  const button = panel().querySelector<HTMLButtonElement>('.btn-toggle-all-topics');
  expect(button).not.toBeNull();
  await act(async () => button!.click());
}

async function search(query: string) {
  const input = container.querySelector<HTMLInputElement>('.scoreboard-search input')!;
  if (input.hidden) {
    await act(async () =>
      container.querySelector<HTMLButtonElement>('.scoreboard-search-trigger')!.click()
    );
  }
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(
      input,
      query
    );
    input.dispatchEvent(new InputEvent('input', { bubbles: true }));
  });
  await act(async () => {
    input.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, key: 'Enter' }));
  });
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true);
  vi.stubGlobal('AbortController', transferableAbortController);
  previousAdapter = apiClient.defaults.adapter;
  // Replace only the HTTP boundary; exercise real fetching, routing and views.
  apiClient.defaults.adapter = async (config) => ({
    data: classData,
    status: 200,
    statusText: 'OK',
    headers: {},
    config,
  });
  container = document.createElement('div');
  document.body.append(container);
  root = createRoot(container);
});

afterEach(() => {
  act(() => root.unmount());
  router.dispose();
  container.remove();
  apiClient.defaults.adapter = previousAdapter;
  vi.unstubAllGlobals();
});

describe('shared problem controls', () => {
  it('keeps matrix rows untouched while drafting and updates them on search submit', async () => {
    vi.useFakeTimers();
    const renders = vi.spyOn(problemRows, 'ScoreboardProblemRow');
    try {
      await mount('/');
      const trigger = panel().querySelector<HTMLButtonElement>(
        '.scoreboard-search-trigger'
      )!;
      await act(async () => trigger.click());
      const input = panel().querySelector<HTMLInputElement>('input[type="search"]')!;
      renders.mockClear();
      for (const value of ['@', '@l', '@luis']) {
        await act(async () => {
          Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(
            input,
            value
          );
          input.dispatchEvent(new InputEvent('input', { bubbles: true }));
        });
      }
      expect(input.value).toBe('@luis');
      expect(panel().querySelectorAll('.student-name-text')).toHaveLength(2);
      expect(renders).not.toHaveBeenCalled();
      await act(async () => {
        input.dispatchEvent(
          new KeyboardEvent('keydown', { bubbles: true, key: 'Enter' })
        );
      });
      expect(renders).toHaveBeenCalled();
      expect(panel().querySelectorAll('.student-name-text')).toHaveLength(1);
      expect(panel().querySelector('.student-name-text')?.textContent).toBe('Luis');
    } finally {
      renders.mockRestore();
      vi.useRealTimers();
    }
  });

  it('keeps controls open between selectors and preserves filters after outside dismissal', async () => {
    await mount('/?tab=standings');
    const trigger = panel().querySelector<HTMLButtonElement>(
      '.problem-controls-trigger'
    )!;
    await act(async () => trigger.click());
    await act(async () => control('Difficulty').focus());
    await select('Difficulty', 'hard');
    await act(async () => control('Priority').focus());
    expect(trigger.getAttribute('aria-expanded')).toBe('true');
    expect(names()).toContain('Must');
    expect(names()).not.toContain('Starter');
    await act(async () => {
      container
        .querySelector('h1')!
        .dispatchEvent(new Event('pointerdown', { bubbles: true }));
    });
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    await act(async () => trigger.click());
    expect(control('Difficulty').value).toBe('hard');
  });

  it('dismisses controls on Escape and when focus leaves the group', async () => {
    await mount('/?tab=standings');
    const trigger = panel().querySelector<HTMLButtonElement>(
      '.problem-controls-trigger'
    )!;
    await act(async () => trigger.click());
    await act(async () => {
      const difficulty = control('Difficulty');
      difficulty.focus();
      difficulty.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })
      );
    });
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(trigger);
    await act(async () => trigger.click());
    await act(async () => control('Priority').focus());
    await act(async () =>
      panel().querySelector<HTMLButtonElement>('.btn-toggle-all-topics')!.focus()
    );
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
  });

  it('resizes a saved query when standings becomes visible', async () => {
    let notifyResize = () => {};
    const disconnect = vi.fn();
    vi.stubGlobal(
      'ResizeObserver',
      class {
        constructor(callback: () => void) {
          notifyResize = callback;
        }
        observe() {}
        disconnect = disconnect;
      }
    );
    // jsdom has no layout: model the browser reporting zero under a hidden panel.
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (
      this: HTMLElement
    ) {
      return DOMRect.fromRect({ width: this.closest('[hidden]') ? 0 : 120 });
    });
    try {
      await mount('/?tab=problems&q=%40luis');
      await switchTab('standings');
      await act(async () => notifyResize());
      const chip = panel().querySelector<HTMLElement>('.scoreboard-search-controls')!;
      expect(chip.style.width).toContain('216px');
      expect(panel().querySelector('.scoreboard-search-trigger')?.textContent).toContain(
        '@luis'
      );
      expect(panel().querySelectorAll('.student-name-text')).toHaveLength(1);
      await act(async () => root.render(null));
      expect(disconnect).toHaveBeenCalled();
    } finally {
      vi.restoreAllMocks();
    }
  });

  it('toggles the search with the magnifier without clearing the applied query', async () => {
    await mount('/');
    const trigger = panel().querySelector<HTMLButtonElement>(
      '.scoreboard-search-trigger'
    )!;
    const input = panel().querySelector<HTMLInputElement>('input[type="search"]')!;

    await act(async () => trigger.click());
    expect(input.hidden).toBe(false);
    await act(async () => trigger.click());
    expect(input.hidden).toBe(true);
    expect(document.activeElement).toBe(trigger);

    await search('@luis');
    await act(async () => trigger.click());
    await act(async () => trigger.click());
    expect(input.hidden).toBe(true);
    expect(trigger.getAttribute('aria-expanded')).toBe('false');
    expect(trigger.textContent).toContain('@luis');
    expect(panel().querySelectorAll('.student-name-text')).toHaveLength(1);
    expect(new URLSearchParams(router.state.location.search).get('q')).toBe('@luis');

    await act(async () => trigger.click());
    expect(input.hidden).toBe(false);
    expect(input.value).toBe('@luis');
    expect(document.activeElement).toBe(input);
  });

  it('edits and clears a compact search in the standings toolbar without losing filters', async () => {
    await mount('/');
    const searchRegion = panel().querySelector('[role="search"]');
    expect(searchRegion).not.toBeNull();
    const trigger = searchRegion!.querySelector<HTMLButtonElement>(
      'button[aria-controls]'
    )!;
    const input = searchRegion!.querySelector<HTMLInputElement>('input')!;
    expect(input.hidden).toBe(true);

    await select('Priority', 'essential');
    await search('@luis');
    expect(input.hidden).toBe(true);
    expect(trigger.textContent).toContain('@luis');
    expect(document.activeElement).toBe(trigger);
    expect(names()).toEqual(['Core', 'Must', 'Flow']);
    expect(panel().querySelectorAll('.student-name-text')).toHaveLength(1);

    await act(async () => trigger.click());
    expect(document.activeElement).toBe(input);
    expect(input.value).toBe('@luis');
    await act(async () => control('Difficulty').focus());
    expect(input.hidden).toBe(true);
    expect(document.activeElement).toBe(control('Difficulty'));

    await act(async () =>
      searchRegion!
        .querySelector<HTMLButtonElement>('[aria-label="Clear search"]')!
        .click()
    );
    expect(input.hidden).toBe(false);
    expect(document.activeElement).toBe(input);
    expect(panel().querySelectorAll('.student-name-text')).toHaveLength(2);
    expect(control('Priority').value).toBe('essential');
  });

  it('keeps the chosen priority order when moving between Problems and Standings', async () => {
    await mount();
    await select('Order within topics', 'priority-essential-first');
    const expected = ['Unknown', 'Must', 'Core', 'Starter', 'Legacy', 'Flow', 'BFS'];
    expect(names()).toEqual(expected);
    await switchTab('standings');
    expect(names()).toEqual(expected);
    expect(control('Order within topics').value).toBe('priority-essential-first');
    await switchTab('problems');
    expect(names()).toEqual(expected);
  });

  it('shares combined difficulty and priority filters without changing topic order or class totals', async () => {
    await mount('/');
    expect(control('Order within topics').value).toBe('id-highest-first');
    await select('Difficulty', 'hard');
    await select('Priority', 'essential');
    // DP stays first even though its first remaining problem has ID 5, after grafos' 3.
    expect(names()).toEqual(['Must', 'Flow']);
    expect(panel().querySelector('.problems-count-badge')?.textContent).toContain(
      '2 of 7'
    );
    expect(
      Array.from(
        panel().querySelectorAll('.total-ac-count-cell'),
        (element) => element.textContent
      )
    ).toEqual(['4', '1']);
    await switchTab('problems');
    expect(names()).toEqual(['Must', 'Flow']);
    expect(control('Difficulty').value).toBe('hard');
    expect(control('Priority').value).toBe('essential');
    expect(panel().querySelector('[role="meter"]')?.getAttribute('aria-valuemax')).toBe(
      '2'
    );
    await select('Difficulty', 'easy');
    expect(names()).toEqual([]);
    await act(async () => {
      panel().querySelector<HTMLButtonElement>('.btn-reset-filters')!.click();
    });
    expect(names()).toHaveLength(7);
    await switchTab('standings');
    expect(names()).toHaveLength(7);
    expect(control('Difficulty').value).toBe('all');
    expect(control('Priority').value).toBe('all');
  });

  it('uses priority within solved and pending groups and restores normal order on the third student click', async () => {
    await mount('/');
    await select('Order within topics', 'priority-essential-first');
    await clickStudent('Jorge');
    // His fully solved grafos topic leads; within DP, solved Core precedes Legacy.
    expect(names()).toEqual([
      'Flow',
      'BFS',
      'Core',
      'Legacy',
      'Must',
      'Starter',
      'Unknown',
    ]);
    expect(control('Order within solved/pending groups').value).toBe(
      'priority-essential-first'
    );
    await clickStudent('Jorge');
    expect(names()).toEqual([
      'Must',
      'Starter',
      'Core',
      'Legacy',
      'Unknown',
      'Flow',
      'BFS',
    ]);
    await clickStudent('Jorge');
    expect(names()).toEqual([
      'Unknown',
      'Must',
      'Core',
      'Starter',
      'Legacy',
      'Flow',
      'BFS',
    ]);
    expect(control('Order within topics').value).toBe('priority-essential-first');
  });

  it('changes the difficulty tie-breaker across tabs without discarding the selected student', async () => {
    await mount('/');
    await clickStudent('Jorge');
    await switchTab('problems');
    await select('Order within topics', 'difficulty-hard-first');
    expect(names()).toEqual([
      'Unknown',
      'Legacy',
      'Must',
      'Core',
      'Starter',
      'Flow',
      'BFS',
    ]);
    await switchTab('standings');
    expect(names()).toEqual([
      'Flow',
      'BFS',
      'Legacy',
      'Core',
      'Must',
      'Starter',
      'Unknown',
    ]);
    expect(control('Order within solved/pending groups').value).toBe(
      'difficulty-hard-first'
    );
  });

  it('expands and collapses all topics independently in each tab', async () => {
    await mount('/');
    await toggleAllTopics();
    expect(names()).toEqual([]);
    await switchTab('problems');
    expect(names()).toHaveLength(7);
    await toggleAllTopics();
    expect(names()).toEqual([]);
    await switchTab('standings');
    expect(names()).toEqual([]);
    await toggleAllTopics();
    expect(names()).toHaveLength(7);
    await switchTab('problems');
    expect(names()).toEqual([]);
    await toggleAllTopics();
    expect(names()).toHaveLength(7);
  });

  it.each(['standings', 'problems'] as const)(
    'preserves hidden topic collapse state when bulk actions target filtered topics in %s',
    async (tab) => {
      await mount(`/?tab=${tab}`);
      const mathTopic = Array.from(
        panel().querySelectorAll<HTMLButtonElement>(
          '.topic-header-btn, .problem-topic-header-btn'
        )
      ).find((button) => button.textContent?.includes('math'))!;
      await act(async () => mathTopic.click());
      expect(names()).not.toContain('Unknown');

      await select('Difficulty', 'medium');
      expect(names()).toEqual(['Core']);
      await toggleAllTopics();
      await select('Difficulty', 'all');
      expect(names()).toEqual(['Flow', 'BFS']);

      await select('Difficulty', 'medium');
      await toggleAllTopics();
      expect(names()).toEqual(['Core']);
      await select('Difficulty', 'all');
      expect(names()).toEqual(['Core', 'Must', 'Starter', 'Legacy', 'Flow', 'BFS']);
    }
  );

  it.each(['standings', 'problems'] as const)(
    'keeps the expand/collapse control visible for one or zero filtered topics in %s',
    async (tab) => {
      await mount(`/?tab=${tab}`);
      await select('Difficulty', 'medium');
      expect(names()).toEqual(['Core']);
      expect(
        panel().querySelector<HTMLButtonElement>('.btn-toggle-all-topics')?.disabled
      ).toBe(false);
      await toggleAllTopics();
      expect(names()).toEqual([]);
      await toggleAllTopics();
      expect(names()).toEqual(['Core']);

      await select('Priority', 'discouraged');
      expect(names()).toEqual([]);
      const button = panel().querySelector<HTMLButtonElement>('.btn-toggle-all-topics');
      expect(button).not.toBeNull();
      expect(button?.disabled).toBe(true);
      expect(button?.title).toBe('No topics to expand or collapse');

      await select('Priority', 'all');
      expect(names()).toEqual(['Core']);
      expect(
        panel().querySelector<HTMLButtonElement>('.btn-toggle-all-topics')?.disabled
      ).toBe(false);
    }
  );

  it('intersects shared filters with standings search without filtering Problems or redefining student rank', async () => {
    await mount('/');
    await select('Priority', 'essential');
    await search('@luis #3');
    expect(names()).toEqual(['Flow']);
    expect(
      panel().querySelector('.col-student-header')?.classList.contains('rank-2-header')
    ).toBe(true);
    expect(panel().querySelector('.total-ac-count-cell')?.textContent).toBe('1');
    await switchTab('problems');
    expect(names()).toEqual(['Core', 'Must', 'Flow']);
    await switchTab('standings');
    expect(names()).toEqual(['Flow']);
    await search('');
    expect(names()).toEqual(['Core', 'Must', 'Flow']);
    expect(control('Priority').value).toBe('essential');
  });

  it('temporarily expands search matches and restores the saved collapse state when search clears', async () => {
    await mount('/');
    await toggleAllTopics();
    await search('@luis');
    expect(names()).toHaveLength(7);
    expect(
      panel().querySelector<HTMLButtonElement>('.btn-toggle-all-topics')?.disabled
    ).toBe(true);
    await search('');
    expect(names()).toEqual([]);
    await toggleAllTopics();
    expect(names()).toHaveLength(7);
  });

  it('switches between ID highest first and lowest first across tabs', async () => {
    await mount('/');
    expect(control('Order within topics').value).toBe('id-highest-first');
    expect(names()).toEqual([
      'Unknown',
      'Core',
      'Must',
      'Starter',
      'Legacy',
      'Flow',
      'BFS',
    ]);
    await select('Order within topics', 'id-lowest-first');
    expect(names()).toEqual([
      'Legacy',
      'Starter',
      'Must',
      'Core',
      'BFS',
      'Flow',
      'Unknown',
    ]);
    await switchTab('problems');
    expect(control('Order within topics').value).toBe('id-lowest-first');
    expect(names()).toEqual([
      'Legacy',
      'Starter',
      'Must',
      'Core',
      'BFS',
      'Flow',
      'Unknown',
    ]);
    await select('Order within topics', 'id-highest-first');
    expect(names()).toEqual([
      'Unknown',
      'Core',
      'Must',
      'Starter',
      'Legacy',
      'Flow',
      'BFS',
    ]);
  });

  it('resets shared controls and student sorting when changing class', async () => {
    await mount('/');
    await select('Priority', 'essential');
    await select('Order within topics', 'difficulty-hard-first');
    await clickStudent('Jorge');
    await toggleAllTopics();
    await act(async () => {
      await router.navigate('/?class=avanzados');
    });
    expect(control('Priority').value).toBe('all');
    expect(control('Order within topics').value).toBe('id-highest-first');
    expect(names()).toEqual([
      'Unknown',
      'Core',
      'Must',
      'Starter',
      'Legacy',
      'Flow',
      'BFS',
    ]);
    expect(panel().querySelector('[aria-sort="descending"]')).toBeNull();
  });
});

describe('weekly standings', () => {
  const ac = '2026-01-07T12:00:00Z';
  const earlier = '2025-12-24T12:00:00Z';
  function withHistory() {
    apiClient.defaults.adapter = async (config) => ({
      config,
      status: 200,
      statusText: 'OK',
      headers: {},
      data: {
        ...classData,
        users: [
          { userId: 'a', solved: [8, 2], solvedAt: { 8: ac, 2: ac } },
          { userId: 'b', solved: [1, 2], solvedAt: { 1: ac, 2: ac } },
          { userId: 'c', solved: [4], solvedAt: { 4: ac } },
          { userId: 'd', solved: [5], solvedAt: { 5: earlier } },
        ],
      },
    });
  }
  it('follows the current week at Mexico City Monday midnight without a data change', async () => {
    vi.useFakeTimers();
    try {
      vi.setSystemTime(new Date('2026-01-12T05:59:59Z'));
      withHistory();
      await mount('/?tab=weekly');
      const select = panel().querySelector('select')!;
      expect(panel().querySelector('#week-zone')?.textContent).toBe('Mexico City time');
      expect(select.selectedOptions[0].textContent).toBe('Jan 5, 2026 – Jan 11, 2026');
      expect(select.value).toBe('2026-01-05');
      act(() => {
        vi.advanceTimersByTime(1000);
      });
      expect(select.value).toBe('2026-01-12');
      expect(panel().textContent).toContain('No problems solved');
      expect(router.state.location.search).toBe('?tab=weekly');
      act(() => {
        vi.advanceTimersByTime(7 * 24 * 60 * 60 * 1000);
      });
      expect(select.value).toBe('2026-01-19');
    } finally {
      vi.useRealTimers();
    }
  });

  it('rolls over at Mexico City midnight despite the US spring clock change', async () => {
    vi.useFakeTimers();
    try {
      const start = new Date('2026-03-02T06:00:00Z');
      const next = new Date('2026-03-09T06:00:00Z');
      vi.setSystemTime(start);
      withHistory();
      await mount('/?tab=weekly');
      const select = panel().querySelector('select')!;
      expect(select.value).toBe('2026-03-02');

      act(() => {
        vi.advanceTimersByTime(next.getTime() - start.getTime() - 1);
      });
      expect(select.value).toBe('2026-03-02');

      act(() => {
        vi.advanceTimersByTime(1);
      });
      expect(select.value).toBe('2026-03-09');
      expect(router.state.location.search).toBe('?tab=weekly');
    } finally {
      vi.useRealTimers();
    }
  });

  it('catches up on resume while keeping the selected week', async () => {
    vi.useFakeTimers();
    try {
      vi.setSystemTime(new Date('2026-01-12T05:59:00Z'));
      withHistory();
      await mount('/?tab=weekly&week=2026-01-05');
      const select = panel().querySelector('select')!;
      const next = panel().querySelector<HTMLButtonElement>('[aria-label="Next week"]')!;
      expect(next.disabled).toBe(true);
      vi.setSystemTime(new Date('2026-01-20T18:00:00Z'));
      act(() => {
        document.dispatchEvent(new Event('visibilitychange'));
      });
      expect(select.options[0].value).toBe('2026-01-19');
      expect(select.value).toBe('2026-01-05');
      expect(next.disabled).toBe(false);
      expect(panel().querySelector('.weekly-row')?.textContent).toBe('1👑a2');
    } finally {
      vi.useRealTimers();
    }
  });

  it('opens the tab for legacy data without inventing scores', async () => {
    await mount('/');
    const tab = container.querySelector<HTMLButtonElement>('#tab-weekly')!;
    expect(tab.textContent).toContain('Weekly Standings');
    await act(async () => tab.click());
    expect(panel().textContent).toContain('Weekly history is unavailable');
    expect(router.state.location.search).toContain('tab=weekly');
  });

  it('shares medals and expands independent lists in ID order', async () => {
    withHistory();
    await mount('/?tab=weekly&week=2026-01-05');
    const rows = panel().querySelectorAll<HTMLButtonElement>('.weekly-row');
    expect(Array.from(rows, (row) => row.textContent)).toEqual([
      '1👑a2',
      '1👑b2',
      '3🥉c1',
      '4d0',
    ]);
    expect(rows[3].disabled).toBe(true);
    await act(async () => {
      rows[0].click();
      rows[1].click();
    });
    const lists = panel().querySelectorAll('.weekly-problems');
    expect(lists).toHaveLength(2);
    expect(
      Array.from(
        lists[0].querySelectorAll('.problem-code-badge'),
        (node) => node.textContent
      )
    ).toEqual(['[#02]', '[#08]']);
    await act(async () => rows[0].click());
    expect(rows[0].getAttribute('aria-expanded')).toBe('false');
    expect(rows[1].getAttribute('aria-expanded')).toBe('true');
  });

  it('navigates gaps, resets expansion and restores the week through browser history', async () => {
    withHistory();
    await mount('/?tab=weekly&week=2026-01-05&class=basicos#scores');
    const click = async (selector: string) => {
      await act(async () => panel().querySelector<HTMLButtonElement>(selector)!.click());
    };
    await click('.weekly-row');
    await click('[aria-label="Previous week"]');
    expect(panel().textContent).toContain('No problems solved');
    expect(router.state.location.search).toContain('week=2025-12-29');
    expect(router.state.location.search).toContain('class=basicos');
    expect(router.state.location.hash).toBe('#scores');
    await click('[aria-label="Next week"]');
    expect(panel().querySelector('.weekly-problems')).toBeNull();
    const select = panel().querySelector('select')!;
    await act(async () => {
      select.value = '2025-12-22';
      select.dispatchEvent(new Event('change', { bubbles: true }));
    });
    expect(
      panel().querySelector<HTMLButtonElement>('[aria-label="Previous week"]')!.disabled
    ).toBe(true);
    expect(panel().querySelector('.weekly-row')?.textContent).toBe('1👑d1');
    await act(async () => router.navigate(-1));
    expect(select.value).toBe('2026-01-05');
  });

  it('falls back to the current week for invalid links and prevents future navigation', async () => {
    withHistory();
    await mount('/?tab=weekly&week=bad');
    expect(panel().querySelector('select')?.selectedIndex).toBe(0);
    expect(
      panel().querySelector<HTMLButtonElement>('[aria-label="Next week"]')!.disabled
    ).toBe(true);
  });
});
