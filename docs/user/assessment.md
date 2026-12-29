---
sidebar_position: 4
---

# 📊 Assessment Course Phase

The **Assessment Phase** allows instructors to evaluate students across multiple competencies using a structured scoring system. Students can be assessed through self-evaluation, peer evaluation, and tutor/instructor evaluation. Students may also evaluate their tutors and team leads.

---

## 📝 Using the Assessment Phase

Once the assessment phase is set up, students and instructors can begin evaluations. Here's how to navigate and complete assessments effectively.

### For Students

1. **Access the Phase**: Log in and navigate to the assessment phase in your course dashboard.
2. **Self-Evaluation**: If enabled, rate your own competencies using the provided template.
3. **Peer Evaluation**: Evaluate team members based on the peer template (if applicable).
4. **Tutor Evaluation**: Provide feedback on tutors or leads using the designated template.
5. **Submit**: Ensure all evaluations are submitted and _marked as final_ before the deadline.

### For Instructors/Tutors

1. **Review Submissions**: Monitor student progress and submissions in the phase overview.
2. **Conduct Assessments**: Use the tutor template to assess students. Course Editors can set, change and reset
   scores for the students of the teams they tutor.
3. **Provide Feedback**: Offer constructive comments to support student development.
4. **Finalize Assessments**: Mark an assessment as final on the student's assessment page, or select
   several students in the participants table and use **Mark as final** from the actions menu.
   Students with unassessed competencies or no grade suggestion are skipped. **Unmark final** reopens
   assessments until the deadline has passed. Action items stay editable after an assessment is
   final, until you release the results, so you can write them once your decision is made.
5. **Export Reports**: Select students in the participants table and use **Export JSON** or
   **Export PDF** from the actions menu to download a zip with one file per student. The tutor
   overview offers the same actions for tutor evaluations, with one file per tutor listing every
   team they lead. The **Self Evaluations** and **Peer Evaluations** overviews offer **Export PDF**;
   selected participants without any evaluations are skipped.
6. **Read Your Tutor Evaluation**: Once the tutor evaluation deadline has passed and the results
   are released, tutors find what their students wrote about them on the phase page (see
   [Tutors Seeing Their Tutor Evaluation Results](#tutors-seeing-their-tutor-evaluation-results)).

> 💡 **Tip**: Regularly check for updates and communicate with your team to ensure timely submissions.

This section guides you through the practical use of the assessment phase for a smooth evaluation process.

📺 **Video Tutorial**: [Watch here!](https://live.rbg.tum.de/w/artemisintro/62136)

## ⚙️ Setting Up the Assessment Phase

To configure the assessment phase, follow these steps:

### 1. Add an Assessment Phase

Use the Course Configurator to add an **Assessment Phase** to your course structure. Connect the participants and team data (if you want to use peer or tutor evaluations).

### 2. Open the Configuration

In the course sidebar, select the newly added assessment phase, then click on: `Settings` (gear icon).

This opens a dialog for setting the phase's behavior and schedule.

### 3. Configure Assessment Phase Settings

You must define the following core settings:

| Setting                 | Description                                                                                                                  |
| ----------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| **Assessment Enabled**  | Turn off to run the phase for evaluations only, without any lecturer grading                                                 |
| **Assessment Template** | Select which assessment template to use (defines the competency structure). Only required while **Assessment Enabled** is on |
| **Start Date**          | When the assessment phase begins (using the timeframe selector)                                                              |
| **Deadline**            | When the assessment phase ends (using the timeframe selector)                                                                |

#### Visibility Settings

Control when students can see their assessment results:

| Setting                                        | Description                                                                                                  |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| **Show grade suggestions and general remarks** | When enabled, students can view their grade suggestion and the General Remarks after you release the results |
| **Show action items**                          | When enabled, students can see their action items (feedback points) after you release the results            |

> 💡 **Note**: Both visibility settings only take effect **after you release the results**. The deadline does not release them. Until you release, grade suggestions and action items are never visible to students, regardless of these settings. This ensures students cannot see preliminary results during the active assessment phase.

**Use Cases:**

- **Grade Suggestions and General Remarks**: Enable this when you want students to see their overall performance score and the written General Remarks. The General Remarks have no setting of their own, so hiding the grade suggestion hides them too
- **Action Items**: Enable this to share specific feedback points and improvement suggestions with students
- **Both Disabled**: Use when you want to keep all assessment results private (e.g., for administrative purposes only). If the assessment sheet is hidden as well, the release dialog warns you before you release. After the release, students see a note that no results are shared for this phase. Before the release, they see that results have not been released yet

#### Optional Evaluation Types

You can enable additional evaluation methods

| Evaluation Type      | Description                                                        |
| -------------------- | ------------------------------------------------------------------ |
| **Self Evaluation**  | Students evaluate themselves using a separate competency template  |
| **Peer Evaluation**  | Students evaluate their peers using a separate competency template |
| **Tutor Evaluation** | Students evaluate tutors using a separate competency template      |

Each evaluation type has its own:

- **Template**: Which competencies to evaluate
- **Start Date**: When this evaluation becomes available
- **Deadline**: When this evaluation closes

> ⚠️ **Note**: All timestamps use **system time (Europe/Berlin) with deadlines ending at 23:59**.

#### Renaming Tutors

If your course calls its tutors something else, such as coaches or project leads, set the **Display
name** in the **Tutor-Evaluation** settings card. The phase then uses that name instead of "Tutor" in
the settings, the tutor overview and results pages, the participants table, the students' evaluation
page and the reminder emails. The sidebar entry is renamed as well, so with the display name "Coach"
it reads **Coach Overview**. The name is shown exactly as you enter it, also in the middle of a
sentence, so an abbreviation such as "PL" stays uppercase. Leave the field empty to go back to
"Tutor" and **Tutor Overview**.

#### Independent Assessments

Turn on **Independent assessments** in the **Assessment workflow** section of the assessment
settings when several people, for example a coach and a project lead, should each assess a student
on their own before agreeing on the final assessment. The setting is off by default.

With it on, a participant's assessment page has two tabs:

- **My assessment** opens first. You score each competency on your own. Nobody else's scores and no
  self or peer evaluation results are shown here. Comments, action items and the grade suggestion
  are not part of it.
- **Final assessment** is the assessment the student receives, with the same comments, grade
  suggestion and **Mark as final** as without the setting. A purple icon above a score level shows
  that independent assessors picked that level. Hover over it to see who.

The icons follow **Show evaluation results before submission**: they appear when that switch is on
or the assessment is marked as final. The switch is on by default, so if assessors should not see
each other's scores before they meet, turn it off until you agree on the final assessment together.

To remove one of your own scores, use the reset button next to the competency on **My assessment**.
Nobody else's scores can be removed there. Independent scores can no longer be changed or removed once
the final assessment is marked as final. Turning the setting off hides the tabs but keeps the scores,
so they come back when you turn it on again.

#### Notifying Students About Released Results

The **Results Released Mailing** card on the **Settings** page holds a mail that is sent when you
release the results. Write the subject and content, turn on **Notify Students on Release** and save.
The switch stays disabled until the course has a reply-to address in its mailing settings and the
mail has a subject and content.

- Only students who can see their results receive the mail: those whose assessment is marked as final,
  or every participant in an evaluation-only phase
- Each student receives the mail once. If you unrelease and release the results again, only students
  who were not notified before are mailed
- A student whose mail could not be delivered is mailed again when you unrelease and release the
  results again
- If sending times out, PROMPT cannot tell who received the mail, so the students of that release
  are not mailed again automatically
- Besides the usual student placeholders, `{{coursePhaseName}}` and `{{coursePhaseLink}}` are available

#### Tutors Seeing Their Tutor Evaluation Results

When the tutor evaluation is enabled, its deadline has passed, and you release the results, every
tutor of a team sees a **Your Tutor Evaluation Results** card on the phase page. **View your results** opens a page with
what their students wrote about them. PROMPT matches the signed-in staff member to a tutor by their
university login in the team allocation phase that provides the teams, so the card only appears for
tutors listed there.

> 🔒 **Tutor results are anonymized.** A tutor sees the number of students who evaluated them, the
> average score of each competency that at least two students rated, and the written feedback
> without names. Positive and negative feedback are each shown only once at least two students wrote
> that kind, so no text points to a single student. Unreleasing the results hides the page again.

> ⏰ **Set a tutor evaluation deadline.** Tutors only see their results after the tutor evaluation
> deadline, even when the results are already released. While students can still submit, a tutor
> who reloads after each submission could otherwise tell from the changing averages and texts what
> that student wrote. A phase without a tutor evaluation deadline never shows tutors their results.

#### Evaluation-Only Phases

Turning **Assessment Enabled** off keeps the self, peer and tutor evaluations but removes the
lecturer-facing grading workflow from the phase. When it is off:

- The assessment schema, timeframe and visibility settings are hidden, and no assessment schema is required
- The participants table drops the score and grade-suggestion columns and tracks evaluation progress only
- Statistics, the per-participant assessment page and the assessment schema detail page are unavailable
- The CampusOnline grade export is hidden, since the phase produces no grades
- **Release Results** publishes evaluation results instead: each student sees their own self-evaluation
  and the averaged scores their peers gave them, with a PDF export

> 🔒 **Peer averages shown to students are anonymized**, here and in the assessment report alike. A
> competency with fewer than two distinct peer raters is not shown at all, so an average can never
> reveal a single teammate's score. Multiple ratings from the same peer do not satisfy that threshold.

**Unlocking a phase whose toggle is greyed out:** the switch locks as soon as tutor-facing assessment
data exists, so existing grades can never be hidden. To switch such a phase to evaluations only, remove
that data first, in this order:

1. Open the participant's assessment page and **Delete Summary** (removes the final status, grade
   suggestion and general remarks; this also works after the deadline)
2. Delete the individual competency assessments
3. Delete the action items
4. Clear the category comments (saving an empty comment is enough)

#### Logos Key for AI Features

When AI is enabled for your PROMPT instance, the **Settings** page has an **AI Features** card. AI
features of the phase call the model through Logos, the TUM AET gateway, with a key that belongs to
this phase. Paste the key and click **Save Key**. Without a key, the phase shows no AI features.

- Only course lecturers and admins see the card and can set, replace or remove the key
- The key is stored encrypted and is never shown again. The card shows its last four characters,
  who set it and when
- Logos meters usage per key. To give several phases a shared budget, enter the same key in each
- Copying a course does not copy the key, and deleting the phase deletes it

#### AI Suggestions for Action Items

Once a student's assessment is marked as final, and while the results are not released yet, the
**Action Items** card on the assessment page offers **Suggest Action Items** if the phase has a Logos
key. The model condenses the student's self and peer feedback into short suggestions. It
gives no grade and no judgement about the outcome, because your decision is already made.

- Each suggestion names the feedback items it is based on (`F1`, `F2`, ...). Hover over one to read
  the original feedback
- Edit a suggestion if needed and click **Add as Action Item**, or **Dismiss** it. Nothing is added
  unless you add it, and the student only sees action items after you release the results
- Names, emails, logins and matriculation numbers are removed from the feedback before it is sent
  to the model
- Every request and what you did with each suggestion is recorded in the AI audit log, which
  admins can open under **AI Calls**
- Course lecturers and admins can use it. Tutors don't see it yet, because the redaction needs the
  names and logins of the whole course staff, which tutors cannot read

---

## 🏗️ Creating and Editing Assessment Schemas

Assessment schemas define the structure of your evaluation through **Assessment Templates**.

### Understanding the Hierarchy

The assessment system uses a three-level hierarchy:

```text
Assessment Template
├── Categories (weighted groups)
│   ├── Competency 1 (individual skills with weights)
│   ├── Competency 2
│   └── ...
└── ...
```

### Creating a New Assessment Template

1. **Navigate to Settings**: In your assessment phase, go to the Settings page
2. **Create Template**: Click "Create New Template" in the template selector
3. **Fill Template Details**:
   - **Name**: A descriptive name for your template
   - **Description**: Brief explanation of the template's purpose

### Building the Competency Structure

Once your template is created, you need to build the competency structure:

#### Adding Categories

Categories are weighted groups of related competencies:

1. Click **"Add Category"**
2. Fill in the category details:
   - **Name**: Category title (e.g., "Technical Skills")
   - **Short Name**: Abbreviated version
   - **Description**: Brief explanation
   - **Weight**: Numerical weight for final score calculation
3. Click **"Create"**

#### Adding Competencies

Competencies are individual skills within categories:

1. Click **"Add Competency"** within a category
2. Complete the competency form:
   - **Name**: Competency title (e.g., "Programming Ability")
   - **Short Name**: Abbreviated version
   - **Weight**: Numerical weight within the category
   - **Description**: Brief explanation
   - **Score Level Descriptions**: Define what each level means:
     - **Very Bad**: Description for lowest performance
     - **Bad**: Description for below-average performance
     - **Ok**: Description for average performance
     - **Good**: Description for above-average performance
     - **Very Good**: Description for excellent performance

### Editing Existing Templates

- **Edit Categories**: Click the edit icon next to any category
- **Edit Competencies**: Click the edit icon next to any competency
- **Delete Items**: Click the trash icon (⚠️ this cannot be undone)
- **Reorder**: Drag a category by its header to move it, or drag a competency card to change its position within its category or to move it into another category. Students, tutors, and exports show categories and competencies in this order. New categories and competencies are added at the end.

Like other template changes, editing and reordering are disabled once assessment data has been submitted for the template.

### Templates of a Deleted Phase

Deleting an assessment phase permanently removes its configuration, assessments, evaluations, feedback, and action items. Templates the phase created are deleted with it, unless another phase still uses them. A copied course reuses the templates of the original course, for example. Such a template stays, and the phase using it (the one that starts first, if several do) becomes its owner and can keep editing it. The global default templates are never deleted.

### Exporting a Template

Open the template from the Settings page and click **Export** above its categories:

- **PDF**: Downloads the empty template as a PDF in the same layout as an exported assessment, with every competency and its score level descriptions.
- **JSON**: Downloads a machine-readable copy that **Import** accepts, for example to reuse the template in another phase.

📺 **Video Tutorial**: Coming soon

---

## 🤝 Showing Self and Peer Evaluation Results

Self and peer evaluation results appear in the assessment view automatically when the self/peer evaluation uses the **same schema** as the assessment. Because both then share the same competencies, each evaluation score lines up with its assessment competency without any extra configuration.

If a **different schema** is configured for self or peer evaluation, those scores are not shown in the assessment view (feedback items are still shown).

📺 **Video Tutorial**: Coming soon

---

## 🎓 Exporting Grades to CampusOnline

The **CampusOnline Grade Export** card at the bottom of the assessment settings fills your PROMPT grades into the exam list from CampusOnline, so you do not have to retype them.

The grades come from the **grade suggestion** of every assessment that is marked as final. Assessments that are not yet finalized are skipped.

### The Workflow

1. In CampusOnline, download the exam list for your course as a CSV file.
2. In PROMPT, open **Settings** in the assessment phase and upload that file into the CampusOnline Grade Export card.
3. Check the summary. PROMPT reports which rows it filled, which it skipped, and why.
4. Click **Download Filled CSV**.
5. Upload the downloaded file back into CampusOnline.

Steps 1 and 5 happen in CampusOnline; PROMPT is only involved in the middle.

### How Students Are Matched

PROMPT matches each row of your file to a student of the phase by **registration number** (compared against the student's matriculation number, ignoring leading zeros). Whenever the registration number matches nobody, whether the row has none or carries a number no student of the phase has, PROMPT falls back to matching by **family name and first name**.

If a row could match more than one student, PROMPT leaves it empty rather than guessing. Rows matched by name only are flagged in the summary so you can spot-check them.

### What Gets Changed

Only the **GRADE** and **DATE_OF_ASSESSMENT** columns are written. Every other column, the column order, the delimiter and the file's text encoding are handed back exactly as CampusOnline delivered them, so the file stays importable.

### Warnings to Watch For

| Warning                                      | What it means                                                                                                            |
| -------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| **Graded students missing from the CSV**      | These students are graded in PROMPT but have no row in your file, so their grade is not exported. Usually the wrong exam date or course group was downloaded. |
| **No matching student in this phase**        | The row belongs to a student who does not participate in this assessment phase.                                            |
| **Not graded in PROMPT yet**                 | The student was found, but their assessment is not marked as final. Finish grading and upload the file again.              |
| **Matches more than one student**            | Two students share the same name, so the row was left empty. Add the registration number to the file to resolve it.        |
| **Existing grades replaced**                 | The file already contained grades in those rows and PROMPT overwrote them.                                                |

📺 **Video Tutorial**: Coming soon

---

## 📈 How Average Scores Are Calculated

The assessment system uses a sophisticated weighted scoring algorithm to compute final scores.

### Score Level Conversion

Each score level is converted to a numerical value:

| Score Level | Numerical Value |
| ----------- | --------------- |
| Very Good   | 1.0             |
| Good        | 2.0             |
| Ok          | 3.0             |
| Bad         | 4.0             |
| Very Bad    | 5.0             |

### Calculation Process

The `getWeightedScoreLevel` function computes the final score through these steps:

#### 1. **Competency-Level Calculation**

For each competency with scores:

```text
Competency Score = (Sum of all scores × competency weight) / number of scores / total category competency weights
```

#### 2. **Category-Level Aggregation**

For each category:

```text
Category Score = Sum of all competency scores in category
Weighted Category Score = Category Score × category weight
```

#### 3. **Final Score Calculation**

```text
Final Score = Sum of all weighted category scores / Sum of all category weights
```

### Key Features

- **Weight-Based**: Both competency and category weights influence the final score
- **Proportional**: Only categories and competencies with actual scores contribute to the calculation
- **Flexible**: Handles partial assessments (not all competencies need scores)
- **Normalized**: Final score is normalized by the total weights of assessed categories

---

## 🎯 Best Practices

### Template Design

- **Clear Descriptions**: Write specific, measurable descriptions for each score level
- **Balanced Weights**: Distribute weights logically across categories and competencies
- **Consistent Granularity**: Keep similar levels of detail across all competencies

### Self and Peer Evaluation

- **Shared Schema**: Use the same schema for assessment and self/peer evaluation so evaluation results show up in the assessment view
- **Consistency**: Keep competency descriptions identical across the shared schema so scores stay comparable

---

### Getting Help

If you encounter issues not covered here:

1. Check that all required fields are filled
2. Verify date ranges and permissions
3. Contact your system administrator for technical support

---

✅ **You're all set!** Your assessment phase is now configured and ready for student evaluations.
