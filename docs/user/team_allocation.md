---
sidebar_position: 3.5
---

# 👥 Team Allocation Course Phase

The **Team Allocation Phase** puts the accepted students of your course into teams (projects). You set up the teams, optionally let students rank them and rate their skills, and then match students to teams on the **Matching** page. PROMPT proposes a distribution, you adjust it by hand, and you publish it when you are ready.

PROMPT does the matching itself. You no longer need the external TEASE tool.

The phase has these pages:

- **Participants** - the students of the phase and their pass status
- **Matching** - the live board where you place students
- **Statistics** - the state of the current matching, plus the survey answers when the survey is on
- **Settings** - survey and skills, matching rules, projects, and mail settings

> The old **Allocations** page is replaced by **Matching**. Existing allocations and TEASE drafts are carried over automatically.

---

## 🛠️ Settings

Every change on this page is saved on its own a moment after you make it. A status at the bottom right says **Saving...**, **All changes saved**, or why a value was not saved (for example a weight above 100). Skills, projects, and the survey timeframe save the same way.

Missing configuration and missing data from earlier phases (for example students without a level) are listed once, at the top of the page.

### Survey and Skills

The survey is optional. With the survey off, students see no form and the matching only uses data from earlier phases. Team rankings and skills exist only in the survey, so their settings appear only while the survey is on.

| Setting | Meaning |
| --- | --- |
| **Ask students** | Turns the survey on or off. The phase needs a survey timeframe only when the survey is on. |
| **Team ranking** | **None**: students rank nothing. **Top k**: each student ranks exactly _k_ teams (or all teams if there are fewer). **All**: each student ranks every team. |
| **Skill self-assessment** | Students rate themselves in the skills listed right below the switch, where you add, rename, and delete them. With this off, the survey asks for no skills, and a warning lists the constraints that need a skill level, because no run can meet them. |

Use a ranking when student wishes should drive the matching (for example 70 students and 10 projects). Switch the survey off when the teams' needs drive it (for example 1000 students and 150 teams).

### Matching Rules

| Setting | Meaning |
| --- | --- |
| **Weight of student preferences** | 0 to 100. Higher values give more students one of their first choices. |
| **Weight of soft constraints** | 0 to 100. Higher values fill the needs of the teams before the wishes of the students. |
| **Allow a waitlist** | Off: every student must get a team and the run reports missing seats. On: students without a seat go to an ordered waitlist. |
| **Who gets a seat first** | Only with a waitlist. **By level**: a higher level gets a seat first, ties are drawn by lot. **By lot**: everyone is equal, the run picks by wishes and needs, and the waitlist order is drawn. The lot uses a fixed seed per phase, so a new run does not reshuffle the order. |
| **Show waitlist position** | Students see their position ("3 of 12") after you publish. Off: they only see that they are on the waitlist. |
| **Level source** | Where a student's level (1 to 5, very bad to very good) comes from: the **assessment** of an earlier phase, the **application** score, or **none**. With **none**, a warning lists the constraints that need a level. |
| **Card attributes** | Up to two attributes shown on each student card (for example study program and semester). |
| **Time limit** | How long a matching run may search, in seconds. |

Placing a student always wins over preferences and soft constraints. A run never leaves someone without a seat to improve wishes. Hard constraints and locked students always hold when a solution exists.

### Projects

Each project has a name and an optional size.

- **Minimum and maximum size** are hard. A team never gets more than its maximum or fewer than its minimum when a solution exists.
- A project without a size gets its size from constraints in the matching. The pre-check on the Matching page warns about projects without any size rule.
- **Project constraints** are set with the project and apply in the matching automatically. You cannot change, weaken, or switch them off on the Matching page. Change them here.
- A constraint listed under **Every project** applies to each project separately.
- After the first save, changing a project's size or constraints asks for confirmation. The Matching page then shows that constraints changed since the last run.

A constraint reads `attribute operator value` with a minimum and maximum count of matching students, for example "at least 2 students with device = MacBook". It is **hard** (must hold) or **soft** (a violation costs weight times the distance to the bound).

#### CSV Import

**Import projects from CSV** creates or updates many projects at once. The import checks the file first (**Ready to import**) and writes nothing when any row has an error.

The header starts with `name,minSize,maxSize`. Further columns are constraints. A column name is an attribute key, optionally followed by an operator and a value:

| Column header | Meaning |
| --- | --- |
| `device=MacBook` | The student has the device MacBook |
| `gender!=female` | The student does not have the value |
| `semester>=3`, `semester<=6` | Number at least or at most |
| `skill:<skillId>>=4` | Skill level at least 4 |
| `~nationality=German` | A leading `~` makes the constraint soft |

Each cell holds the number of matching students the project needs:

| Cell | Meaning |
| --- | --- |
| `2` | exactly 2 |
| `1-3` | between 1 and 3 |
| `2-` | at least 2 |
| `-3` | at most 3 |
| empty | no rule for this project |

The same notation works for the size columns. Example:

```csv
name,minSize,maxSize,device=MacBook,~nationality=German
Aurora,5,6,2-,1-
Borealis,4-5,,1,
```

Projects are matched by name, ignoring case. An existing project keeps its identity and gets the sizes and the single-project constraints from the CSV.

### Tutors

Tutors (staff you assign to teams) are managed with the projects. They can be imported from a course or from the course staff.

### Mail Settings

Two templates, in the tabs **Publish** and **Change**, control the mails sent on publish. When the course has no reply-to address, the missing-settings box at the top of the page says so, because no mail goes out without it. Set the address in the course settings. Both templates start with a default text that greets the student, says where they are placed and links to the phase. The placeholder menu of the editor lists every placeholder, the usual ones such as `{{firstName}}`, `{{courseName}}`, `{{coursePhaseName}}`, and `{{coursePhaseLink}}`, plus:

| Placeholder | Value |
| --- | --- |
| `{{teamName}}` | The student's team |
| `{{placement}}` | A full sentence, for example "You are in team Aurora.", "You are on the waitlist, position 3 of 12.", or "You are no longer placed in a team." |
| `{{waitlistPosition}}` | The position on the waitlist |
| `{{waitlistTotal}}` | The length of the waitlist |

The **Publish** template is the first mail a student gets. The **Change** template goes to students whose placement changed later.

---

## 🧩 Matching

The Matching page is the board where you build the teams.

### The Board

- **Columns** are the projects. Each header shows the member count, the size, and a status icon for open constraints.
- **Density**: **Cards** (one card per student), **Compact** (one line per student, for many teams), and **Table** (one row per project). A search box finds projects or students.
- **Student cards** show the level badge, two chosen attributes, a lock icon, and the ranked wishes when a survey ran. Hover a card to see which constraints of the project the student counts for.
- **Detail dialog**: click a student for the profile, earlier phases of this course (assessment, application), notes, and the survey answers, next to the decision tools (placement, lock, move with suggestions). The course history appears only when the student took other courses you can see.
- Drag and drop moves students. A keyboard alternative is available in the dialog.

### Bottom Panel

- **Students**: the pool of students without a team. Search by name and sort by name, level, or missing survey answer. Pool cards follow the **Compact** setting of the board.
- **Waitlist**: students on the waitlist, in order. Drag to reorder; manually moved positions are marked.
- **Statistics**: how many students got their first, second, and later choice, and how teams compare.

**Expand** gives the panel more height, **Hide** folds it away.

### Constraints

**Constraints** opens the summary: one row per constraint with its count per project, the projects it applies to, its type (**hard**, or **soft** with its weight), and whether the board meets it ("Met in x of y projects", naming the projects that miss it). The team size comes first, then hard and soft constraints. Each constraint shows where it comes from:

- **From Settings**: the team size and the project constraints, fixed here.
- **Matching**: added on this page. Switch them off, edit, or delete them in their row.

Adding or editing a constraint asks four things: which projects, which students (attribute, operator, value), how many per project (at least, at most), and **hard** (must always hold) or **soft** (met where possible, with a weight). A preview states the rule in one sentence and, on the Matching page, how many students match and in how many projects it is met now.

### Lock and Exclude

- **Lock** pins a student to a team. A run never moves them. Only students in a team can be locked.
- **Exclude** forbids a student from a project (for example a conflict of interest). Excluding the current team moves the student to the pool.

Rules between pairs of students are not supported. Place such wishes by hand and lock them.

### Distribute Teams

**Distribute Teams** runs the matching on the current draft.

1. **Pre-check**: PROMPT compares seats with students and checks for rules that cannot hold (too few matching students, conflicting locks and exclusions, minimum sizes above the number of students). Issues are listed before and after the run.
2. **Run**: Only one run per phase can be active. Everyone on the page sees "Running, started by ..." and the progress.
3. **Proposal**: A finished run is a proposal, not a change. The dialog compares it with the current draft (students without a team, open hard and soft constraints).
4. **Apply**: The proposal replaces the draft in one step. Students you moved, locked, or excluded since the run started keep their place, and the dialog names them. If constraints, teams, or settings changed during the run, the proposal is marked as outdated and you must confirm **Apply anyway**.

If no solution satisfies all hard rules, PROMPT returns its best attempt and names the rules that break.

### Working Together

Several lecturers can work on the same phase at once. Changes appear for everyone immediately, and the page shows who else is connected. If two people move the same student, the last change wins. After a lost connection the page reloads the current state.

---

## 📊 Statistics

The Statistics page follows the current draft of the Matching page:

- how many students are placed, on the waitlist, or still without a project
- projects, seats, and free seats
- how many constraints are met
- the team composition per project for one attribute (for example gender or level)

With the survey on, the page adds the survey answers below: who answered, how popular each team is, and the skill distribution.

---

## 📌 Draft, Saved, and Published

Your work moves through three states. The status on the page reads **Draft** (with the number of unsaved changes), **Saved - not published**, **Published**, or **Published - n students changed**.

| State | How you get there | Who sees it |
| --- | --- | --- |
| **Draft** | Every change on the Matching page is stored live | Lecturers of this phase only |
| **Saved** | **Save** copies the draft into the allocations and the waitlist | Later phases and tutors see the teams. Students do not. |
| **Published** | **Publish** (with a confirmation dialog) shows the saved state to students | Students see their team or waitlist position |

Saving does not tell students anything. Publishing is a deliberate extra step. If the draft has unsaved changes, the dialog offers **Save changes** first.

### Publish Mails

The publish dialog counts newly placed, changed, removed, waitlisted, and unchanged students before you confirm. Sending mails is optional.

- On the first publish, every placed or waitlisted student gets the **Publish** mail. Students without a team get no mail.
- Later publishes mail only students whose placement changed (new team, moved up from the waitlist, removed) with the **Change** template. A pure move within the waitlist sends no mail.
- A student is never mailed twice for one publish.
- If mails fail (for example because the course has no reply-to address in its mailing settings), the toast says how many. Fix the cause and open **Publish** again: the dialog shows how many emails are still to send, and publishing sends them without changing anything else.

### Pass Status

Later phases only accept students who passed this phase.

- **Publish** sets every placed student to **passed**.
- Students on the waitlist stay **not assessed**, because they can still move up. When you move them into a team and publish again, they pass.
- **Close waitlist** sets everyone still on the saved waitlist to **failed**. It is a separate, final action.
- A student you remove from a team after publishing is **not reset automatically** if they already passed. The publish dialog warns about them. Change their status on the Participants page.

---

## 🎓 For Students

- With the survey on, students open the phase and fill in the survey while it is open. They rank teams and rate skills as you configured.
- With the survey off, students see a note that there is nothing to do.
- After you publish, students see their team and its members, or their waitlist position (if you show it), or a note that they have no team. Before that they see nothing of the allocation.
