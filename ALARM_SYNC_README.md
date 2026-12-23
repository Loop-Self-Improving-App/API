# Loop — Alarm synchronization

Status: implemented in the API and the iOS app.

## Decision

The phone owns the alarms. AlarmKit rings them and the app saves them locally, so
editing an alarm never needs the network. The server only keeps the latest copy, as
a backup and for statistics. Create, update, delete and disable-all endpoints were
removed because nothing edits alarms on the server.

## Contract

- `GET /api/v1/alarms` returns the backup, used to restore after signing in.
- `PUT /api/v1/alarms` replaces the whole backup in one transaction. An alarm that is
  left out is deleted, an empty list clears the backup, and a missing list is rejected.

The phone creates each alarm's UUID, and AlarmKit uses the same one. See
`api/openapi.yaml` for the fields.

## How the app syncs

1. A change is saved on the phone and marked as unsent.
2. When the app is opened or left, unsent changes are uploaded. A failed upload stays
   marked and is tried again next time.
3. The first sync after signing in loads the backup before it uploads anything, so a new
   phone cannot erase it.
4. Signing out uploads unsent changes, cancels the alarms on the phone and clears the
   local copy. Signing in again restores them.

## Limits

- One phone per account. With two phones, the last one to sync wins.
- Only the current alarms are stored. Whether someone got up or snoozed is not, and needs
  its own table.

## Upgrading a database

Alarm IDs changed from numbers to UUIDs, which `AutoMigrate` cannot convert. Drop the
old table once before starting this version; it is created again on start:

```sql
DROP TABLE alarms;
```
