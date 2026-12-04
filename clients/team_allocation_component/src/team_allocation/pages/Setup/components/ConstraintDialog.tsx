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
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Switch,
} from '@tumaet/prompt-ui-components'
import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { NumberInput } from '../../../components/NumberInput'
import type {
  AttributeDef,
  AttributeValue,
  ConstraintInput,
  ConstraintOperator,
} from '../../../interfaces/matching'
import {
  OPERATOR_LABELS,
  operatorsFor,
  TEAM_SIZE_KEY,
  unknownAttributeLabel,
  validateConstraintInput,
} from '../../../utils/constraintFormat'
import { levelLabel } from '../../../utils/level'

const LEVEL_VALUES: AttributeValue[] = [1, 2, 3, 4, 5].map((level) => ({
  value: String(level),
  label: levelLabel(level),
  count: 0,
}))

interface ConstraintDialogProps {
  initial: ConstraintInput
  isNew: boolean
  // Which projects it applies to, for the description
  scope: string
  attributes: AttributeDef[]
  isPending: boolean
  onSubmit: (input: ConstraintInput) => void
  onClose: () => void
}

// Mount it only while open, so every opening starts from the given constraint
export const ConstraintDialog = ({
  initial,
  isNew,
  scope,
  attributes,
  isPending,
  onSubmit,
  onClose,
}: ConstraintDialogProps) => {
  const [input, setInput] = useState<ConstraintInput>(initial)
  const [submitted, setSubmitted] = useState(false)

  const choosable = attributes.filter((a) => a.key !== TEAM_SIZE_KEY)
  const attribute = choosable.find((a) => a.key === input.attributeKey)
  const isTeamSize = input.attributeKey === TEAM_SIZE_KEY
  // A constraint can outlive its attribute, for example a deleted skill
  const isUnknown = input.attributeKey !== '' && !isTeamSize && !attribute
  const operators = operatorsFor(attribute)
  const values = attribute?.values.length
    ? attribute.values
    : attribute?.type === 'level'
      ? LEVEL_VALUES
      : []
  const error = validateConstraintInput(input)

  const setAttribute = (attributeKey: string) => {
    const next = choosable.find((a) => a.key === attributeKey)
    setInput({
      ...input,
      attributeKey,
      operator: operatorsFor(next).includes(input.operator) ? input.operator : 'eq',
      value: '',
    })
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className='sm:max-w-lg'>
        <DialogHeader>
          <DialogTitle>{isNew ? 'Add constraint' : 'Edit constraint'}</DialogTitle>
          <DialogDescription>
            Counts the members of {scope} who match the rule. A hard constraint always holds, a soft
            one costs its weight for every missing or extra member.
          </DialogDescription>
        </DialogHeader>
        <form
          id='constraint-form'
          className='space-y-4'
          onSubmit={(e) => {
            e.preventDefault()
            setSubmitted(true)
            if (!error) onSubmit({ ...input, value: isTeamSize ? '' : input.value.trim() })
          }}
        >
          <div className='space-y-2'>
            <Label htmlFor='constraint-attribute'>Attribute</Label>
            <Select value={input.attributeKey} onValueChange={setAttribute}>
              <SelectTrigger id='constraint-attribute'>
                <SelectValue placeholder='Choose an attribute' />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={TEAM_SIZE_KEY}>Team size (every member)</SelectItem>
                {isUnknown && (
                  <SelectItem value={input.attributeKey}>
                    {unknownAttributeLabel(input.attributeKey)}
                  </SelectItem>
                )}
                {choosable.map((a) => (
                  <SelectItem key={a.key} value={a.key}>
                    {a.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {input.attributeKey && !isTeamSize && (
            <div className='grid grid-cols-[auto_1fr] gap-4'>
              <div className='space-y-2'>
                <Label htmlFor='constraint-operator'>Operator</Label>
                <Select
                  value={input.operator}
                  onValueChange={(operator) =>
                    setInput({ ...input, operator: operator as ConstraintOperator })
                  }
                >
                  <SelectTrigger id='constraint-operator' className='w-32'>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {operators.map((operator) => (
                      <SelectItem key={operator} value={operator}>
                        {OPERATOR_LABELS[operator]}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className='space-y-2'>
                <Label htmlFor='constraint-value'>Value</Label>
                {values.length > 0 ? (
                  <Select
                    value={input.value}
                    onValueChange={(value) => setInput({ ...input, value })}
                  >
                    <SelectTrigger id='constraint-value'>
                      <SelectValue placeholder='Choose a value' />
                    </SelectTrigger>
                    <SelectContent>
                      {values.map((v) => (
                        <SelectItem key={v.value} value={v.value}>
                          {v.label}
                          {v.count > 0 && ` (${v.count})`}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                ) : (
                  <Input
                    id='constraint-value'
                    value={input.value}
                    onChange={(e) => setInput({ ...input, value: e.target.value })}
                  />
                )}
              </div>
            </div>
          )}

          <div className='grid grid-cols-2 gap-4'>
            <div className='space-y-2'>
              <Label htmlFor='constraint-min'>At least</Label>
              <NumberInput
                id='constraint-min'
                min={0}
                value={input.min}
                onValueChange={(min) => setInput({ ...input, min })}
              />
            </div>
            <div className='space-y-2'>
              <Label htmlFor='constraint-max'>At most</Label>
              <NumberInput
                id='constraint-max'
                min={0}
                value={input.max}
                onValueChange={(max) => setInput({ ...input, max })}
              />
            </div>
          </div>

          <div className='flex flex-wrap items-end gap-6'>
            <div className='flex items-center gap-2'>
              <Switch
                id='constraint-hard'
                checked={input.hard}
                onCheckedChange={(hard) => setInput({ ...input, hard })}
              />
              <Label htmlFor='constraint-hard'>Hard</Label>
            </div>
            {!input.hard && (
              <div className='space-y-2'>
                <Label htmlFor='constraint-weight'>Weight (1 to 100)</Label>
                <NumberInput
                  id='constraint-weight'
                  min={1}
                  max={100}
                  className='w-24'
                  value={input.weight}
                  onValueChange={(weight) => setInput({ ...input, weight: weight ?? Number.NaN })}
                />
              </div>
            )}
          </div>

          {submitted && error && <p className='text-sm text-destructive'>{error}</p>}
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>
            Cancel
          </Button>
          <Button type='submit' form='constraint-form' disabled={isPending}>
            {isPending && <Loader2 className='h-4 w-4 mr-2 animate-spin' />}
            {isNew ? 'Add' : 'Save'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
