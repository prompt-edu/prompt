---
sidebar_position: 3.6
---

# 📋 Team Allocation: Projects and CSV Import

Projects are the teams students are matched to. Nothing else in the [Team Allocation phase](./team_allocation.md) works without them, so they come first in **Settings**.

## Adding Projects

You add projects one by one or import them from a CSV file. With no projects yet, the **Projects** section shows two tiles for that. Afterwards, **Import CSV** and **Add project** sit in the header of the section.

- **Add project** asks for a name and a description. Students read the description when they rank the projects in the survey. <kbd>Cmd</kbd>+<kbd>Enter</kbd> (<kbd>Ctrl</kbd>+<kbd>Enter</kbd> on Windows and Linux) adds the project from any field.
- **Edit project** (the pencil in a row) also sets the minimum and maximum size. A size is a hard bound. A project without a size gets its size from constraints.
- **Import tutors** appears once there are projects.

## Constraints

A project constraint says what a team needs, for example "at least 2 members study Informatics" or "every member speaks German at B1/B2 or better". Project constraints apply in every matching run and can only be changed in Settings.

A constraint has three parts:

- **The attribute:** gender, nationality, study program, study degree, semester, devices, level, a survey skill, or any exported question of the application, text questions included.
- **The values:** one value, a list of values ("one of"), or for ordered attributes a lower or upper step ("at least B2", "at most A2").
- **The count:** at least, at most, between, none, or every member.

A constraint is **hard** (must hold) or **soft** (a violation costs weight times the distance to the bound). With **every member**, a member without a value for the attribute does not match.

**Study programs** come from the central list your PROMPT administrators keep under **Admin > Study Programs**. A value that is not on the list counts as **Other**.

**Language questions** are application questions whose answer options are all language levels: the pairs `A1/A2`, `B1/B2`, `C1/C2`, `Native`, or single steps `A1` to `C2` and `Native` (also `Mother tongue` and `Muttersprache`). PROMPT recognizes them on its own and orders their answers, so "at least B2" works.

## Country Lists

A country list names countries a project must not take members from. Create lists in the **Country lists** box below the projects, then add the constraint "no members from list" to a project, by hand or with the `country_list` column of the CSV.

- A change to a list applies to every project that uses it.
- A list that a constraint uses cannot be deleted. The message names the projects.
- A student without a nationality counts as not on the list.
- Copying the course copies the lists.

## Data Checks

Settings shows how many students have the data the matching needs. Nationality and study program appear there once an active constraint uses them:

- **Nationality:** students without one never count as on a country list.
- **Study program:** students whose program is not on the central list count as **Other**. Add the missing programs under **Admin > Study Programs**.

## CSV Import

**Import CSV** creates or updates many projects at once.

1. Choose a CSV file. **Download example** gives a file with the attributes of your phase, so the real question titles, skills, and country lists.
2. PROMPT checks the file right away and shows each project with the constraints it gets, and errors and warnings per line. After fixing the file, choose it again.
3. **Import** writes everything in one go. It stays disabled while any row has an error.

Existing projects are found by name, ignoring case.

- The description and the sizes of an existing project only change when the file has that column.
- Constraints from an earlier import are replaced. Constraints you added by hand stay.

### File Format

- UTF-8, a byte order mark is fine. Comma or semicolon as separator, recognized from the header.
- Quoting as Excel and Google Sheets export it: a cell with a separator, a quote, or a line break is wrapped in `"..."`, and a quote inside is doubled.
- The first line is the header, then one line per project. Empty lines are skipped.
- Headers ignore case and surrounding spaces. An unknown column gives a warning and is ignored.
- An empty cell means nothing for this project: no description, no bound, or no constraint.
- A file has at most 100 columns.
- A cell lists at most 200 values.
- A phase has at most 500 projects, counting the existing ones, and at most 1,000 constraints.
- PROMPT shows the first 100 errors and the first 100 warnings, and says so when it leaves out more.

### Project Columns

| Column | Required | Content |
| --- | --- | --- |
| `name` | yes | The project name, unique within the file, up to 200 characters. An existing project with the same name is updated. |
| `description` | no | Free text, line breaks allowed, up to 10,000 characters. |
| `min_size` | no | A whole number, 0 or more. |
| `max_size` | no | A whole number, 1 or more, not below `min_size`. |

A file with only `name` is valid, and so is one with `name` and `description`.

### Constraint Columns

A constraint column names an attribute. Its cell says which members count. An optional column `<attribute> count` right next to it says how many.

| Header | Attribute | Values in the cell |
| --- | --- | --- |
| `gender` | Gender | `male`, `female`, `diverse`, `prefer_not_to_say` |
| `nationality` | Nationality | ISO code (`DE`, `UK` for `GB`) or English country name |
| `study_program` | Study program | Name or short name from the central list, or `Other` |
| `study_degree` | Study degree | `bachelor`, `master` |
| `semester` | Semester | A number |
| `device` | Devices from the intro course | A device name, for example `MacBook` |
| `level` | Level of the phase | `Very bad` to `Very good`, or `1` to `5` |
| `skill:<skill name>` | Survey skill | `Very bad` to `Very good`, or `1` to `5` |
| `question:<question title>` | Exported application question, by its title | One answer option, for language questions a step `A1` to `C2` or `Native` |

**Values in the cell**

- One value or a comma-separated list. A list means "one of them".
- For ordered attributes, one value means "at least". Level, skills, semester, and language questions are ordered.
  - `<= B1` means "at most".
  - `= B2` means "exactly".
- Values ignore case. A value the attribute does not have is an error, and the message lists the valid values.
  - Answers to text questions and devices come from the students, so a value no student has yet is only a warning.
- A `question:` column works before any student is in the phase. PROMPT reads the exported questions and their answer options from the application phase.
  - The question needs **Accessible for Other Phases** in the application, and the Team Allocation phase needs the application answers as an input in the course configurator.
- Language steps are compared at the granularity of the question. When the application asks for pairs, `B2` means "B1/B2 or better", and the check says so.

**Count in the column `<attribute> count`**

| Cell | Meaning |
| --- | --- |
| empty, or no count column | at least 1 |
| `2` | exactly 2 |
| `1-3` | 1 to 3 |
| `2+` or `at least 2` | at least 2 |
| `-3` or `at most 3` | at most 3 |
| `0` or `none` | none |
| `all` or `all of the members` | every member |
| `no preference` | no constraint for this project |

**More rules**

- **Soft instead of hard:** start the header with `~`, for example `~study_program`. Its count column is then `~study_program count`. Without `~`, a constraint is hard.
- **Repeated headers:** several columns with the same header are merged into one list. Five columns of preferred study programs, all renamed to `~study_program`, become one "one of" constraint.

### Special Columns

| Header | Content |
| --- | --- |
| `country_list` | The name of a country list from Settings: the project gets "no members from this list". `yes` and `no` work too when the phase has exactly one list. |
| `skills` | A comma-separated list of skills, each with an optional level in parentheses: `Python (Good), Data Analysis`. |

About the `skills` column:

- Each skill becomes one constraint. Without a level it means "at least Good".
- A name is first looked up among the survey skills of the phase, then among the answer options of the exported application questions, there without a level.
- A name that does not exist or matches more than one skill is an error. The import creates no new skills.
- `skills count` applies to every skill in the row.

### Example

```csv
name,description,min_size,max_size,~study_program,country_list,question:German proficiency,question:German proficiency count,~skills
Project A,"Build an energy concept.
Second line of the description.",4,6,"Informatics, Information Systems",yes,B2,2+,"Python (Good), Data Analysis"
Project B,Only a name and a description,,,,,,,
Project C,,,,,,C1,all,
```

- **Project A** takes 4 to 6 members, prefers at least one from Informatics or Information Systems, takes nobody from the phase's only country list, needs at least 2 members with German at B2 or better, and prefers at least one member good at Python and one good at Data Analysis.
- **Project B** only gets a name and a description.
- **Project C** needs every member to speak German at C1 or better.
