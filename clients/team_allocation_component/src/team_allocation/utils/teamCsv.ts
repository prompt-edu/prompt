import type { AttributeDef, ValueList } from '../interfaces/matching'

// The format is documented in docs/user/team_allocation_projects.md
export const TEAM_CSV_HEADER = ['name', 'description', 'min_size', 'max_size']

export const TEAM_CSV_DOCS_URL =
  'https://prompt-edu.github.io/prompt/user/team_allocation_projects#csv-import'

const csvCell = (value: string): string =>
  /[",\r\n]/.test(value) ? `"${value.replace(/"/g, '""')}"` : value

interface ExampleColumn {
  header: string
  // the cell of Project A, Project B leaves every constraint column empty
  cell: string
}

// An example import file that only uses what this phase has, so it imports as it is
export const buildExampleCsv = (attributes: AttributeDef[], valueLists: ValueList[]): string => {
  const columns: ExampleColumn[] = []
  const studyProgram = attributes.find((a) => a.key === 'studyProgram' && a.values.length > 0)
  if (studyProgram) columns.push({ header: '~study_program', cell: studyProgram.values[0].value })

  const language = attributes.find((a) => a.type === 'language')
  // B1/B2 when the question asks in pairs, B2 otherwise
  const step = language?.values.find((v) => v.value === '4')
  if (language && step) {
    columns.push({ header: `question:${language.label}`, cell: step.label })
    columns.push({ header: `question:${language.label} count`, cell: '2+' })
  }

  const skill = attributes.find((a) => a.source === 'survey' && a.key.startsWith('skill:'))
  if (skill) columns.push({ header: '~skills', cell: `${skill.label} (Good)` })

  if (valueLists.length > 0) columns.push({ header: 'country_list', cell: valueLists[0].name })

  const rows = [
    [...TEAM_CSV_HEADER, ...columns.map((c) => c.header)],
    [
      'Project A',
      'What the students build, in a few sentences.\nLine breaks are fine.',
      '4',
      '6',
      ...columns.map((c) => c.cell),
    ],
    ['Project B', 'Only a name and a description', '', '', ...columns.map(() => '')],
  ]
  return `${rows.map((row) => row.map(csvCell).join(',')).join('\n')}\n`
}
