import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
  Label,
  Textarea,
} from '@tumaet/prompt-ui-components'
import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { NumberInput } from '../../../components/NumberInput'
import type { MatchingTeam } from '../../../interfaces/matching'
import { validateTeamSize } from '../../../utils/constraintFormat'

// The server allows as many characters, Textarea counts UTF-16 units and so stays below
const MAX_DESCRIPTION_LENGTH = 10000

export type TeamFormValues = Omit<MatchingTeam, 'id'> & { description: string }

interface TeamDialogProps {
  // undefined adds a new team, which asks for the name and description only
  team?: TeamFormValues
  isPending: boolean
  onSubmit: (values: TeamFormValues) => void
  onClose: () => void
}

// Mount it only while open, so every opening starts from the given team
export const TeamDialog = ({ team, isPending, onSubmit, onClose }: TeamDialogProps) => {
  const [values, setValues] = useState<TeamFormValues>(
    team ?? { name: '', description: '', minSize: null, maxSize: null },
  )
  const sizeError = validateTeamSize(values.minSize, values.maxSize)

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{team ? 'Edit project' : 'Add project'}</DialogTitle>
          <DialogDescription>
            {team
              ? 'A size is a hard bound for the matching. Leave it empty to size the team with constraints instead.'
              : 'Students read the description when they rank the projects. Sizes and constraints follow later.'}
          </DialogDescription>
        </DialogHeader>
        <form
          id='team-form'
          className='space-y-4'
          // Cmd+Enter (Ctrl+Enter) submits from any field, also from the description
          onKeyDown={(e) => {
            if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
              e.preventDefault()
              e.currentTarget.requestSubmit()
            }
          }}
          onSubmit={(e) => {
            e.preventDefault()
            if (!isPending && !sizeError && values.name.trim())
              onSubmit({
                ...values,
                name: values.name.trim(),
                description: values.description.trim(),
              })
          }}
        >
          <div className='space-y-2'>
            <Label htmlFor='team-name'>Name</Label>
            <Input
              id='team-name'
              value={values.name}
              autoFocus
              onChange={(e) => setValues({ ...values, name: e.target.value })}
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='team-description'>Description</Label>
            <Textarea
              id='team-description'
              rows={5}
              maxLength={MAX_DESCRIPTION_LENGTH}
              value={values.description}
              placeholder='What the project is about'
              onChange={(e) => setValues({ ...values, description: e.target.value })}
            />
          </div>
          {team && (
            <div className='grid grid-cols-2 gap-4'>
              <div className='space-y-2'>
                <Label htmlFor='team-min-size'>Minimum size</Label>
                <NumberInput
                  id='team-min-size'
                  min={0}
                  value={values.minSize}
                  onValueChange={(minSize) => setValues({ ...values, minSize })}
                />
              </div>
              <div className='space-y-2'>
                <Label htmlFor='team-max-size'>Maximum size</Label>
                <NumberInput
                  id='team-max-size'
                  min={1}
                  value={values.maxSize}
                  onValueChange={(maxSize) => setValues({ ...values, maxSize })}
                />
              </div>
            </div>
          )}
          {sizeError && <p className='text-sm text-destructive'>{sizeError}</p>}
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>
            Cancel
          </Button>
          <Button
            type='submit'
            form='team-form'
            disabled={isPending || !!sizeError || !values.name.trim()}
          >
            {isPending && <Loader2 className='h-4 w-4 mr-2 animate-spin' />}
            {team ? 'Save' : 'Add'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
