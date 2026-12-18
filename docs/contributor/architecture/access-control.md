---
sidebar_position: 3
---

# 🔐 Access Control

PROMPT 2 uses **role-based access control (RBAC)** to manage user permissions throughout the system. This is implemented through **Keycloak**, which issues JSON Web Tokens (JWTs) and manages both system-wide and course-specific roles.

The platform distinguishes four main user types:

* Administrator
* Lecturer
* Teaching Personnel
* Student

Based on these, the system defines **five roles**, each with specific permissions:

## 🎓 Access Roles

| Role                     | Scope           | Description                                                                                                                                                              |
| ------------------------ | --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Prompt Administrator** | System-wide     | Full access to all courses, users, and settings. Handles configuration and maintenance.                                                                                  |
| **Prompt Lecturer**      | System-wide     | Can create new courses and view student history across all past courses.                                                                                                 |
| **Course Lecturer**      | Course-specific | Assigned when creating a course. Can configure course structure, manage phases, assess students, and assign final grades.                                                |
| **Course Editor**        | Course-specific | Supports course execution. Can view participants and progress but cannot write data or assess students. May gain additional permissions per phase (e.g., give feedback). |
| **Course Student**       | Course-specific | Can apply to courses, participate in phases, and view their progress and grades.                                                                                         |

---

## 🧩 Role Resolution and Enforcement

The PROMPT 2 system distinguishes **system-wide roles** from **course-specific roles**.

### 🔐 System-Wide Roles: `Prompt Administrator` and `Prompt Lecturer`

These roles are managed directly in **Keycloak** and are encoded in each user's **JWT token**. Any component (core or course phase service) can validate these roles by inspecting the token.

### 📘 Course-Specific Roles: `Course Lecturer` and `Course Editor`

These roles are dynamically created and linked to specific courses. The role names are generated with a naming convention that includes the **semester** and **course name** (e.g., `ios25-iPraktikum-Lecturer`). Because services typically operate using internal identifiers like `courseID` or `coursePhaseID`, they must map these IDs to role names.

To support this, the **Core Server provides an endpoint** that returns the correct role name for a given course or phase ID. Services can then:

1. Request the role name using the ID
2. Check whether the user’s JWT contains the required role
3. Cache the result, since mappings rarely change

### 🧪 Example: Course Lecturer Access Flow

import LecturerAccess from './img/prompt_2_access_control_lecturer.png';

<img src={LecturerAccess} alt="PROMPT 2 Access Control Flow for Course Lecturers" />

In this flow:

* A lecturer logs in through the Core Client, which authenticates via Keycloak.
* Keycloak issues a JWT token, which the client uses to retrieve associated courses from the Core Server.
* When the lecturer accesses a course phase (e.g., the Intro Course), the microfrontend sends a request to the respective course phase service.
* This request includes the `jwtToken` and `coursePhaseID`.
* The course phase service contacts the Core Server to resolve the `coursePhaseID` into a role name.
* It checks the JWT for the corresponding role before allowing access.

Note: The mapping endpoint requires the caller's token. For a course in an org it also lists the org's Admin role, but only for a token issued after the org was created (see [Slug Reuse](#slug-reuse)). The mapping therefore depends on the caller's token and must **not** be cached across callers.

---

## 👩‍🎓 Student Role and Phase Participation

The `Course Student` role is handled differently. Because student access is **phase-dependent** and students progress from phase to phase dynamically, their membership **cannot** be captured in static Keycloak roles.

Instead, the **Core Server maintains authoritative information** about which students are allowed in which phases. Course phase services must verify student membership using the **dedicated Core endpoint**.

### 🧪 Example: Course Student Access Flow

import StudentAccess from './img/prompt_2_access_control_student.png';

<img src={StudentAccess} alt="PROMPT 2 Access Control Flow for Course Students" />

In this flow:

* A student logs in and receives a JWT token from Keycloak.
* The Core Client only shows courses and phases the student is currently enrolled in.
* When accessing a course phase (e.g., a survey in the Intro Course), the phase service:

  1. Sends the `jwtToken` and `coursePhaseID` to the Core Server
  2. Core verifies that the student is part of the phase
  3. Returns the `courseParticipationID`
  4. The phase service uses this ID to record progress (e.g., survey response)

Because phase participation may change (e.g., after passing a phase), the membership check result **should not be cached long-term**.

---

## 🎯 Custom Roles for Fine-Grained Access

PROMPT 2 also supports the creation of **custom Keycloak roles** for advanced access scenarios. Instructors can define roles for specific course phases and assign them to users as needed.

These custom roles:

* Do **not** inherit permissions from system-defined roles
* Can be used by phase services to define access levels such as team membership or feedback permissions

Example: A course phase service may define team roles (`team-1`, `team-2`) and use them to differentiate student permissions within a team-based project.

---

## 🏢 Org Roles

An **org** is an organizational unit, typically a university chair. A course belongs to at most one org (`course.org_id`), and orgs can be nested (`org.parent_org_id`); see [Orgs in the Core Database](./data-storage#the-org-table) for the schema and the [admin guide](../../admin/orgs) for the UI. An org has two roles, **Org Admin** and **Org Member**. Membership lives in Keycloak only: PROMPT stores no copy, and the JWT stays the single source of truth for authorization.

### Deployment Sizes

Orgs are optional, so the same model fits every supported installation:

* **Single chair:** one org, or none at all. Without orgs, PROMPT behaves exactly as before they existed.
* **Several chairs on one instance:** one top-level org per chair. Each chair onboards its own staff through its Org Admin instead of a PROMPT administrator.
* **University-wide:** nested orgs, such as university → school → chair. Because [nesting grants nothing](#nesting-grants-nothing), rights stay with the org that owns a course, usually the chair.

Courses without an org remain valid in all of them. Only `PROMPT_Admin` and `PROMPT_Lecturer` create such courses.

### Use Cases

```text
                     +------------------------------ PROMPT core ------------------------------+
                     |                                                                         |
 PROMPT_Admin -------+--( Create orgs, sub-orgs included; change an org's parent; delete orgs ) |
                     +--( Assign a course to an org, change its org, or remove it from its org )|
                     +--( Do everything an Org Admin does, in every org )                      |
                     |                                                                         |
 Org Admin ----------+--( Edit the org's details )                                             |
 org-<slug>-Admin    +--( Add and remove the org's members, change their role )                |
                     +--( Act as Lecturer on every course and template of the org )            |
                     +--( Create courses in the org )                                          |
                     |                                                                         |
 Org Member ---------+--( View the org's details )                                             |
 org-<slug>-Member   +--( See the org's templates and create courses in the org from them )    |
                     +--( Create courses in the org )                                          |
                     |                                                                         |
 PROMPT_Lecturer ----+--( Create courses without an org )                                      |
 (legacy, unscoped)  +--( View student history across all courses )                            |
                     +-------------------------------------------------------------------------+
```

### Semantics Matrix

"Own org" means the one org whose role the user holds; a user holds at most one role per org.

| Capability                                                              | `PROMPT_Admin` | Org Admin                 | Org Member | `PROMPT_Lecturer` |
| ----------------------------------------------------------------------- | -------------- | ------------------------- | ---------- | ----------------- |
| Create orgs (sub-orgs included), change an org's parent, delete orgs    | Yes            | No                        | No         | No                |
| View the org's details                                                  | Every org      | Own org                   | Own org    | No                |
| Edit the org's details                                                  | Every org      | Own org                   | No         | No                |
| List and change the org's members                                       | Every org      | Own org, not their own    | No         | No                |
| Create a course in the org                                              | Every org      | Own org                   | Own org    | No                |
| Create a course without an org                                          | Yes            | No                        | No         | Yes               |
| See the org's templates and copy them into the org                      | Every org      | Own org                   | Own org    | No                |
| Lecturer rights on the org's courses, in core and every phase service   | Every course   | Own org's courses         | No         | No                |
| Assign a course to an org, change or remove its org                     | Yes            | No                        | No         | No                |
| Rights on the courses, templates, and members of descendant orgs        | Yes (global)   | None                      | None       | None              |

Rules the matrix implies:

* **Org Admin inherits nothing from `PROMPT_Admin`.** It is scoped to its own org and exists so that onboarding a new member does not need a platform administrator (typical holder: the chair's office). Creating an org does not make the creating `PROMPT_Admin` its Org Admin.
* **Org Admins are Lecturer-equivalent on their org's courses**, grading included, but they hold no course role: a course's Lecturers and Editors are still its Keycloak course groups.
* **Editor stays a course-level role.** No org role grants or implies Editor rights.
* **Org Members gain nothing on existing courses** other than seeing and copying the org's templates. Whoever creates a course becomes its Lecturer, as before.
* **Nobody but a `PROMPT_Admin` changes their own org membership**, so an Org Admin cannot lock the org out of its last Admin by accident.
* **Only `PROMPT_Admin` assigns courses to orgs**, so nobody claims a course that is not theirs for their org.

### Role Names and Keycloak Groups

Org roles follow the same pattern as course roles: client roles on the `prompt-server` client, each mapped to a Keycloak group, so that group membership puts the role into the token.

|            | Course                                                                         | Org                          |
| ---------- | ------------------------------------------------------------------------------ | ---------------------------- |
| Role names | `<semester>-<course>-Lecturer`, `<semester>-<course>-Editor`, custom roles `<semester>-<course>-cg-<name>` | `org-<slug>-Admin`, `org-<slug>-Member` |
| Groups     | `/Prompt/<semester>-<course>/{Lecturer,Editor}`                                | `/Orgs/<slug>/{Admin,Member}` |
| Built by   | `permissionValidation.CourseRoleName`                                          | `permissionValidation.OrgRoleName` |

The role suffixes `Admin` and `Member` are fixed. Renaming the Member role, for example to "Lecturer", can only change display labels, never the Keycloak name (see the next section).

### Slugs

A slug is 2–50 characters of lowercase letters and digits separated by single hyphens (`^[a-z0-9]+(-[a-z0-9]+)*$`), must not contain a `cg` segment, and is unique across all orgs, nested ones included. `permissionValidation.ValidateOrgSlug` checks these rules, and the `check_org_slug_format` and `unique_org_slug` constraints of the `org` table enforce them again.

* **Keycloak names use the readable slug, not the org UUID.** Role and group names appear in the Keycloak admin console and in every token, where `org-aet-Admin` tells an administrator or a developer reading a token which org it is about, and a UUID does not.
* **The slug is immutable.** It is part of the org's role and group names and of every issued token. Changing it would mean renaming roles and groups in Keycloak while tokens that carry the old names stay valid. The org's display name is a separate column and can change at any time.

### Collision Avoidance

Course roles, custom roles, and org roles share one namespace, the client roles of `prompt-server`, and some checks match roles by pattern. Four rules keep an org role from ever reading as a course or custom role, or the other way round:

1. **An org role suffix can never be `Lecturer`** (nor `Editor` or `Student`). Routes without an ID in the URL use `CheckAccessControlByRole`, which matches `CourseLecturer`, `CourseEditor`, and `CourseStudent` with `strings.HasSuffix`. A role `org-<slug>-Lecturer` would pass every `CourseLecturer`-guarded core route of that kind.
2. **Org roles are never matched by suffix alone.** A custom role `<semester>-<course>-cg-<name>` chooses `<name>` freely, so `ws25-ios-cg-Admin` ends in `-Admin`. `CheckAccessControlByRole` therefore matches `OrgAdmin` and `OrgMember` through `ParseOrgRole`, never through `HasSuffix`.
3. **A prefix and suffix match is not enough either, so slugs cannot contain a `cg` segment.** A course `ios` in semester `org` with a custom group `Admin` has the role `org-ios-cg-Admin`: it starts with `org-` and ends with `-Admin`. Its would-be slug `ios-cg` contains a `cg` segment, which no valid slug does. Every other course role ends in `Lecturer`, `Editor`, or `Student`, so the `cg` ban is the only rule needed to tell the two apart.
4. **The course-list queries only parse course roles.** `GetAllActiveCoursesRestricted` and `GetTemplateCoursesRestricted` split each role with `split_part(role, '-', n)` into semester, course, and role. Without a filter, `org-aet-Admin` would read as the role `Admin` in course `aet` of semester `org`. Both queries keep only roles whose third segment is `Lecturer`, `Editor`, `Student`, or `cg`. The third segment of an org role is either `Admin`/`Member` (single-segment slug) or a slug segment, which is lowercase and so never `Lecturer`, `Editor`, or `Student`, and never `cg` by rule 3. No org role passes the filter (#1781).

The exact predicate is `permissionValidation.ParseOrgRole`. A role is an org role if and only if it is `org-` + a slug that passes `ValidateOrgSlug` + `-Admin` or `-Member`. It cuts the prefix and the suffix and validates what is left; it never splits on `-`, since slugs contain hyphens (`org-applied-education-Admin` has the slug `applied-education`).

### Nesting Grants Nothing

* A parent org's Admins and Members get no rights on its descendant orgs, their courses, their templates, or their members. Every check compares the roles of the course's own org only (`courseOrgRoles` in `permissionValidation/checkPermission.go`).
* Only `PROMPT_Admin` creates orgs, sub-orgs included, and changes an org's parent (`PUT /api/orgs/:orgID/parent`).
* The Keycloak tree stays flat: every org gets `/Orgs/<slug>`, whatever its depth, and the parent is recorded in the core database only. Keycloak subgroups inherit their parent group's role mappings, so nesting the groups would grant inheritance silently, and moving an org would mean moving its groups.
* If inheritance is ever added, it is resolved in core through the recursive ancestor query over `parent_org_id` (`GetOrgAncestorIDs`, see [The Recursive Ancestor Query](./data-storage#the-recursive-ancestor-query)), not through Keycloak subgroups (#1789, question 2).

### Enforcement in Core

| Check | Where | What it does with org roles |
| ----- | ----- | --------------------------- |
| Routes with a course, phase, or participation ID | `CheckAccessControlByID` → `checkUserRole` | The permission-string query also returns the course's org slug and creation time. The org's Admin passes wherever `CourseLecturer` is allowed. The org's Member passes where `OrgMember` is listed, which only the copy routes do, and only for a template. |
| Routes with an org ID | `CheckOrgPermission` | `OrgAdmin` and `OrgMember` mean the role of exactly the org in the URL. |
| Routes without an ID | `CheckAccessControlByRole` | `OrgAdmin` or `OrgMember` admits a holder of that role in **any** org. The handler must scope the request to the caller's orgs with `permissionValidation.OwnOrgs`/`OwnOrgIDs`, as course creation (`AuthorizeNewCourseOrg`), the course and template lists, and student enrollments do. |

`checkUserRole` sets `CtxCourseOrgAdmin` when the caller holds the Admin role of the course's org, and `CtxCourseAccessViaOrg` when an org role was the only reason the check passed. A handler that looks for `<semester>-<course>-Lecturer` in the token itself, such as the restricted-data check in `coursePhase/router.go`, must also accept `CtxCourseOrgAdmin`.

The org routes:

| Method | Path | Authorization |
| :--- | :--- | :--- |
| `GET` | `/api/orgs/` | `PROMPT_Admin` |
| `POST` | `/api/orgs/` | `PROMPT_Admin` |
| `GET` | `/api/orgs/self` | Any user; returns the orgs whose roles the token holds |
| `GET` | `/api/orgs/:orgID` | `PROMPT_Admin`, or the org's Admin or Member |
| `PUT` | `/api/orgs/:orgID` | `PROMPT_Admin` or the org's Admin |
| `PUT` | `/api/orgs/:orgID/parent` | `PROMPT_Admin` |
| `DELETE` | `/api/orgs/:orgID` | `PROMPT_Admin` |
| `GET` | `/api/orgs/:orgID/members` | `PROMPT_Admin` or the org's Admin |
| `POST`, `PUT`, `DELETE` | `/api/orgs/:orgID/members/:userID` | `PROMPT_Admin` or the org's Admin; nobody but a `PROMPT_Admin` changes their own membership |
| `PUT` | `/api/courses/:uuid/org` | `PROMPT_Admin` |

### Org Admins in Phase Services

Phase services honor Org Admins without any per-service route change:

1. The core role-mapping endpoint `GET /api/auth/course_phase/:coursePhaseID/roles` returns, next to `courseLecturerRole`, `courseEditorRole`, and `customRolePrefix`, the field `orgAdminRoles`: the Admin role of the course's org, such as `["org-aet-Admin"]`. It is omitted for a course without an org and for a token issued before the org was created.
2. `prompt-sdk` (v1.8.0 or later) sets `TokenUser.IsLecturer` when the token holds the course's Lecturer role **or** one of `orgAdminRoles`, so `AuthenticationMiddleware(promptSDK.CourseLecturer)` admits the org's Admins. `IsEditor` is unaffected.

A phase service must therefore read `TokenUser.IsLecturer` instead of comparing role strings itself. An older SDK ignores the field, so its service answers Org Admins with `403`; external phase services need the SDK bump as well.

### Keycloak Provisioning Lifecycle

Every step is safe to retry: Keycloak objects are created with get-or-create, and the database transaction commits only once Keycloak is in the matching state.

**Creating an org** (`OrgService.CreateOrg`, `KeycloakRealmService.CreateOrgGroupsAndRoles`):

1. Insert the `org` row in a transaction.
2. Get or create the group `/Orgs`, the group `/Orgs/<slug>`, the roles `org-<slug>-Admin` and `org-<slug>-Member`, and the subgroups `Admin` and `Member`, and map each role to its subgroup. A retry after a partial failure reuses whatever already exists.
3. Stamp `created_at` with the current time, now that Keycloak is provisioned (see [Slug Reuse](#slug-reuse)).
4. Commit.

If Keycloak or the stamp fails, core deletes the org's groups and roles on a best-effort basis (a failure is only logged) and the transaction rolls back. If the commit fails, core checks whether the row exists and cleans up Keycloak only when it does not.

**Deleting an org** (`OrgService.DeleteOrg`) removes the database row first and the Keycloak groups and roles second:

1. Take the org's membership lock (a PostgreSQL advisory lock) on a dedicated connection and hold it until the end, so a concurrent membership change is refused instead of being lost.
2. Delete the row in a transaction. The `ON DELETE RESTRICT` foreign keys refuse the deletion while the org has child orgs or courses.
3. Read the org's members, then delete its roles and groups in Keycloak.
4. Commit.

If Keycloak fails while the groups still exist, core recreates the groups and roles, puts the members back, and rolls back. If Keycloak removed them despite the error, the deletion goes on. If the commit fails and the row still exists, core restores the groups, roles, and members. Members it cannot re-add are named in the server log and reported to the caller.

**Changing membership** takes the same lock with `pg_try_advisory_xact_lock`. A change that finds it taken, by another change or a deletion of the same org, is refused rather than queued, so slow Keycloak calls cannot tie up the connection pool. A role change adds the new role before it removes the old one, which is why two changes of one org must not overlap.

### Operational Semantics

* **New roles appear only after a token refresh.** The core client refreshes its token when it expires (`accessTokenLifespan`, 300 seconds in `keycloakConfig.json`), at the latest at the next login.
* **Removing a member does not invalidate tokens already issued.** The removed user keeps the role until their current access token expires; the refreshed token no longer carries it.

#### Slug Reuse

Role names embed the slug, so a token of a deleted org's member carries the same `org-<slug>-Admin` string as the Admin role of a new org with that slug. Core therefore ignores the org roles of a token issued at or before the org's `created_at` (`permissionValidation.TokenPostdatesOrg`), in `CheckOrgPermission`, in the course checks, in `OwnOrgs`, and in the role-mapping endpoint for phase services. `created_at` is stamped after the new org's Keycloak provisioning, by when the old org's roles are gone. The issue time has whole seconds, so a token from the second the org was created is ignored as well. The members of a new org need a token issued after its creation anyway, since only that one carries their new role.

---

## ✅ Summary

| Role Type            | Defined In  | Scope        | Validated Using       |
| -------------------- | ----------- | ------------ | --------------------- |
| Prompt Administrator | Keycloak    | System-wide  | JWT inspection        |
| Prompt Lecturer      | Keycloak    | System-wide  | JWT inspection        |
| Course Lecturer      | PROMPT Core | Per Course   | Mapped role + JWT     |
| Course Editor        | PROMPT Core | Per Course   | Mapped role + JWT     |
| Course Student       | PROMPT Core | Per Phase    | Membership endpoint   |
| Org Admin            | PROMPT Core | Per Org      | Org role + JWT        |
| Org Member           | PROMPT Core | Per Org      | Org role + JWT        |
| Custom Role          | Keycloak    | Custom Logic | Service-defined usage |

---

## 🧑‍🤝‍🧑 Course Staff Management API

Lecturers and Editors are managed via Keycloak groups (`/Prompt/{semesterTag}-{courseName}/Lecturer` and `.../Editor`). The PROMPT Core server exposes a small REST API on top of those groups so the UI does not have to talk to Keycloak directly. All routes live in `servers/core/keycloakRealmManager/`.

### Endpoints

The Authorization column uses the literal Keycloak role names the JWT must carry. `<course>` is the dynamic per-course suffix `<semester>-<courseName>-<role>` described above.

| Method | Path | Authorization |
| :--- | :--- | :--- |
| `GET` | `/api/keycloak/:courseID/group/staff` | `PROMPT_Admin` or `<course>-Lecturer` |
| `PUT` | `/api/keycloak/:courseID/group/:groupName/members/:userID` | `PROMPT_Admin` or `<course>-Lecturer` |
| `DELETE` | `/api/keycloak/:courseID/group/:groupName/members/:userID` | `PROMPT_Admin` or `<course>-Lecturer` |
| `GET` | `/api/keycloak/users/search?q=...&limit=...` | `PROMPT_Admin`, any `*-Lecturer` (any course), or any `org-<slug>-Admin` (any org) |
| `GET` | `/api/keycloak/status` | `PROMPT_Admin` only |

### Security Model

The defence against cross-course privilege escalation rests on **three** independent invariants:

1. **The Keycloak group path is derived server-side from the `:courseID` in the URL.** The client never sends a group name, path, or ID. `GetCourseSubgroup` (in `realmManagement.go`) is the only function that resolves the path - it concatenates `courseGroupName` (built from the DB row) with the sanitised role suffix.
2. **`:groupName` is validated against a hard-coded allow-list `{"Lecturer", "Editor"}` *before* any Keycloak call.** Anything else returns `400` immediately. The allow-list values are `permissionValidation.CourseLecturer` / `CourseEditor`, which are also passed to `GetGroupByPath` as `expectedName` so a Keycloak misdirect would still be rejected.
3. **Self-removal is rejected at the server with `400`.** The caller's Keycloak `sub` (read from `keycloakTokenVerifier.CtxUserID`) is compared against the `:userID` path parameter. This single rule prevents an empty Lecturer group via this UI - the final remover can never delete themselves - which makes a count check or advisory lock unnecessary.

Every mutating call also writes an INFO-level audit log line in the form:

```text
course-staff audit: caller=<sub> action=<add|remove> target=<userID> group=<groupName> course=<courseID>
```

### Path Normalisation Gotcha

`gocloak.GetGroupByPath` joins URL segments with `/`, so a leading-slash `groupPath` produces `group-by-path//Prompt/...` which recent Keycloak versions reject under strict path normalisation (`missingNormalization: Request path not normalized`). PROMPT's `GetGroupByPath` wrapper strips the leading slash before delegating. Keycloak itself strips a leading slash internally (see `KeycloakModelUtils.findGroupByPath`), so behaviour is unchanged at the business-logic layer.

**If you add new code that calls `client.GetGroupByPath` directly, do not prefix the path with `/`.** Prefer routing through the `GetGroupByPath` wrapper or `GetCourseSubgroup`, both of which handle this for you.

### Service-Account Requirements

The Core server uses its `prompt-server` Keycloak client's service account for these calls. The required `realm-management` role mappings are documented in the [admin guide](../../admin/keycloak-prod#9-user-management-service-account). The `GET /api/keycloak/status` endpoint probes each of them and powers the **Keycloak** card on the admin **System Status** page.
