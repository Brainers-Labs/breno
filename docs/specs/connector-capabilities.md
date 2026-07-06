# Connector Capabilities Specification

## Overview
Every connector exposes a `ConnectorCapabilities` struct that advertises what it supports. The framework reads these flags at runtime to determine which object types to include in sync cycles. **Capabilities are never inferred by provider type.**

## Capability Matrix

| Capability              | Slack | Notion | GitHub | Drive | Jira | Teams |
|-------------------------|-------|--------|--------|-------|------|-------|
| SupportsOAuth           | ✅    | ✅     | ✅     | ✅    | ✅   | ✅    |
| SupportsAPIKey          |       |        |        |       |      |       |
| SupportsPAT             |       | ✅     | ✅     |       | ✅   |       |
| SupportsPolling         | ✅    | ✅     | ✅     | ✅    | ✅   | ✅    |
| SupportsWebhook         | ✅    |        | ✅     | ✅    | ✅   | ✅    |
| SupportsRealtime        |       |        |        |       |      |       |
| SupportsIncremental     | ✅    | ✅     | ✅     | ✅    | ✅   | ✅    |
| SupportsAttachments     | ✅    | ✅     |        | ✅    |      | ✅    |
| SupportsSearch          |       |        |        |       |      |       |
| SupportsDeleteEvents    | ✅    |        | ✅     | ✅    |      |       |
| SupportsUsers           | ✅    |        |        |       |      | ✅    |
| SupportsChannels        | ✅    |        |        |       |      | ✅    |

## Engine Integration
The `SyncEngine.resolveObjectTypes()` inspects capabilities to build the list of object types for each sync run. This means organizations can disable Slack message sync without any code change.
