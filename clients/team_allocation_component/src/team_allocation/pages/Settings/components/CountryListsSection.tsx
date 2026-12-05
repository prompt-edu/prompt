import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert,
  AlertDescription,
  Button,
  countriesArr,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  ErrorPage,
  getCountryName,
  Input,
  Label,
  MultiSelect,
  QueryGate,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  useToast,
} from '@tumaet/prompt-ui-components'
import { Globe, Loader2, Pencil, Plus } from 'lucide-react'
import { useState } from 'react'
import type { Constraint, ValueList, ValueListInput } from '../../../interfaces/matching'
import type { TeamWithSize } from '../../../interfaces/team'
import { teamAllocationCache, teamAllocationKeys } from '../../../network/cache'
import { deleteValueList, saveValueList } from '../../../network/mutations/saveValueList'
import { getAllTeams } from '../../../network/queries/getAllTeams'
import { getConstraints } from '../../../network/queries/getConstraints'
import { getMatchingWorkspace } from '../../../network/queries/getMatchingWorkspace'
import { getValueLists } from '../../../network/queries/getValueLists'
import { serverErrorMessage } from '../../../utils/serverError'
import { listUsage } from '../../../utils/valueLists'
import { DeleteDialog } from './DeleteDialog'
import { SettingsSection } from './SettingsLayout'

const COUNTRY_OPTIONS = countriesArr.map((country) => ({
  value: country.value,
  label: country.label,
}))

const countryNames = (codes: string[]): string =>
  codes.map((code) => getCountryName(code) ?? code).join(', ')

export const CountryListsSection = ({ phaseId }: { phaseId: string }) => {
  const queryClient = useQueryClient()
  const { toast } = useToast()
  const [edit, setEdit] = useState<ValueList | 'new' | null>(null)

  const listsQuery = useQuery<ValueList[]>({
    queryKey: teamAllocationKeys.matching.valueLists(phaseId),
    queryFn: () => getValueLists(phaseId),
  })
  const constraintsQuery = useQuery<Constraint[]>({
    queryKey: teamAllocationKeys.matching.constraints(phaseId),
    queryFn: () => getConstraints(phaseId),
  })
  const teamsQuery = useQuery<TeamWithSize[]>({
    queryKey: teamAllocationKeys.teams(phaseId),
    queryFn: () => getAllTeams(phaseId),
  })
  const workspaceQuery = useQuery({
    queryKey: teamAllocationKeys.matching.workspace(phaseId),
    queryFn: () => getMatchingWorkspace(phaseId),
  })
  const savedOnce = workspaceQuery.data?.savedVersion != null

  const showError = (title: string) => (error: unknown) =>
    toast({
      title,
      description: serverErrorMessage(error, 'Please try again.'),
      variant: 'destructive',
    })

  const saveMutation = useMutation({
    mutationFn: ({ id, input }: { id?: string; input: ValueListInput }) =>
      saveValueList(phaseId, input, id),
    onSuccess: () => {
      teamAllocationCache.valueListsChanged(queryClient, phaseId)
      setEdit(null)
    },
    onError: showError('Could not save the list'),
  })
  const deleteMutation = useMutation({
    mutationFn: (id: string) => deleteValueList(phaseId, id),
    onSuccess: () => teamAllocationCache.valueListsChanged(queryClient, phaseId),
    onError: showError('Could not delete the list'),
  })

  const lists = [...(listsQuery.data ?? [])].sort((a, b) => a.name.localeCompare(b.name))
  const teamNameById = new Map((teamsQuery.data ?? []).map((t) => [t.id, t.name]))
  const usage = (id: string) => listUsage(id, constraintsQuery.data ?? [], teamNameById)

  return (
    <SettingsSection
      icon={<Globe className='h-5 w-5 text-primary' />}
      title='Country lists'
      description='Countries a project must not take members from. Add the constraint "Nationality is in list" with none to a project. A change to a list applies to every project that uses it.'
      action={
        <Button variant='outline' size='sm' onClick={() => setEdit('new')}>
          <Plus />
          Add list
        </Button>
      }
    >
      <QueryGate
        queries={[listsQuery]}
        errorFallback={({ refetch }) => (
          <ErrorPage onRetry={refetch} description='Could not fetch the country lists' />
        )}
      >
        {lists.length === 0 ? (
          <p className='text-sm text-muted-foreground'>No country lists yet.</p>
        ) : (
          <div className='rounded-md border'>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Name</TableHead>
                  <TableHead>Countries</TableHead>
                  <TableHead>Used by</TableHead>
                  <TableHead className='w-24' />
                </TableRow>
              </TableHeader>
              <TableBody>
                {lists.map((list) => {
                  const usedBy = usage(list.id)
                  return (
                    <TableRow key={list.id}>
                      <TableCell className='font-medium'>{list.name}</TableCell>
                      <TableCell className='max-w-sm'>
                        <p className='line-clamp-2 text-sm'>{countryNames(list.values)}</p>
                      </TableCell>
                      <TableCell className='text-sm text-muted-foreground'>
                        {usedBy.length ? usedBy.join(', ') : 'No project'}
                      </TableCell>
                      <TableCell>
                        <div className='flex justify-end gap-1'>
                          <Button
                            variant='ghost'
                            size='sm'
                            aria-label={`Edit ${list.name}`}
                            onClick={() => setEdit(list)}
                          >
                            <Pencil />
                          </Button>
                          <DeleteDialog
                            entityName='country list'
                            name={list.name}
                            disabled={
                              deleteMutation.isPending && deleteMutation.variables === list.id
                            }
                            onDelete={() => deleteMutation.mutate(list.id)}
                          />
                        </div>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </div>
        )}
      </QueryGate>

      {edit !== null && (
        <CountryListDialog
          list={edit === 'new' ? undefined : edit}
          // Changing a list a saved matching relies on changes the next run
          warnSaved={savedOnce && edit !== 'new' && usage(edit.id).length > 0}
          isPending={saveMutation.isPending}
          onSubmit={(input) =>
            saveMutation.mutate({ id: edit === 'new' ? undefined : edit.id, input })
          }
          onClose={() => setEdit(null)}
        />
      )}
    </SettingsSection>
  )
}

interface CountryListDialogProps {
  // undefined adds a new list
  list?: ValueList
  warnSaved: boolean
  isPending: boolean
  onSubmit: (input: ValueListInput) => void
  onClose: () => void
}

// Mount it only while open, so every opening starts from the given list
const CountryListDialog = ({
  list,
  warnSaved,
  isPending,
  onSubmit,
  onClose,
}: CountryListDialogProps) => {
  const [name, setName] = useState(list?.name ?? '')
  const [countries, setCountries] = useState<string[]>(list?.values ?? [])
  const valid = name.trim() !== '' && countries.length > 0

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{list ? 'Edit country list' : 'Add country list'}</DialogTitle>
          <DialogDescription>
            A project with the constraint "Nationality is in list" and none takes no members from
            these countries. A student without a nationality counts as not on the list.
          </DialogDescription>
        </DialogHeader>
        <form
          id='country-list-form'
          className='space-y-4'
          onSubmit={(e) => {
            e.preventDefault()
            if (valid)
              onSubmit({ name: name.trim(), attributeKey: 'nationality', values: countries })
          }}
        >
          <div className='space-y-2'>
            <Label htmlFor='country-list-name'>Name</Label>
            <Input
              id='country-list-name'
              value={name}
              autoFocus
              onChange={(e) => setName(e.target.value)}
            />
          </div>
          <div className='space-y-2'>
            <Label htmlFor='country-list-countries'>Countries</Label>
            <MultiSelect
              id='country-list-countries'
              options={COUNTRY_OPTIONS}
              defaultValue={countries}
              onValueChange={setCountries}
              placeholder='Choose countries'
              maxCount={4}
            />
          </div>
          {warnSaved && (
            <Alert>
              <AlertDescription>
                The matching was saved before. The saved allocation stays as it is, but the next
                matching run uses the changed list.
              </AlertDescription>
            </Alert>
          )}
        </form>
        <DialogFooter>
          <Button variant='outline' onClick={onClose}>
            Cancel
          </Button>
          <Button type='submit' form='country-list-form' disabled={isPending || !valid}>
            {isPending && <Loader2 className='animate-spin' />}
            {list ? 'Save' : 'Add'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
