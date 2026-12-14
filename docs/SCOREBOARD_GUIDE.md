# Scoreboard User Guide

Open a class's interactive scoreboard with `!score [class_code]`. If `class_code` is omitted, Hurion uses the class linked to the current Discord channel. The scoreboard has three views, **Standings**, **Weekly Standings**, and **Problems**.

## Standings

Standings lists students by solved-problem count, with problem columns grouped by topic. Click a student's name to cycle through that student's view:

1. **Top ACs** puts solved problems first within each topic.
2. **Backlog first** puts unsolved problems first.
3. Click the same name again to return to the default order.

The order selector controls the problem order within each topic and breaks ties within the solved or pending groups.

### Search

Use the search control above the standings. Press **Enter** to apply the query. A query stays visible as a compact chip when the input closes; clear it to remove the search. The search affects students and problem columns independently.

| Search text | What it matches |
|---|---|
| `@jorge` | Students whose display name or Discord ID contains `jorge`. |
| `t:grafos` or `topic:grafos` | Problems whose topic contains `grafos`. |
| `#12` | The problem with exactly ID `12`. |
| `solved:12` | Students who solved problem `12`; this does not hide problem columns. |
| `shortest path` | Problems whose name contains the phrase `shortest path`. |
| `solved:12 + solved:18` | Students who solved problem `12` or `18`. |

Search ignores letter case and accents. Topic search also ignores underscores. Repeated topic terms are alternatives; a topic, title, and ID restriction in the same branch must all match. For students, `@name` matches display names or Discord IDs and narrows matching solves; repeated `@name` terms match any listed name, while repeated `solved:` terms require all listed problems. Use `+` for alternatives; an `@name` filter applies to each `solved:` alternative. For example, `@jorge solved:12` matches Jorge only if they solved problem 12, while `t:grafos #12` shows problem 12 only if its topic also matches `grafos`.

Invalid problem IDs are reported below the search control. Use a positive numeric ID after `#` or `solved:`.

## Weekly Standings

Open **Weekly Standings** to see the current week. Use the arrows to move one week at a time or pick a date range from the menu. The menu includes inactive weeks back to the earliest recorded AC. Changing weeks closes expanded rows.

All viewers use **Mexico City time** (`America/Mexico_City`), shown below the selector. Each week begins on Monday at midnight and includes all of Sunday. An AC at exactly midnight on Monday belongs to the new week.

Each problem counts once per student, regardless of when it entered the catalog. Standings searches and catalog filters have no effect on weekly scores.

- **Student proposals** count only after approval. If you propose a solve on Sunday and a mentor approves it on Monday, it counts toward Sunday’s week. The previous week’s standings can therefore change.
- **Mentor entries** count when the mentor adds them, including batch entries.
- **Existing solves** keep their recorded dates. Older pending proposals without a recorded submission time use the approval date.

Your place is one plus the number of students with a higher weekly score. For scores of 5, 5, and 4, both leaders get a crown and the third student gets bronze. Students with zero solves receive no medal. If nobody solved a problem, the view displays a message.

Select a student's row to see their solves in ascending ID order. Each problem keeps its difficulty badge, link, and class-specific priority label from **Problems**, with the topic on the right. You can open several rows together.

To share a specific week, copy the URL after selecting it. For example, `/?class=avanzados&tab=weekly&week=2026-12-07` opens December 7–13. The `week` value is the Monday date in Mexico City, written as `YYYY-MM-DD`. An unavailable date opens the current week.

With no `week` parameter, the selector advances automatically at Monday midnight and catches up when you return to the tab. A week you explicitly select stays selected.

If weekly history is unavailable, the class may still be using an older export. **Standings** and **Problems** remain available.

### Example from Avanzados

Ana and Jorge share first place with two solves each. Carlos ranks third. Ana’s expanded row shows both problems with their priority labels and topics.

![Weekly Standings on desktop with two students tied for first place](images/weekly-desktop.png)

[View the same standings on mobile](images/weekly-mobile.png)

## Problems

Problems shows the class catalog grouped by topic. The difficulty and priority filters apply to Standings and Problems. The order selector is shared when switching between Standings and Problems; changing classes resets these controls.

The difficulty filter offers Easy, Medium, and Hard. The priority filter offers Essential, Recommended, Supplementary, Not Required, and Discouraged. The sort menu offers highest or lowest ID first, easy or hard difficulty first, and priority from most recommended to least recommended or in reverse. Problems without difficulty or priority sort last. In the default Standings order and in Problems, topic groups follow the highest ID they contain; choosing lowest ID first orders topics by their lowest ID. When sorting a student's Standings, topics instead follow that student's solved or pending counts.

Use **Expand All** or **Collapse All** to control every visible topic, or toggle a topic by its heading. In Standings, an active search temporarily expands all visible topics; clearing the search restores their previous collapsed state. Difficulty and priority filters alone do not expand topics. The count shows how many problems match the current filters.

## Narrow screens

The problem column starts narrower on mobile and can still be resized with its handle. Double-click the handle to reset its width. When the handle is focused, use the arrow keys to adjust the width.
