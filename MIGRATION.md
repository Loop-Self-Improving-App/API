# Repository migration

Imported from https://github.com/frontend-alex/Loop at `fc65adf639146c6f4af76e997820ce3dd8d20b90` (`main`), 30 November 2026.

This repository starts with branch-specific migration commits. The original repository retains the complete prior commit, pull-request and issue history. The `develop` import descends from the `main` import so future release pull requests have a shared base.

Application sources retain their original branch state. Common deployment wiring fixes from the old `develop` branch were applied to both API branches while adapting the repository root. Machine-specific Xcode user state and the committed debug token were excluded from the iOS import.

Cross-stack changes should link both pull requests and identify the API contract revision. Repository separation does not remove client/server compatibility requirements.
