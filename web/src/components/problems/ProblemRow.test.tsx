// @vitest-environment jsdom
import { renderToStaticMarkup } from 'react-dom/server';
import { MemoryRouter } from 'react-router';
import { expect, it } from 'vitest';
import { resolvePriorityPresentation } from '@/presentation/priority';
import { ProblemRow } from './ProblemRow';

it('keeps catalog details and replaces progress with the topic in weekly rows', () => {
  const props = {
    priorityPresentation: resolvePriorityPresentation('avanzados'),
    problem: {
      id: 7,
      createdAt: '2026-01-01T00:00:00Z',
      name: 'Dijkstra',
      url: 'https://example.com/7',
      priority: 'supplementary',
      difficulty: 'easy',
      topic: 'Graphs',
    },
  };
  const catalog = document.createElement('div');
  catalog.innerHTML = renderToStaticMarkup(
    <MemoryRouter>
      <ProblemRow {...props} totalStudents={8} />
    </MemoryRouter>
  );
  const weekly = document.createElement('div');
  weekly.innerHTML = renderToStaticMarkup(<ProblemRow {...props} variant="weekly" />);
  for (const selector of ['.problem-list-id', '.problem-list-details']) {
    expect(weekly.querySelector(selector)?.outerHTML).toBe(
      catalog.querySelector(selector)?.outerHTML
    );
  }
  expect(weekly.querySelector('.badge-easy')?.textContent).toBe('[#07]');
  expect(weekly.querySelector('a')?.href).toBe(props.problem.url);
  expect(weekly.querySelector('.problem-priority-label')?.textContent).toBe(
    '⭐ For PDA Champ'
  );
  expect(weekly.querySelector('.problem-list-topic')?.textContent).toBe('Graphs');
  expect(weekly.querySelector('.problem-list-solves-link')).toBeNull();
  expect(catalog.querySelector('[role="meter"]')).not.toBeNull();
  expect(catalog.querySelector('.problem-list-topic')).toBeNull();
});
