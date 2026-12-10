import {
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  ErrorPage,
  QueryGate,
} from '@tumaet/prompt-ui-components'
import { AlertCircle, Loader2, Plus } from 'lucide-react'
import { useState } from 'react'
import { useParams } from 'react-router-dom'

import type { ActionItem, UpdateActionItemRequest } from '../../../../../interfaces/actionItem'
import { useStudentAssessmentStore } from '../../../../../zustand/useStudentAssessmentStore'
import { ItemRow } from '../../../../components/ItemRow'
import { useGetActionItemsForStudent } from '../../../../hooks/useGetActionItemsForStudent'
import { useGetCoursePhaseConfig } from '../../../../hooks/useGetCoursePhaseConfig'
import { useCreateActionItem } from '../hooks/useCreateActionItem'
import { useDeleteActionItem } from '../hooks/useDeleteActionItem'
import { useUpdateActionItem } from '../hooks/useUpdateActionItem'
import { ActionItemSuggestions } from './ActionItemSuggestions/ActionItemSuggestions'
import { DeleteActionItemDialog } from './DeleteActionItemDialog'

interface ActionItemPanelProps {
  readOnly?: boolean
  actionItems?: ActionItem[]
}

export function ActionItemPanel({ readOnly = false, actionItems }: ActionItemPanelProps) {
  const { courseParticipationID } = useParams<{ courseParticipationID: string }>()
  const [error, setError] = useState<string | undefined>(undefined)
  const [savingItemId, setSavingItemId] = useState<string | undefined>(undefined)
  const [itemValues, setItemValues] = useState<Record<string, string>>({})
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false)
  const [itemToDelete, setItemToDelete] = useState<string | undefined>(undefined)

  const { data: coursePhaseConfig } = useGetCoursePhaseConfig()
  const { assessmentCompletion } = useStudentAssessmentStore()

  // Action items are written once the assessment decision is made, so completing the assessment
  // does not lock them; releasing the results does.
  const resultsReleased = coursePhaseConfig?.resultsReleased ?? false
  const locked = readOnly || (!!assessmentCompletion?.completed && resultsReleased)
  const showSuggestions =
    !readOnly &&
    !!coursePhaseConfig?.aiAvailable &&
    !!assessmentCompletion?.completed &&
    !resultsReleased &&
    !!courseParticipationID

  const actionItemsQuery = useGetActionItemsForStudent(!readOnly)
  const { actionItems: fetchedActionItems, isPending: isGetActionItemsPending } = actionItemsQuery

  const {
    mutate: createActionItem,
    mutateAsync: createActionItemAsync,
    isPending: isCreatePending,
  } = useCreateActionItem(setError)
  const { mutate: updateActionItem, isPending: isUpdatePending } = useUpdateActionItem(setError)
  const { mutate: deleteActionItem, isPending: isDeletePending } = useDeleteActionItem(setError)

  const resolvedActionItems = readOnly ? (actionItems ?? []) : fetchedActionItems

  const handleAddActionItem = async () => {
    if (locked) return

    await createActionItem({
      courseParticipationID: courseParticipationID ?? '',
      action: '',
    })
  }

  const handleTextChange = (itemId: string, value: string) => {
    setItemValues((prev) => ({ ...prev, [itemId]: value }))
  }

  const handleTextBlur = (itemId: string) => {
    if (locked) return

    const item = resolvedActionItems.find((it) => it.id === itemId)
    const value = itemValues[itemId]

    if (item && value !== undefined && value.trim() !== item.action.trim()) {
      setSavingItemId(item.id)

      const updateRequest: UpdateActionItemRequest = {
        id: item.id,
        courseParticipationID: courseParticipationID ?? '',
        action: value.trim(),
      }

      updateActionItem(updateRequest, {
        onSuccess: () => {
          setSavingItemId(undefined)
        },
        onError: () => {
          setSavingItemId(undefined)
        },
      })
    }
  }

  const openDeleteDialog = (itemId: string) => {
    if (!locked) {
      setItemToDelete(itemId)
      setDeleteDialogOpen(true)
    }
  }

  const confirmDelete = () => {
    if (itemToDelete) {
      deleteActionItem(itemToDelete, {
        onSuccess: () => {
          setDeleteDialogOpen(false)
        },
      })
    }
  }

  const cancelDelete = () => {
    setDeleteDialogOpen(false)
    setItemToDelete(undefined)
  }

  const isPending = isGetActionItemsPending || isCreatePending || isUpdatePending || isDeletePending

  return (
    <QueryGate
      queries={[actionItemsQuery]}
      loadingFallback={
        <div className='flex justify-center items-center h-64'>
          <Loader2 className='h-12 w-12 animate-spin text-primary' />
        </div>
      }
      errorFallback={({ refetch }) => (
        <ErrorPage message='Error loading action items' onRetry={refetch} />
      )}
    >
      <Card>
        <CardHeader>
          <CardTitle>Action Items</CardTitle>
          {coursePhaseConfig?.actionItemsVisible && !readOnly && (
            <p className='text-xs text-gray-500 dark:text-gray-400 mt-1'>
              These action items will be visible to the student once results are released.
            </p>
          )}
        </CardHeader>
        <CardContent className='space-y-2'>
          {readOnly && resolvedActionItems.length === 0 && (
            <div className='text-sm text-muted-foreground'>No action items available.</div>
          )}
          {resolvedActionItems.map((item) => (
            <ItemRow
              key={item.id}
              type='action'
              item={item}
              value={itemValues[item.id] ?? item.action}
              onTextChange={handleTextChange}
              onTextBlur={handleTextBlur}
              onDelete={openDeleteDialog}
              isSaving={savingItemId === item.id}
              isPending={isPending}
              isDisabled={locked || readOnly}
            />
          ))}

          {!locked && (
            <Button
              variant='outline'
              className='w-full border-dashed flex items-center justify-center p-6 hover:bg-muted/50 transition-colors'
              onClick={handleAddActionItem}
              disabled={isPending || locked}
              title={
                locked ? 'Results released - cannot add new action items' : 'Add new action item'
              }
            >
              {isCreatePending ? (
                <Loader2 className='h-5 w-5 mr-2 animate-spin text-muted-foreground' />
              ) : (
                <Plus className='h-5 w-5 mr-2 text-muted-foreground' />
              )}
              <span className='text-muted-foreground'>Add Action Item</span>
            </Button>
          )}

          {showSuggestions && (
            // The page stays mounted when switching participants, so the key starts the
            // suggestions afresh and one student's suggestions are never added to another.
            <ActionItemSuggestions
              key={courseParticipationID}
              courseParticipationID={courseParticipationID ?? ''}
              onAdd={(action) =>
                createActionItemAsync({
                  courseParticipationID: courseParticipationID ?? '',
                  action,
                })
              }
            />
          )}

          {error && (
            <div className='flex items-center gap-2 text-destructive text-xs p-2 mt-2 bg-destructive/10 rounded-md'>
              <AlertCircle className='h-3 w-3' />
              <p>{error}</p>
            </div>
          )}
        </CardContent>
      </Card>

      <DeleteActionItemDialog
        open={deleteDialogOpen}
        onOpenChange={setDeleteDialogOpen}
        onConfirm={confirmDelete}
        onCancel={cancelDelete}
        isDeleting={isDeletePending}
      />
    </QueryGate>
  )
}
