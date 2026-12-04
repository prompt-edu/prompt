import {
  Badge,
  Button,
  cn,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  Input,
  ProfilePicture,
} from '@tumaet/prompt-ui-components'
import { ChevronLeft, ChevronRight, Loader2, Lock, X } from 'lucide-react'
import { lazy, type ReactNode, Suspense, useState } from 'react'
import { useMatchingData, useMatchingSettings } from '../MatchingContext'
import { locationOf, placementOrigin, rankOf, studentName, suggestTeams } from '../utils/board'
import {
  boundsLabel,
  memberRuleStatus,
  ruleKey,
  ruleLabel,
  studentMatches,
  TEAM_SIZE_KEY,
  valueLabel,
} from '../utils/constraints'
import { useMatchingUiStore } from '../zustand/useMatchingUiStore'
import { ErrorBoundary } from './ErrorBoundary'
import { LevelBadge } from './LevelBadge'
import { suggestionDetail } from './MoveDialog'

const StudentNotesAndHistory = lazy(() =>
  import('core/provide').then((module) => ({ default: module.StudentNotesAndHistory })),
)
const PhaseStudentDetails = lazy(() =>
  import('core/provide').then((module) => ({ default: module.PhaseStudentDetails })),
)

const TONE_CLASS = {
  ok: 'bg-green-100 text-green-700 dark:bg-green-950 dark:text-green-300',
  info: 'bg-blue-100 text-blue-700 dark:bg-blue-950 dark:text-blue-300',
  soft: 'bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300',
  hard: 'bg-red-100 text-red-700 dark:bg-red-950 dark:text-red-300',
}

const Caption = ({ children }: { children: ReactNode }) => (
  <h3 className='mt-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground'>
    {children}
  </h3>
)

const FromCore = ({ children }: { children: ReactNode }) => (
  <ErrorBoundary
    fallback={<p className='text-sm text-muted-foreground'>This part could not be loaded.</p>}
  >
    <Suspense fallback={<Loader2 className='mx-auto size-5 animate-spin' aria-label='Loading' />}>
      {children}
    </Suspense>
  </ErrorBoundary>
)

/** The wide student dialog: matching decisions on the left, everything PROMPT knows on the right. */
export const StudentDetailDialog = ({ studentId }: { studentId: string }) => {
  const { model } = useMatchingData()
  const { phaseId, courseId, config, attributes, teamById, runOps, moveStudent } =
    useMatchingSettings()
  const set = useMatchingUiStore((s) => s.set)
  const [query, setQuery] = useState('')
  const { board, teams } = model
  const student = board.studentById.get(studentId)
  if (!student) return null

  const id = studentId
  const name = studentName(student)
  const placement = board.placementById.get(id)
  const locked = placement?.locked ?? false
  const origin = placementOrigin(placement)
  const location = locationOf(board, id)
  const teamId = location.kind === 'team' ? location.teamId : null
  const state = teamId ? teams.get(teamId) : undefined
  const siblings =
    location.kind === 'team'
      ? (state?.members ?? [])
      : location.kind === 'waitlist'
        ? board.waitlist
        : board.pool
  const index = siblings.findIndex((s) => s.courseParticipationId === id)
  const previous = siblings[index - 1]
  const next = siblings[index + 1]
  const rank = teamId ? rankOf(student, teamId) : null
  const preferences = [...student.preferences].sort((a, b) => a.rank - b.rank)
  const excluded = [...(board.exclusionsById.get(id) ?? [])]
  const fit = state
    ? state.evaluation.results.filter(
        (r) => r.rule.attributeKey !== TEAM_SIZE_KEY && studentMatches(student, r.rule),
      )
    : []
  const suggestions = suggestTeams(student, teams, board, attributes, query)
  const open = (other: string) => set({ detailStudentId: other })
  const where =
    location.kind === 'team'
      ? `in ${state?.team.name ?? 'project'}`
      : location.kind === 'waitlist'
        ? 'on the waitlist'
        : 'without team'

  const profile: [string, string][] = [
    ['Email', student.email],
    ['Study program', student.studyProgram ?? '-'],
    ['Degree', student.studyDegree ?? '-'],
    ['Semester', student.semester?.toString() ?? '-'],
    ['Gender', student.gender ?? '-'],
    ['Nationality', student.nationality ?? '-'],
    ...[...attributes.values()]
      // Profile fields are listed above already
      .filter((a) => a.source !== 'profile' && (student.attributes[a.key] ?? []).length > 0)
      .map((a): [string, string] => [
        a.label,
        (student.attributes[a.key] ?? []).map((v) => valueLabel(attributes, a.key, v)).join(', '),
      ]),
  ]

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && set({ detailStudentId: null })}>
      <DialogContent className='flex h-[min(900px,calc(100vh-2rem))] w-[min(1320px,calc(100vw-2rem))] max-w-none flex-col gap-0 overflow-hidden p-0 [&>button:last-child]:hidden'>
        <div className='flex flex-wrap items-center gap-3.5 border-b px-5 py-4'>
          <ProfilePicture
            firstName={student.firstName}
            lastName={student.lastName}
            studentId={student.studentId}
            size='lg'
          />
          <div className='min-w-0 flex-1'>
            <DialogTitle className='flex flex-wrap items-center gap-2 text-lg'>
              {name} <LevelBadge level={student.level} />
            </DialogTitle>
            <DialogDescription className='text-[13px]'>
              {[
                student.studyProgram,
                student.studyDegree,
                student.semester !== null && `semester ${student.semester}`,
                student.email,
              ]
                .filter(Boolean)
                .join(' · ')}
            </DialogDescription>
          </div>
          <span className='text-xs tabular-nums text-muted-foreground'>
            {index + 1} of {siblings.length} {where}
          </span>
          <Button
            variant='outline'
            size='icon'
            disabled={!previous}
            aria-label='Previous student'
            onClick={() => previous && open(previous.courseParticipationId)}
          >
            <ChevronLeft className='size-4' />
          </Button>
          <Button
            variant='outline'
            size='icon'
            disabled={!next}
            aria-label='Next student'
            onClick={() => next && open(next.courseParticipationId)}
          >
            <ChevronRight className='size-4' />
          </Button>
          <Button
            variant='outline'
            size='icon'
            aria-label='Close'
            onClick={() => set({ detailStudentId: null })}
          >
            <X className='size-4' />
          </Button>
        </div>

        <div className='grid min-h-0 flex-1 overflow-auto min-[900px]:grid-cols-[340px_minmax(0,1fr)] min-[900px]:overflow-hidden'>
          <aside
            aria-label='Matching'
            className='flex flex-col gap-2 border-b bg-card p-4 min-[900px]:overflow-auto min-[900px]:border-r min-[900px]:border-b-0'
          >
            <div className='flex flex-col gap-2 rounded-lg border bg-background p-3'>
              <div className='flex flex-wrap items-center gap-2 text-[15px] font-semibold'>
                <Badge variant={location.kind === 'pool' ? 'outline' : 'secondary'}>
                  {location.kind === 'team'
                    ? 'In project'
                    : location.kind === 'waitlist'
                      ? 'Waitlist'
                      : 'Open'}
                </Badge>
                {state?.team.name ??
                  (location.kind === 'waitlist' ? 'On the waitlist' : 'Without team')}
                {locked && <Lock className='size-4 text-amber-600' aria-label='Locked' />}
              </div>
              <p className='text-xs text-muted-foreground'>
                {location.kind === 'team'
                  ? rank !== null
                    ? `Choice #${rank} of ${preferences.length}`
                    : config.surveyEnabled
                      ? 'Not among the preferences'
                      : 'No survey in this phase'
                  : location.kind === 'waitlist'
                    ? `Position ${placement?.waitlistPosition}${placement?.waitlistManual ? ', moved by hand' : ''}`
                    : 'Not placed yet.'}
              </p>
              {origin && <p className='text-xs text-muted-foreground'>{origin}</p>}
              <div className='flex flex-wrap gap-1.5'>
                {teamId && (
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={() =>
                      runOps([{ type: 'lock', courseParticipationIds: [id], locked: !locked }])
                    }
                  >
                    {locked ? 'Unlock' : 'Lock to this project'}
                  </Button>
                )}
                {location.kind !== 'pool' && (
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={() => moveStudent(id, { kind: 'pool' })}
                  >
                    Remove from {teamId ? 'project' : 'waitlist'}
                  </Button>
                )}
                {config.waitlistAllowed && location.kind !== 'waitlist' && (
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={() => moveStudent(id, { kind: 'waitlist' })}
                  >
                    To waitlist
                  </Button>
                )}
                {teamId && (
                  <Button
                    size='sm'
                    variant='outline'
                    title='For example a conflict of interest. Runs and manual moves skip this project.'
                    onClick={() =>
                      runOps([
                        { type: 'exclude', courseParticipationId: id, teamId, excluded: true },
                      ])
                    }
                  >
                    Never in this project
                  </Button>
                )}
              </div>
              {excluded.length > 0 && (
                <div className='flex flex-wrap items-center gap-1 text-xs text-muted-foreground'>
                  Never in:
                  {excluded.map((excludedTeam) => (
                    <span
                      key={excludedTeam}
                      className='inline-flex items-center gap-0.5 rounded bg-red-100 px-1.5 text-red-700 dark:bg-red-950 dark:text-red-300'
                    >
                      {teamById.get(excludedTeam)?.name ?? 'Unknown'}
                      <button
                        type='button'
                        aria-label={`Allow ${teamById.get(excludedTeam)?.name ?? 'this project'} again`}
                        onClick={() =>
                          runOps([
                            {
                              type: 'exclude',
                              courseParticipationId: id,
                              teamId: excludedTeam,
                              excluded: false,
                            },
                          ])
                        }
                      >
                        <X className='size-3' />
                      </button>
                    </span>
                  ))}
                </div>
              )}
            </div>

            {state && (
              <>
                <Caption>Counts for in {state.team.name}</Caption>
                {fit.length ? (
                  <ul className='flex flex-col gap-1'>
                    {fit.map((result) => {
                      const status = memberRuleStatus(student, result)
                      return (
                        <li
                          key={ruleKey(result.rule)}
                          className='flex items-center gap-2 rounded-md border px-2 py-1.5 text-[13px]'
                        >
                          <span className='min-w-0 flex-1'>
                            {ruleLabel(result.rule, attributes)}
                            <small className='block text-xs text-muted-foreground'>
                              {boundsLabel(result.rule)} · {result.rule.hard ? 'hard' : 'soft'}
                            </small>
                          </span>
                          <Badge className={cn('border-transparent', TONE_CLASS[status.tone])}>
                            {status.text}
                          </Badge>
                        </li>
                      )
                    })}
                  </ul>
                ) : (
                  <p className='text-xs text-muted-foreground'>
                    Counts for none of the project constraints.
                  </p>
                )}
                <p className='text-xs text-muted-foreground'>
                  "Needed here": the constraint breaks if this student leaves.
                </p>
              </>
            )}

            {config.surveyEnabled && (
              <>
                <Caption>Project preferences</Caption>
                {preferences.length ? (
                  <ol className='flex flex-col gap-0.5'>
                    {preferences.map((preference) => {
                      const other = teams.get(preference.teamId)
                      const isExcluded = excluded.includes(preference.teamId)
                      return (
                        <li
                          key={preference.teamId}
                          title={isExcluded ? 'Excluded from this project' : undefined}
                          className={cn(
                            'flex items-center gap-2 rounded-md px-2 py-0.5 text-[13px]',
                            preference.teamId === teamId &&
                              'bg-blue-100 font-semibold text-blue-700 dark:bg-blue-950 dark:text-blue-300',
                            isExcluded && 'line-through opacity-50',
                          )}
                        >
                          <b className='w-5 text-right tabular-nums'>{preference.rank}</b>
                          <span className='flex-1'>{other?.team.name ?? 'Unknown project'}</span>
                          <span
                            className='text-[11px] tabular-nums text-muted-foreground'
                            title='Students in project now'
                          >
                            {other?.members.length ?? 0}
                            {other?.evaluation.maxSize != null && ` / ${other.evaluation.maxSize}`}
                          </span>
                        </li>
                      )
                    })}
                  </ol>
                ) : (
                  <p className='text-xs text-muted-foreground'>Did not answer the survey.</p>
                )}
              </>
            )}

            <Caption>Move to another project</Caption>
            <Input
              className='h-8'
              placeholder='Search projects'
              aria-label='Search projects'
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
            <ul className='flex flex-col gap-1'>
              {suggestions.map((s) => (
                <li
                  key={s.team.id}
                  className='flex items-center gap-2 rounded-md border px-2 py-1.5 text-[13px]'
                >
                  <span className='min-w-0 flex-1'>
                    {s.team.name}
                    <small className='block text-xs text-muted-foreground'>
                      {suggestionDetail(s)}
                    </small>
                  </span>
                  <Button
                    size='sm'
                    variant='outline'
                    onClick={() => moveStudent(id, { kind: 'team', teamId: s.team.id })}
                  >
                    Move
                  </Button>
                </li>
              ))}
              {!suggestions.length && (
                <li className='text-xs text-muted-foreground'>No project matches.</li>
              )}
            </ul>
          </aside>

          <main className='flex flex-col gap-3.5 p-4 min-[900px]:overflow-auto'>
            <section className='flex flex-col gap-2.5 rounded-lg border bg-card p-3.5'>
              <h3 className='text-sm font-semibold'>Profile</h3>
              <p className='-mt-1.5 text-xs text-muted-foreground'>
                Core profile and the attributes this phase matches on
              </p>
              <dl className='grid grid-cols-[repeat(auto-fill,minmax(160px,1fr))] gap-x-3.5 gap-y-2 text-[13px]'>
                {profile.map(([label, value]) => (
                  <div key={label} className='min-w-0 break-words'>
                    <dt className='text-[11px] text-muted-foreground'>{label}</dt>
                    <dd>{value}</dd>
                  </div>
                ))}
              </dl>
            </section>
            <div className='grid items-start gap-3.5 min-[900px]:grid-cols-2'>
              <section aria-label='Earlier phases' className='flex min-w-0 flex-col gap-3.5'>
                <FromCore key={id}>
                  <PhaseStudentDetails
                    courseId={courseId}
                    coursePhaseId={phaseId}
                    courseParticipationId={id}
                    studentId={student.studentId}
                  />
                </FromCore>
              </section>
              <section aria-label='Notes and history' className='flex min-w-0 flex-col gap-3.5'>
                <FromCore key={id}>
                  <StudentNotesAndHistory studentId={student.studentId} />
                </FromCore>
              </section>
            </div>
          </main>
        </div>
      </DialogContent>
    </Dialog>
  )
}
