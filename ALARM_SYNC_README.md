# Loop — Alarm synchronization proposal

Status: Proposed architecture (documentation only; the existing API remains unchanged).

## Context and decision

Loop is a local-first iOS alarm application. Apple AlarmKit (AlarmManager) executes scheduled alarms on the device. PostgreSQL should act as a durable backup of the user's alarm configurations, rather than a second independent alarm scheduler.

Prefer one idempotent collection-level synchronization operation over separate backend create, update and delete operations for every local alarm action. Retain a read endpoint for restoration. This assumes one primary device per account for the MVP; cross-device editing requires an explicit conflict-resolution policy.

## Current API

See `api/openapi.yaml`:

| Operation | Current endpoint | Proposed outcome |
| --- | --- | --- |
| List alarms | GET /api/v1/alarms | Keep for restore |
| Create | POST /api/v1/alarms | Replace with sync |
| Retrieve one | GET /api/v1/alarms/{alarmID} | Remove if no independent consumer needs it |
| Update | PUT /api/v1/alarms/{alarmID} | Replace with sync |
| Delete | DELETE /api/v1/alarms/{alarmID} | Replace with sync |
| Disable all | POST /api/v1/alarms/disable-all | Replace with sync if the sign-out use case is handled safely |

## Why simplify?

- Local edits and scheduling do not require a successful network request.
- A single authenticated write contract centralizes validation, ownership, reconciliation, transaction handling, retries and error responses instead of duplicating them across handlers.
- Multiple edits can be coalesced into one request; repeated submissions of the same snapshot do not create duplicate alarms.
- Fewer HTTP handlers, request models and integration-test paths reduce maintenance overhead. Local scheduling tests, server validation and integration tests remain necessary; synchronization introduces its own edge cases that must be covered.
- Loop's MVP does not require independent remote alarm editing. Adding a separate CRUD surface before that requirement exists increases complexity without a corresponding product benefit.

This is not universally more efficient: snapshots transfer more data than single-record edits and require careful deletion and conflict semantics. The trade-off is appropriate for a small per-user collection with infrequent configuration changes.

## Proposed contract

- `GET /api/v1/alarms`: retrieve the last accepted configuration snapshot for restoration.
- `PUT /api/v1/alarms/sync`: replace the authenticated user's configuration collection atomically. An empty array intentionally clears the collection only after initialization and a successful read of the local store. A missing or malformed array must be rejected, never interpreted as an empty collection.
- Identify each logical alarm using a stable client-generated UUID. The existing server-generated numeric ID and device-local AlarmKit scheduled ID are separate concerns; migrate the schema and DTOs explicitly and keep existing records intact.
- Use the existing configuration fields: hour, minute, repeatDays, label, sound, snoozeEnabled and isEnabled. Derive isRepeating from repeatDays as the current server does. Preserve wall-clock semantics.
- Example proposed body (not the currently implemented OpenAPI contract):

```json
{
  "baseRevision": 4,
  "alarms": [
    {
      "clientId": "c70ed2eb-5b03-4c4a-9a7f-adcb5b90e425",
      "hour": 7,
      "minute": 30,
      "repeatDays": ["monday", "wednesday", "friday"],
      "label": "Gym",
      "sound": "default",
      "snoozeEnabled": true,
      "isEnabled": true
    }
  ]
}
```

Return the accepted revision and/or authoritative snapshot. Reject stale conflicting revisions (e.g. 409); an identical retry must succeed without duplicate records or unintended changes. Apply validation, upserts and removals in a single transaction scoped to the authenticated user. Serialize overlapping writes or use optimistic concurrency. Define collection size limits.

## iOS flow

1. Persist the desired configuration in an account-scoped local store, including disabled alarms and stable IDs.
2. Schedule, cancel or reschedule the relevant alarm via AlarmManager. Handle permission and scheduling failures explicitly; local desired configuration and actual scheduling status are distinct.
3. Mark the configuration dirty and enqueue the latest snapshot. Debounce/coalesce changes; persist pending work across process restarts.
4. Observe AlarmManager.alarmUpdates to reconcile actual scheduled state with the local configuration. Do not send a server write for every transient state update (e.g. snooze or ringing) when the durable configuration is unchanged.
5. Retry failed syncs with backoff and perform reconciliation on launch/foreground and when connectivity returns. A background observer is not a guarantee of delivery while the app is suspended or terminated.
6. On reinstall or a new device, first fetch the backup before any outbound snapshot. Restore configuration, then schedule enabled alarms as permitted; do not silently overwrite a non-empty backup with an uninitialized local list.
7. For sign-out, cancel local scheduled alarms as appropriate, isolate account-local pending work and keep the backup available. If product policy requires disabling the saved alarms too, persist/synchronize that explicit change before clearing credentials; do not confuse device cancellation with account deletion.

## Important AlarmKit distinction

AlarmManager is authoritative for alarms actually scheduled on the device; it is not the complete durable configuration store. Disabled alarms may not appear in its list. Apple also documents that a finished one-shot alarm disappears from the daemon. Do not interpret every missing AlarmKit entry as user deletion. Retain configurations according to product policy and record alarm executions and Morning Lock/task statistics separately from the configuration snapshot; a snapshot alone cannot distinguish every missed, fired, canceled or deleted alarm.

Apple references:
- [AlarmManager](https://developer.apple.com/documentation/alarmkit/alarmmanager)
- [AlarmManager.alarms](https://developer.apple.com/documentation/alarmkit/alarmmanager/alarms)

## Minimum test strategy

Use shared validation tests rather than duplicating assertions per CRUD handler. Cover:
- authenticated ownership and isolation;
- initial restore, intentional empty sync, create/update/remove/disable in a snapshot;
- invalid or duplicate IDs and invalid configuration fields;
- atomic rollback on a failed write, repeated identical requests and conflicting revisions;
- offline edits and retry after lost responses, out-of-order requests and app relaunch;
- AlarmKit failure or missing authorization, one-shot completion, disabled alarms, and sign-out/account switching.

## Migration plan

1. Add stable logical alarm IDs, revision handling and the sync DTO/endpoint; preserve existing numeric IDs and user data during migration.
2. Implement persistent local configuration and a sync service on iOS; update the API client and OpenAPI specification.
3. Validate offline, restore, idempotency and account-isolation behavior with tests on the physical device and API.
4. Retire redundant endpoints only after all released clients and any other consumers migrate. Keep the existing contract during rollout.

## Infrastructure implication

This model does not require specialized cloud infrastructure. A single appropriately sized VPS running the Go API and PostgreSQL is a reasonable starting point, provided TLS, monitoring, database backups stored off-server, recovery testing and security updates are handled. Scale when measured resource usage, latency, reliability requirements or operational burden justify it.
