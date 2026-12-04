import { DragDropContext, type DropResult } from '@hello-pangea/dnd'
import { QueryGate, useToast } from '@tumaet/prompt-ui-components'
import { useCallback, useEffect, useMemo, useRef } from 'react'
import { useParams } from 'react-router-dom'
import type { Op, Workspace } from '../../interfaces/matching'
import {
  type StreamStatus,
  useMatchingEvents,
  useMatchingOps,
  useMatchingWorkspace,
} from '../../network/matching/useMatching'
import { BottomPanel, filterViews } from './components/BottomPanel'
import { CardPopover } from './components/CardPopover'
import { ConstraintBuilderDialog } from './components/ConstraintBuilderDialog'
import { ConstraintSummaryDialog } from './components/ConstraintSummaryDialog'
import { DistributeDialog } from './components/DistributeDialog'
import { MatchingHeader } from './components/MatchingHeader'
import { MoveDialog } from './components/MoveDialog'
import { ProjectBoard } from './components/ProjectBoard'
import { PublishDialog } from './components/PublishDialog'
import { SaveDialog } from './components/SaveDialog'
import { StudentDetailDialog } from './components/StudentDetailDialog'
import { POOL, useBoardModel, WAITLIST } from './hooks/useBoardModel'
import {
  type MatchingData,
  MatchingDataContext,
  type MatchingSettings,
  MatchingSettingsContext,
  type MoveTarget,
} from './MatchingContext'
import { isExcluded, studentName, waitlistInsertPosition } from './utils/board'
import { attributeIndex } from './utils/constraints'
import { useMatchingUiStore } from './zustand/useMatchingUiStore'

const TEAM_PREFIX = 'team:'

const Dialogs = () => {
  const dialog = useMatchingUiStore((s) => s.dialog)
  const detailStudentId = useMatchingUiStore((s) => s.detailStudentId)
  const moveStudentId = useMatchingUiStore((s) => s.moveStudentId)
  return (
    <>
      {dialog?.type === 'constraints' && <ConstraintSummaryDialog />}
      {dialog?.type === 'builder' && (
        <ConstraintBuilderDialog teamId={dialog.teamId} constraintId={dialog.constraintId} />
      )}
      {dialog?.type === 'distribute' && <DistributeDialog />}
      {dialog?.type === 'save' && <SaveDialog />}
      {dialog?.type === 'publish' && <PublishDialog />}
      {detailStudentId && <StudentDetailDialog studentId={detailStudentId} />}
      {moveStudentId && <MoveDialog studentId={moveStudentId} />}
    </>
  )
}

const MatchingWorkspace = ({
  workspace,
  phaseId,
  courseId,
  streamStatus,
}: {
  workspace: Workspace
  phaseId: string
  courseId: string
  streamStatus: StreamStatus
}) => {
  const model = useBoardModel(workspace)
  const { mutate } = useMatchingOps(phaseId)
  const { toast } = useToast()
  const set = useMatchingUiStore((s) => s.set)
  // Callbacks read the latest board without changing identity, so cards do not re-render
  const modelRef = useRef(model)
  modelRef.current = model

  const runOps = useCallback((ops: Op[]) => mutate(ops), [mutate])

  const moveStudent = useCallback(
    (id: string, target: MoveTarget) => {
      const { board } = modelRef.current
      if (target.kind === 'team' && isExcluded(board, id, target.teamId)) {
        const student = board.studentById.get(id)
        const team = workspace.teams.find((t) => t.id === target.teamId)
        toast({
          title: `${student ? studentName(student) : 'This student'} is excluded from ${team?.name ?? 'this project'}.`,
          variant: 'destructive',
        })
        return
      }
      runOps([
        target.kind === 'waitlist'
          ? { type: 'waitlist', courseParticipationIds: [id], position: target.position }
          : {
              type: 'move',
              courseParticipationIds: [id],
              teamId: target.kind === 'team' ? target.teamId : null,
            },
      ])
    },
    [runOps, toast, workspace.teams],
  )

  const attributes = useMemo(() => attributeIndex(workspace.attributes), [workspace.attributes])
  const teamById = useMemo(() => new Map(workspace.teams.map((t) => [t.id, t])), [workspace.teams])
  const settings = useMemo<MatchingSettings>(
    () => ({
      phaseId,
      courseId,
      config: workspace.config,
      attributes,
      teamById,
      runOps,
      moveStudent,
    }),
    [phaseId, courseId, workspace.config, attributes, teamById, runOps, moveStudent],
  )
  const data = useMemo<MatchingData>(() => ({ workspace, model }), [workspace, model])

  const onDragEnd = ({ draggableId, source, destination }: DropResult) => {
    const target = destination?.droppableId
    if (!destination || !target) return
    if (target.startsWith(TEAM_PREFIX)) {
      if (target !== source.droppableId) {
        moveStudent(draggableId, { kind: 'team', teamId: target.slice(TEAM_PREFIX.length) })
      }
    } else if (target === POOL) {
      if (source.droppableId !== POOL) moveStudent(draggableId, { kind: 'pool' })
    } else if (target === WAITLIST) {
      if (source.droppableId === WAITLIST && source.index === destination.index) return
      const order = model.board.waitlist.map((s) => s.courseParticipationId)
      const visible = filterViews(
        model.views.get(WAITLIST) ?? [],
        useMatchingUiStore.getState().poolSearch,
      ).map((v) => v.student.courseParticipationId)
      moveStudent(draggableId, {
        kind: 'waitlist',
        position: waitlistInsertPosition(order, visible, draggableId, destination.index),
      })
    }
  }

  return (
    <MatchingSettingsContext.Provider value={settings}>
      <MatchingDataContext.Provider value={data}>
        <DragDropContext
          onDragStart={() => set({ hoverCard: null, highlight: null })}
          onDragEnd={onDragEnd}
        >
          <div className='flex min-h-full flex-col gap-3'>
            <MatchingHeader streamStatus={streamStatus} />
            <ProjectBoard />
            <BottomPanel />
          </div>
        </DragDropContext>
        <CardPopover />
        <Dialogs />
      </MatchingDataContext.Provider>
    </MatchingSettingsContext.Provider>
  )
}

/** Live, shared team matching: drag students into projects, run the solver, save and publish. */
const MatchingPage = () => {
  const { phaseId = '', courseId = '' } = useParams<{ phaseId: string; courseId: string }>()
  const workspaceQuery = useMatchingWorkspace(phaseId)
  const streamStatus = useMatchingEvents(phaseId)
  const reset = useMatchingUiStore((s) => s.reset)

  useEffect(() => {
    reset()
    return reset
  }, [reset])

  // Gate only the first load: a failed refetch keeps the board and shows a banner instead
  return workspaceQuery.data ? (
    <MatchingWorkspace
      workspace={workspaceQuery.data}
      phaseId={phaseId}
      courseId={courseId}
      streamStatus={streamStatus}
    />
  ) : (
    <QueryGate queries={[workspaceQuery]}>{null}</QueryGate>
  )
}

export default MatchingPage
