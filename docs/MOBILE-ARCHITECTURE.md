# Mobile Architecture Assessment — Thought Studio

Commissioned by the Mobile Application Development brief. This document inspects
the existing codebase (v0.26.1) and answers the brief's six questions before any
mobile implementation begins. It distinguishes **essential foundational work**
from **speculative work that can safely wait**.

Verdict up front: the product philosophy is already correct, and parts of the
data layer are closer to sync-ready than expected. But the database identity
model is fundamentally incompatible with multi-device operation, and fixing it
is unavoidable, mechanical, and best done **before** any mobile code exists.

---

## 1. What already supports future synchronisation

These decisions are already correct and should be preserved exactly as they are:

- **Soft deletes on core entities.** `tasks`, `lists` and `events` carry
  `deleted_at` and are never hard-deleted in ordinary operation. Tombstones are
  the hardest thing to retrofit into user behaviour and they already exist.
- **`created_at` / `updated_at` on every synchronisable entity**, as Unix UTC
  timestamps. Provenance and ordering infrastructure can build on this.
- **SQLite with the pure-Go driver** (`modernc.org/sqlite`). No cgo. This is
  quietly one of the most important facts for mobile: the driver compiles for
  Android and iOS targets without platform SQLite bridging, so the entire data
  layer is portable in principle.
- **A single authoritative data layer in Go** (~6,700 lines). All persistence,
  validation, recurrence expansion, dependency logic and session integrity live
  behind one service interface. The frontend never writes SQL-shaped state of
  its own — it holds presentation state only. This is exactly the split
  multi-platform wants.
- **Versioned migrations** (currently 13) with pre-migration backups. The
  identity migration described below is one more of these — the mechanism for
  moving user data safely already exists and is tested.
- **Backup/restore uses `VACUUM INTO`-style snapshots** — already proven as the
  correct way to move a database between stores. Device-to-device transfer is a
  variation of the same problem.
- **Offline-first is already real.** Nothing in the current app requires a
  network. There is nothing to remove.

## 2. What needs attention before mobile development

### 2.1 Integer rowids — the central problem (essential)

Every synchronisable entity uses `INTEGER PRIMARY KEY` — SQLite rowids, allocated
per-database. Two devices creating a task offline will both produce id `37`.
The brief is correct: this is incompatible with multi-device identity, and no
sync layer can compensate for it afterward.

Affected: `tasks`, `lists`, `milestones`, `events`, `task_events`,
`focus_sessions`, plus join tables (`task_deps`) that reference them.

**This is the one piece of foundational work that cannot be deferred**, because
every record created before the fix is a record the fix must migrate. Data
created on mobile from day one should be born with correct identity.

### 2.2 Tombstone completeness (essential, small)

Core entities soft-delete, but some sync-relevant rows hard-delete:

- `milestones` (board columns) — hard-deleted
- `task_deps` (dependency links) — hard-deleted
- workspace/scope configuration rows — hard-deleted

Each needs `deleted_at` (or the link tables need tombstone rows) so that
deletion is itself synchronisable information. This is a small, mechanical change.

There is currently no purge of tombstoned rows — correct. The rule going forward:
**tombstones are never purged locally**; garbage collection becomes meaningful
only after sync exists and can confirm propagation. Document this as a permanent
invariant.

### 2.3 No device identity or provenance (essential, tiny)

Nothing identifies which device a database belongs to, and no record carries
origin information. Required now:

- A `device` record in a local meta table: a UUID generated at first run, plus a
  user-editable friendly name ("This phone"). Cost: trivial. Retrofitting it
  later means every pre-existing change has unknown provenance.
- `origin_device` column (or equivalent) on synchronisable entities, defaulting
  to the local device. Cheap now, expensive to backfill meaningfully later.

### 2.4 Wall-clock times have no timezone context (essential, small)

`due_date`, `start_date`, event times are naive local wall-clock strings
(`YYYY-MM-DD HH:MM`). Within one device this is unambiguous. Across devices —
which may sit in different timezones, or travel — a naive time cannot be
interpreted reliably, and Google Calendar interop absolutely requires zone-aware
semantics.

The correct product semantics are debatable (a 9am reminder is usually
wall-clock-wherever-you-are), so the minimal correct foundation is: record the
IANA timezone in effect when a timed record is created/edited (nullable column).
This costs almost nothing now and preserves the information needed for correct
behaviour later. Do **not** convert existing times or change what users see.

### 2.5 Events are scoped to an environment (a question, not yet a problem)

`events.environment_id` ties calendar events to a workspace environment. In
practice the service uses a single constant environment today, so there is one
de-facto event store — but the schema conceptually fragments the user's calendar
by workspace. Before this model is replicated to mobile and baked into sync,
decide what an event belongs to: the user, or a workspace view. Sync and Google
Calendar both assume events belong to the user. Recommendation: treat the
scoping as a view concern and migrate events to user ownership (constant today,
so the migration is trivially lossless right now — it becomes harder if the
scoping ever becomes real).

## 3. Is the data model suitable for multiple independent installations?

Structurally yes, with the identity migration done. One genuinely clean
separation already exists and should be preserved as the model for mobile:

- **User data** (tasks, lists, events, milestones, deps, focus sessions) —
  synchronisable, device-independent.
- **Presentation state** (workspace sessions, experience payloads, editor
  contexts, drafts) — inherently device-local. A phone and a desktop *should*
  remember different layouts. These tables already use their own identity
  schemes (TEXT workspace ids) and need no migration. Some presentation payloads
  reference integer task ids (open detail panels); after the identity migration
  they must reference the new identity, which is a contained change.
- **Settings** — a deliberate mix: some are user preferences (sync them),
  some are device facts (don't). The key-value table can carry a per-key sync
  classification later; no schema change needed now.

## 4. What would cause problems when records are eventually synchronised?

In rough order of severity:

1. **Rowid collisions** — fatal, covered above.
2. **Clock-based change detection.** `updated_at` is wall-clock UTC; device
   clocks lie. "What changed since time T" is not a reliable sync primitive.
   The robust answer is a per-device monotonic sequence over a changelog table
   (entity, entity id, device, seq, kind). **This is deferrable** — see §6 —
   because it can be bootstrapped from tombstones + timestamps at first sync.
   What is *not* deferrable is having correct ids and tombstones for that
   bootstrap to work.
3. **Hard-deleted configuration** — covered above.
4. **Naive times** — covered above.
5. **Milestone seeding.** Migration 3 seeds three milestone rows with fixed
   integer ids (1/2/3) in every database. Under UUID identity, independently
   created databases would hold *different* UUIDs for what is logically the same
   column ("To Do"). Default entities must either carry fixed, shared,
   well-known UUIDs across all installations, or default rows must become
   non-syncable template material. The former is simpler and honest.
6. **Focus-mode vs Focus-experience naming** — unrelated to sync but worth
   fixing before mobile copies vocabulary: the brief speaks of three experiences
   including Focus, but Focus has no interface on desktop today (removed from
   the selector in 0.26.1 precisely because it was a fiction). Mobile must not
   inherit this confusion. The three-experience model needs a decision before
   mobile UI work, not after.

## 5. Recommended foundational changes now — in order

Proposed as a desktop release series *before* mobile implementation starts.
Each is independently shippable and regression-testable with the existing
harness.

**0.27.0 — Sync-ready identity.**
- New `uuid` columns as the canonical public identity of every synchronisable
  entity (tasks, lists, events, milestones, focus sessions, task events);
  backfill existing rows; enforce uniqueness.
- Foreign keys migrate to UUID references. Recommendation: go all the way —
  TEXT UUID primary keys — rather than maintaining a parallel integer world.
  SQLite handles TEXT keys fine at this scale, and a single identity model is
  what both mobile apps should be born with. The migration is mechanical
  copy-and-remap inside one transaction, protected by the existing
  pre-migration backup.
- Fixed, shared, well-known UUIDs for the three seeded milestone columns.
- `device` meta row created at migration time; `origin_device` columns added.
- Presentation payloads updated to reference UUIDs.
- Public API surface: the Go service already returns structs, not SQL — ids in
  the API become strings. Frontend changes are mechanical (ids are already
  opaque to it).

**0.27.x — Tombstone completeness.**
Soft-delete for milestones, dependency links and scope configuration; the
no-purge invariant documented in the developer docs.

**0.27.x — Provenance and timezone capture.**
`origin_device` population on write paths; nullable `tz` column on timed
records, populated at write time. No user-visible change.

After this series the desktop data layer is sync-shaped. Everything else —
changelog tables, vector clocks, conflict resolution, pairing — is sync
development and should not exist until then.

## 6. What should deliberately be deferred

- **Changelog/sequence infrastructure.** Tempting to build now; don't. Its
  correct design depends on the sync protocol, and a first-sync baseline can be
  bootstrapped from UUIDs + tombstones + timestamps. Building it now is
  speculative.
- **Conflict-resolution semantics.** Depends on product decisions made with a
  real sync UI in front of you. The foundations above deliberately avoid
  pre-judging them (last-writer-wins, field-level merging, or user arbitration
  all remain possible).
- **Settings sync classification.** Decide when sync exists; the key-value
  model imposes no cost for waiting.
- **Anything in the brief's §10 list** — networking, pairing, Google Calendar.
  The timezone capture above is the only Google-Calendar-driven work worth
  doing now, because it is data that cannot be recovered later.

## 7. Mobile technology recommendation

The decisive fact is the logic distribution: **~15,900 lines of Svelte/JS
frontend against ~6,700 lines of Go backend**, with all persistence and domain
logic in the Go layer. Any path that reimplements the frontend natively re-does
the majority of the product twice (Kotlin + Swift) and guarantees behavioural
divergence — unacceptable for a cognitive-accessibility product whose behaviour
*is* the feature.

Therefore the frontend must be shared. The real decision is the shell and the
fate of the Go layer:

**Option A — Wails v3 mobile targets.** Maximum reuse: same Go backend, same
frontend, same bindings. Reality: the Wails docs themselves describe Android/iOS
as experimental (an `ios-poc` example exists; there is no evidence of mature
app-store-grade delivery). Betting a product that must be dependable on a
framework's experimental tier is the largest technical risk available — but if
it works, it is also by far the cheapest path.

**Option B — Capacitor shell + Go core embedded via gomobile.** Capacitor is
mature, app-store-proven on both platforms, with the plugin ecosystem mobile
actually needs (notifications, background fetch, haptics). The Svelte frontend
ports with adaptation, not rewrite. The Go backend compiles to a mobile library
(gomobile) — the pure-Go SQLite driver makes this realistic — exposed through a
thin generated bridge replacing the Wails bindings. Cost: the bridge layer is
genuinely new engineering, and gomobile operations (build pipeline, binary
sizes, debugging) are non-trivial.

**Option C — Capacitor shell + backend reimplemented in TypeScript.** Rejected:
it forks the domain logic into two implementations that must be kept identical
forever — the exact divergence risk Option B pays once to avoid. (A sync future
makes this worse: two implementations interpreting one data model.)

**Recommendation:** timebox a **Wails mobile spike** (target: the real app
running the real database on one Android device — creation, editing, restart
persistence). Days, not weeks. If the spike surfaces structural problems, fall
back to Option B, which is the dependable default and the expected outcome.
Either way the mobile shell hosts the existing frontend — so mobile UI
adaptation work (touch targets, navigation patterns, screen sizes) is shared
under both outcomes and can proceed in parallel with the spike.

Regardless of shell: the mobile apps are built on the post-0.27 schema from day
one. There is no scenario where mobile ships with integer identity.

## 8. The three experiences on mobile

The brief is right that Focus/Guided/Workshop are the product. Honest status:
Workshop and Guided are real; Focus currently isn't — on any platform. Mobile
should not replicate a fiction. Recommended sequencing: implement the mobile
shell with Guided as the primary mobile experience (it is the closest fit to
phone interaction patterns in both philosophy and layout) and Workshop
available in full; use the mobile programme as the evidence base for what Focus
should genuinely be — a phone is the natural habitat of the minimal-interface
concept — and let that evidence drive the Focus proposal your earlier brief
asked for, rather than implementing it speculatively on two platforms at once.

## 9. Summary — the sequencing answer

1. **0.27.x desktop series**: identity migration, tombstone completeness,
   device provenance, timezone capture. Sync-shaped data layer. No mobile code
   yet — everything here benefits the desktop immediately and is regression-
   testable with the existing harness.
2. **Wails mobile spike** (timeboxed) → shell decision.
3. **Mobile foundation**: shared frontend adapted for touch; Go core on-device;
   Guided-first experience; born with UUID identity.
4. Feature-parity iterations, offline-only, exactly as the brief scopes.
5. Sync development begins only after mobile stands alone — its design will be
   better informed, and nothing built so far pre-judges it.

The overall finding is encouraging: the application was built offline-first in
fact as well as in philosophy, the data layer is single and portable, and the
sync-hostile decisions are few, well-contained, and fixable in one migration
series. The worst outcome available would be starting mobile before the
identity migration — every week of data created in the old model is migration
debt.
