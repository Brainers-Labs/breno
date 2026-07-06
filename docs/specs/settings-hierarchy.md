# Settings Hierarchy Specification

## Company Brain — Phase 2.10

---

## 1. Inherited Settings Model
To support overrides at multiple tenant layers, settings resolve sequentially:

```
Global System Configurations
            │
            ▼
Organization Specific Settings Overrides
            │
            ▼
User Preferences (Active User Context)
```

---

## 2. Resolving Rules & Merging
- When a user retrieves their configurations, the settings service queries:
  1. Base settings from `system_configuration` where key is `global_settings`.
  2. Overwrites matching keys from `organization_settings` for the user's organization.
  3. Overwrites matching keys from `user_settings` for the active user.
- Allows tenants to configure rate limits, session times, or default providers while letting individual users customize notification paths.
