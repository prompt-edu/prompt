import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  Badge,
  Button,
  ErrorPage,
  QueryGate,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  useToast,
} from '@tumaet/prompt-ui-components'
import { FileUp, Pencil, Plus, Users2, X } from 'lucide-react'
import { type ReactNode, useState } from 'react'
import { ConstraintDialog } from '../../../components/ConstraintDialog'
import type {
  AttributeDef,
  Constraint,
  ConstraintInput,
  ValueList,
} from '../../../interfaces/matching'
import type { TeamWithSize } from '../../../interfaces/team'
import { teamAllocationCache, teamAllocationKeys } from '../../../network/cache'
import { createTeams } from '../../../network/mutations/createTeams'
import { deleteConstraint } from '../../../network/mutations/deleteConstraint'
import { deleteTeam } from '../../../network/mutations/deleteTeam'
import { saveConstraint } from '../../../network/mutations/saveConstraint'
import { updateTeam } from '../../../network/mutations/updateTeam'
import { getAllTeams } from '../../../network/queries/getAllTeams'
import { getConstraints } from '../../../network/queries/getConstraints'
import { getMatchingWorkspace } from '../../../network/queries/getMatchingWorkspace'
import { getValueLists } from '../../../network/queries/getValueLists'
import { formatConstraintChip, formatTeamSize } from '../../../utils/constraintFormat'
import { serverErrorMessage } from '../../../utils/serverError'
import { CsvImportDialog } from './CsvImportDialog'
import { DeleteDialog } from './DeleteDialog'
import { SettingsSection } from './SettingsLayout'
import { TeamDialog, type TeamFormValues } from './TeamDialog'
import { TutorImportDialog } from './TutorImportDialog'

const newConstraint = (teamIds: string[]): ConstraintInput => ({
  teamIds,
  attributeKey: '',
  operator: 'eq',
  value: '',
  values: [],
  min: null,
  max: null,
  every: false,
  hard: true,
  weight: 10,
  origin: 'project',
  active: true,
})

const toInput = ({ id: _id, createdAt: _createdAt, ...input }: Constraint): ConstraintInput => input

interface ConstraintEdit {
  id?: string
  input: ConstraintInput
}

interface StartTileProps {
  icon: ReactNode
  title: string
  description: string
  onClick: () => void
}

const StartTile = ({ icon, title, description, onClick }: StartTileProps) => (
  <button
    type='button'
    onClick={onClick}
    className='flex flex-col items-center gap-2 rounded-lg border border-dashed p-6 text-center transition-colors hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'
  >
    {icon}
    <span className='font-medium'>{title}</span>
    <span className='text-sm text-muted-foreground'>{description}</span>
  </button>
)

interface ProjectsSectionProps {
  phaseId: string
  attributes: AttributeDef[]
}

export const ProjectsSection = ({ phaseId, attributes }: ProjectsSectionProps) => {
  const queryClient = useQueryClient()
  const { toast } = useToast()

  const [teamEdit, setTeamEdit] = useState<TeamWithSize | 'new' | null>(null)
  const [csvOpen, setCsvOpen] = useState(false)
  const [constraintEdit, setConstraintEdit] = useState<ConstraintEdit | null>(null)
  const [pendingChange, setPendingChange] = useState<(() => void) | null>(null)

  const teamsQuery = useQuery<TeamWithSize[]>({
    queryKey: teamAllocationKeys.teams(phaseId),
    queryFn: () => getAllTeams(phaseId),
  })
  const constraintsQuery = useQuery<Constraint[]>({
    queryKey: teamAllocationKeys.matching.constraints(phaseId),
    queryFn: () => getConstraints(phaseId),
  })
  const workspaceQuery = useQuery({
    queryKey: teamAllocationKeys.matching.workspace(phaseId),
    queryFn: () => getMatchingWorkspace(phaseId),
  })
  const valueListsQuery = useQuery<ValueList[]>({
    queryKey: teamAllocationKeys.matching.valueLists(phaseId),
    queryFn: () => getValueLists(phaseId),
  })
  const valueLists = valueListsQuery.data ?? []

  // Once the matching was saved, sizes and project constraints are rules lecturers relied on
  const savedOnce = workspaceQuery.data?.savedVersion != null
  const confirmIfSaved = (change: () => void) =>
    savedOnce ? setPendingChange(() => change) : change()

  const showError = (title: string) => (error: unknown) =>
    toast({
      title,
      description: serverErrorMessage(error, 'Please try again.'),
      variant: 'destructive',
    })

  const teamMutation = useMutation({
    mutationFn: (values: TeamFormValues & { id?: string }) =>
      values.id
        ? updateTeam(
            phaseId,
            values.id,
            values.name,
            values.minSize,
            values.maxSize,
            values.description,
          )
        : createTeams(phaseId, [values.name], values.minSize, values.maxSize, values.description),
    onSuccess: () => {
      teamAllocationCache.teamsChanged(queryClient, phaseId)
      setTeamEdit(null)
    },
    onError: showError('Could not save the project'),
  })

  const deleteTeamMutation = useMutation({
    mutationFn: (teamId: string) => deleteTeam(phaseId, teamId),
    onSuccess: () => teamAllocationCache.teamsChanged(queryClient, phaseId),
    onError: showError('Could not delete the project'),
  })

  const constraintMutation = useMutation({
    mutationFn: ({ id, input }: ConstraintEdit) => saveConstraint(phaseId, input, id),
    onSuccess: () => {
      teamAllocationCache.constraintsChanged(queryClient, phaseId)
      setConstraintEdit(null)
    },
    onError: showError('Could not save the constraint'),
  })

  const deleteConstraintMutation = useMutation({
    mutationFn: (constraintId: string) => deleteConstraint(phaseId, constraintId),
    onSuccess: () => teamAllocationCache.constraintsChanged(queryClient, phaseId),
    onError: showError('Could not delete the constraint'),
  })

  const submitTeam = (values: TeamFormValues) => {
    if (teamEdit === 'new' || teamEdit === null) return teamMutation.mutate(values)
    const sizeChanged = values.minSize !== teamEdit.minSize || values.maxSize !== teamEdit.maxSize
    const save = () => teamMutation.mutate({ ...values, id: teamEdit.id })
    if (sizeChanged) confirmIfSaved(save)
    else save()
  }

  const teams = [...(teamsQuery.data ?? [])].sort((a, b) => a.name.localeCompare(b.name))
  const projectConstraints = (constraintsQuery.data ?? []).filter((c) => c.origin === 'project')
  const everyTeamConstraints = projectConstraints.filter((c) => c.teamIds.length === 0)
  const teamNameById = new Map(teams.map((t) => [t.id, t.name]))

  const constraintScope = (teamIds: string[]) =>
    teamIds.length === 0
      ? 'every project'
      : teamIds.map((id) => teamNameById.get(id) ?? 'a deleted project').join(', ')

  const renderChips = (constraints: Constraint[]) => (
    <div className='flex flex-wrap gap-1.5'>
      {constraints.map((constraint) => (
        <Badge
          key={constraint.id}
          variant={constraint.hard ? 'secondary' : 'outline'}
          className='gap-1 pr-1 font-normal'
        >
          <button
            type='button'
            className='hover:underline'
            onClick={() => setConstraintEdit({ id: constraint.id, input: toInput(constraint) })}
          >
            {formatConstraintChip(constraint, attributes, valueLists)}
          </button>
          <button
            type='button'
            aria-label='Delete constraint'
            className='rounded-sm p-0.5 hover:bg-muted'
            onClick={() => confirmIfSaved(() => deleteConstraintMutation.mutate(constraint.id))}
          >
            <X className='h-3 w-3' />
          </button>
        </Badge>
      ))}
    </div>
  )

  return (
    <SettingsSection
      icon={<Users2 className='h-5 w-5 text-primary' />}
      title='Projects'
      description='The teams students are matched to. A size set here is a hard bound. Project constraints say what a team needs, apply in every matching run and can only be changed here.'
      action={
        teams.length > 0 && (
          <div className='flex flex-wrap gap-2'>
            <Button variant='outline' size='sm' onClick={() => setCsvOpen(true)}>
              <FileUp />
              Import CSV
            </Button>
            <TutorImportDialog />
            <Button variant='outline' size='sm' onClick={() => setTeamEdit('new')}>
              <Plus />
              Add project
            </Button>
          </div>
        )
      }
    >
      <QueryGate
        queries={[teamsQuery, constraintsQuery]}
        errorFallback={({ refetch }) => (
          <ErrorPage onRetry={refetch} description='Could not fetch the projects' />
        )}
      >
        {teams.length === 0 ? (
          <div className='grid gap-4 sm:grid-cols-2'>
            <StartTile
              icon={<Plus className='h-6 w-6 text-primary' />}
              title='Add a project'
              description='Name and description first, sizes and constraints later.'
              onClick={() => setTeamEdit('new')}
            />
            <StartTile
              icon={<FileUp className='h-6 w-6 text-primary' />}
              title='Import from CSV'
              description='One row per project, with description, sizes and constraints if you like.'
              onClick={() => setCsvOpen(true)}
            />
          </div>
        ) : (
          <>
            <div className='flex flex-wrap items-center gap-2 text-sm'>
              <span className='font-medium'>Every project:</span>
              {everyTeamConstraints.length > 0 ? (
                renderChips(everyTeamConstraints)
              ) : (
                <span className='text-muted-foreground'>No shared constraints</span>
              )}
              <Button
                variant='ghost'
                size='sm'
                onClick={() => setConstraintEdit({ input: newConstraint([]) })}
              >
                <Plus className='h-4 w-4 mr-1' />
                Constraint
              </Button>
            </div>
            <div className='rounded-md border'>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Name</TableHead>
                    <TableHead>Size</TableHead>
                    <TableHead>Constraints</TableHead>
                    <TableHead className='w-32' />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {teams.map((team) => (
                    <TableRow key={team.id}>
                      <TableCell className='max-w-md'>
                        <div className='font-medium'>{team.name}</div>
                        {team.description && (
                          <p className='line-clamp-2 whitespace-pre-line text-sm text-muted-foreground'>
                            {team.description}
                          </p>
                        )}
                      </TableCell>
                      <TableCell className='whitespace-nowrap text-muted-foreground'>
                        {formatTeamSize({
                          minSize: team.minSize ?? null,
                          maxSize: team.maxSize ?? null,
                        })}
                      </TableCell>
                      <TableCell>
                        {renderChips(projectConstraints.filter((c) => c.teamIds.includes(team.id)))}
                      </TableCell>
                      <TableCell>
                        <div className='flex justify-end gap-1'>
                          <Button
                            variant='ghost'
                            size='sm'
                            aria-label={`Add a constraint to ${team.name}`}
                            onClick={() => setConstraintEdit({ input: newConstraint([team.id]) })}
                          >
                            <Plus className='h-4 w-4' />
                          </Button>
                          <Button
                            variant='ghost'
                            size='sm'
                            aria-label={`Edit ${team.name}`}
                            onClick={() => setTeamEdit(team)}
                          >
                            <Pencil className='h-4 w-4' />
                          </Button>
                          <DeleteDialog
                            entityName='project'
                            name={team.name}
                            disabled={
                              deleteTeamMutation.isPending &&
                              deleteTeamMutation.variables === team.id
                            }
                            onDelete={() => deleteTeamMutation.mutate(team.id)}
                          />
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </>
        )}
      </QueryGate>

      {teamEdit !== null && (
        <TeamDialog
          team={
            teamEdit === 'new'
              ? undefined
              : {
                  name: teamEdit.name,
                  description: teamEdit.description ?? '',
                  minSize: teamEdit.minSize ?? null,
                  maxSize: teamEdit.maxSize ?? null,
                }
          }
          isPending={teamMutation.isPending}
          onSubmit={submitTeam}
          onClose={() => setTeamEdit(null)}
        />
      )}

      {csvOpen && (
        <CsvImportDialog
          phaseId={phaseId}
          attributes={attributes}
          valueLists={valueLists}
          savedOnce={savedOnce}
          onClose={() => setCsvOpen(false)}
        />
      )}

      {constraintEdit !== null && (
        <ConstraintDialog
          initial={constraintEdit.input}
          isNew={!constraintEdit.id}
          scope={constraintScope(constraintEdit.input.teamIds)}
          attributes={attributes}
          valueLists={valueLists}
          isPending={constraintMutation.isPending}
          onSubmit={(input) =>
            confirmIfSaved(() => constraintMutation.mutate({ id: constraintEdit.id, input }))
          }
          onClose={() => setConstraintEdit(null)}
        />
      )}

      <AlertDialog
        open={pendingChange !== null}
        onOpenChange={(open) => !open && setPendingChange(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Change the rules of a saved matching?</AlertDialogTitle>
            <AlertDialogDescription>
              The matching was saved before. The saved allocation stays as it is, but the next
              matching run uses the changed team sizes and constraints, and the matching page shows
              that they changed since the last run.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                pendingChange?.()
                setPendingChange(null)
              }}
            >
              Change
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </SettingsSection>
  )
}
