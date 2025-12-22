import { Button, DeleteConfirmation, useToast } from '@tumaet/prompt-ui-components'
import { Edit, Trash2, Copy } from 'lucide-react'
import { useState } from 'react'
import { deleteCourse } from '@core/network/mutations/deleteCourse'
import { useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { EditCourseDialog } from './EditCourseDialog'
import { CopyCourseDialog } from './CopyCourseDialog'

export const EditCourseDropdown = (): JSX.Element => {
  const { courseId } = useParams<{ courseId: string }>()
  const [deleteDialogOpen, setDeleteDialogOpen] = useState(false)
  const [editCourseDialogOpen, setEditCourseDialogOpen] = useState(false)
  const [copyCourseDialogOpen, setCopyCourseDialogOpen] = useState(false)
  const { toast } = useToast()
  const queryClient = useQueryClient()
  const navigate = useNavigate()

  const { mutate: mutateDeleteCourse } = useMutation({
    mutationFn: () => deleteCourse(courseId ?? ''),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['courses'] })
      navigate('/management/courses')
    },
    onError: () => {
      toast({
        title: 'Failed to Delete Course',
        description: 'Please try again later!',
        variant: 'destructive',
      })
    },
  })

  const handleDelete = (deleteConfirmed: boolean) => {
    if (deleteConfirmed) {
      mutateDeleteCourse()
    }
  }

  return (
    <>
      {/* Horizontal action list */}
      <div className='flex items-center gap-2 -ml-[12px]'>
        <Button variant='ghost' onClick={() => setEditCourseDialogOpen(true)} size='sm'>
          <Edit className='h-4 w-4' />
          Edit Course
        </Button>

        <Button variant='ghost' onClick={() => setCopyCourseDialogOpen(true)} size='sm'>
          <Copy className='h-4 w-4' />
          Copy Course
        </Button>

        <Button variant='ghost' onClick={() => setDeleteDialogOpen(true)} size='sm'>
          <Trash2 className='h-4 w-4' />
          Delete Course
        </Button>
      </div>

      {deleteDialogOpen && (
        <DeleteConfirmation
          isOpen={deleteDialogOpen}
          setOpen={setDeleteDialogOpen}
          deleteMessage='Are you sure you want to delete this course?'
          customWarning={`This action cannot be undone. All student associations with this course will be lost.
If you want to keep the course data, consider archiving it instead.`}
          onClick={handleDelete}
        />
      )}

      {editCourseDialogOpen && (
        <EditCourseDialog
          isOpen={editCourseDialogOpen}
          onClose={() => setEditCourseDialogOpen(false)}
        />
      )}

      {copyCourseDialogOpen && (
        <CopyCourseDialog
          courseId={courseId ?? ''}
          isOpen={copyCourseDialogOpen}
          onClose={() => setCopyCourseDialogOpen(false)}
          useTemplateCopy={false}
          createTemplate={false}
        />
      )}
    </>
  )
}
