# Scheduler Specification

## Overview
The Connector Scheduler is isolated from the provider adapters. Polling logic **never lives inside a connector**; the Scheduler owns all interval management.

## Supported Sync Policies
| Policy       | Interval      | Notes                          |
|--------------|---------------|--------------------------------|
| Realtime     | 1 minute      | Closest to real-time polling   |
| EveryMinute  | 1 minute      |                                |
| EveryHour    | 1 hour        |                                |
| EveryDay     | 24 hours      |                                |
| ManualOnly   | Never         | Requires explicit API trigger  |
| WebhookOnly  | Never         | Driven entirely by events      |
| Disabled     | Never         | Connector is paused            |

## Staggering
On first registration, polling is offset by `interval` to prevent a thundering herd effect at startup. Future versions will add per-connector random jitter offsets.

## Concurrency
The scheduler dispatches each due sync as a separate goroutine. Worker pool limits will be added in v1.1.

## Pause / Resume
Individual connectors can be paused/resumed via `Scheduler.Pause(id)` and `Scheduler.Resume(id)` without removing the schedule entry.
