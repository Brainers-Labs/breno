---
name: Live KPI Dashboard
description: Publish an HTML dashboard of the team's key metrics with trend charts, built from connected data and the workspace's records.
category: Research & Analysis
tag: Artifacts
---

# Live KPI dashboard

Use for "build a dashboard of…" or a weekly routine that refreshes one.

## Steps
1. Confirm the metrics (default: the ones the workspace already reports on). For each, find the data source and the latest values with dates.
2. Build one self-contained HTML page: a header with the date range, a row of KPI tiles (value, change vs. previous period), and one simple chart per metric (inline SVG bars or lines).
3. Add a "Sources" footer listing where each number came from.
4. Publish it with breno:artifact_publish (kind "dashboard"). It stays private until a person shares it.

## Rules
- No made-up numbers: a metric without data shows "no data" instead.
- Neutral, readable styling; follow the brand profile's colors when there is one.
