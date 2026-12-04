import type { AttributeDef } from '../interfaces/matching'

export const TEAM_CSV_HEADER = ['name', 'minSize', 'maxSize']

const csvCell = (value: string): string =>
  /[",\r\n]/.test(value) ? `"${value.replace(/"/g, '""')}"` : value

const firstValued = (
  attributes: AttributeDef[],
  types: AttributeDef['type'][],
  preferred: string,
) =>
  attributes.find((a) => a.key === preferred && a.values.length > 0) ??
  attributes.find((a) => types.includes(a.type) && a.values.length > 0)

// An example import file that only uses attributes this phase has, so it imports as it is
export const buildExampleCsv = (attributes: AttributeDef[]): string => {
  const category = firstValued(attributes, ['category', 'multi'], 'device')
  const level = firstValued(attributes, ['level'], 'level')
  const columns = [
    ...TEAM_CSV_HEADER,
    ...(category ? [`${category.key}=${category.values[0].value}`] : []),
    ...(level ? [`~${level.key}>=4`] : []),
  ]
  const rows = [
    ['Project A', '5', '7', ...(category ? ['2-'] : []), ...(level ? ['1-'] : [])],
    ['Project B', '4', '6', ...(category ? ['1-2'] : []), ...(level ? [''] : [])],
  ]
  return `${[columns, ...rows].map((row) => row.map(csvCell).join(',')).join('\n')}\n`
}
