import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Alert,
  AlertDescription,
  AlertTitle,
  Badge,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Input,
  Label,
  openFileDownload,
  useToast,
} from '@tumaet/prompt-ui-components'
import { AlertCircle, AlertTriangle, CheckCircle2, Download, Loader2 } from 'lucide-react'
import { useState } from 'react'
import type { AttributeDef, ValueList } from '../../../interfaces/matching'
import type { TeamImportError, TeamImportResult } from '../../../interfaces/team'
import { teamAllocationCache } from '../../../network/cache'
import { importTeams } from '../../../network/mutations/importTeams'
import { formatConstraintChip } from '../../../utils/constraintFormat'
import { plural } from '../../../utils/plural'
import { serverErrorMessage } from '../../../utils/serverError'
import { buildExampleCsv, TEAM_CSV_DOCS_URL } from '../../../utils/teamCsv'

interface CsvImportDialogProps {
  phaseId: string
  attributes: AttributeDef[]
  valueLists: ValueList[]
  // The matching was saved before, so the import changes rules a lecturer already relied on
  savedOnce: boolean
  onClose: () => void
}

const downloadExample = (attributes: AttributeDef[], valueLists: ValueList[]) => {
  const url = URL.createObjectURL(
    new Blob([buildExampleCsv(attributes, valueLists)], { type: 'text/csv' }),
  )
  void openFileDownload({ downloadUrl: url, fileName: 'projects-example.csv' }).finally(() =>
    URL.revokeObjectURL(url),
  )
}

const LineList = ({ items }: { items: TeamImportError[] }) => (
  <ul className='mt-1 list-disc pl-4'>
    {items.map((item) => (
      <li key={`${item.line}-${item.message}`}>
        Line {item.line}: {item.message}
      </li>
    ))}
  </ul>
)

// Mount it only while open, so every opening starts empty
export const CsvImportDialog = ({
  phaseId,
  attributes,
  valueLists,
  savedOnce,
  onClose,
}: CsvImportDialogProps) => {
  const queryClient = useQueryClient()
  const { toast } = useToast()
  const [csv, setCsv] = useState('')
  const [fileName, setFileName] = useState('')
  // The check of exactly this text, so the import only runs after a clean check
  const [preview, setPreview] = useState<{ csv: string; result: TeamImportResult } | null>(null)

  const check = useMutation({
    mutationFn: (text: string) => importTeams(phaseId, text, true),
    onSuccess: (checked, text) => setPreview({ csv: text, result: checked }),
    onError: (error) =>
      toast({
        title: 'Could not check the file',
        description: serverErrorMessage(error, 'Please try again.'),
        variant: 'destructive',
      }),
  })

  const runImport = useMutation({
    mutationFn: (text: string) => importTeams(phaseId, text, false),
    onSuccess: (imported, text) => {
      teamAllocationCache.teamsChanged(queryClient, phaseId)
      if (imported.errors.length > 0) {
        setPreview({ csv: text, result: imported })
        return
      }
      toast({
        title: 'Projects imported',
        description: `${imported.created} created, ${imported.updated} updated, ${plural(imported.constraints, 'constraint')}.`,
      })
      onClose()
    },
    onError: (error) =>
      toast({
        title: 'Could not import the projects',
        description: serverErrorMessage(error, 'Please try again.'),
        variant: 'destructive',
      }),
  })

  const result = preview?.csv === csv ? preview.result : null
  const canImport = result !== null && result.errors.length === 0 && result.projects.length > 0

  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent className='sm:max-w-2xl max-h-[90vh] overflow-y-auto'>
        <DialogHeader>
          <DialogTitle>Import projects from CSV</DialogTitle>
          <DialogDescription>
            One row per project. Only the name column is required, description, sizes and constraint
            columns are optional. Projects are found by name, and an import replaces the constraints
            of an earlier import. Nothing is written when a row has an error.{' '}
            <a
              href={TEAM_CSV_DOCS_URL}
              target='_blank'
              rel='noreferrer'
              className='underline underline-offset-4'
            >
              All columns and examples
            </a>
          </DialogDescription>
        </DialogHeader>

        <div className='flex flex-wrap items-center gap-2'>
          <Label htmlFor='csv-file' className='sr-only'>
            CSV file
          </Label>
          <Input
            id='csv-file'
            type='file'
            accept='.csv,text/csv'
            className='w-auto'
            onChange={async (e) => {
              const input = e.target
              const file = input.files?.[0]
              if (!file) return
              const text = await file.text()
              // Choosing the same file again after fixing it checks it again
              input.value = ''
              setFileName(file.name)
              setCsv(text)
              check.mutate(text)
            }}
          />
          {fileName && <span className='text-sm text-muted-foreground'>{fileName}</span>}
          <Button
            variant='outline'
            size='sm'
            onClick={() => downloadExample(attributes, valueLists)}
          >
            <Download />
            Download example
          </Button>
        </div>

        {check.isPending && (
          <p className='flex items-center gap-2 text-sm text-muted-foreground'>
            <Loader2 className='h-4 w-4 animate-spin' />
            Checking the file
          </p>
        )}

        {result && result.errors.length > 0 && (
          <Alert variant='destructive'>
            <AlertCircle className='h-4 w-4' />
            <AlertTitle>The file has {plural(result.errors.length, 'error')}</AlertTitle>
            <AlertDescription>
              <LineList items={result.errors} />
            </AlertDescription>
          </Alert>
        )}

        {result && result.warnings.length > 0 && (
          <Alert>
            <AlertTriangle className='h-4 w-4' />
            <AlertTitle>{plural(result.warnings.length, 'warning')}</AlertTitle>
            <AlertDescription>
              <LineList items={result.warnings} />
            </AlertDescription>
          </Alert>
        )}

        {result && result.errors.length === 0 && result.projects.length === 0 && (
          <Alert>
            <AlertCircle className='h-4 w-4' />
            <AlertTitle>The file has no projects</AlertTitle>
          </Alert>
        )}

        {canImport && (
          <>
            <Alert>
              <CheckCircle2 className='h-4 w-4' />
              <AlertTitle>Ready to import</AlertTitle>
              <AlertDescription>
                {result.created} projects will be created and {result.updated} updated, with{' '}
                {plural(result.constraints, 'constraint')}.
                {savedOnce &&
                  ' The matching was saved before: the next matching run uses the new sizes and constraints.'}
              </AlertDescription>
            </Alert>
            <ul className='divide-y rounded-md border' aria-label='Projects in the file'>
              {result.projects.map((project) => (
                <li key={project.line} className='space-y-1.5 p-3'>
                  <div className='flex items-center gap-2'>
                    <span className='font-medium'>{project.name}</span>
                    <Badge variant='outline'>{project.exists ? 'Update' : 'New'}</Badge>
                  </div>
                  {project.constraints.length === 0 ? (
                    <p className='text-sm text-muted-foreground'>No constraints</p>
                  ) : (
                    <div className='flex flex-wrap gap-1.5'>
                      {project.constraints.map((constraint, index) => (
                        <Badge
                          // a row has no ids yet, and its constraints keep the order of the file
                          key={index}
                          variant={constraint.hard ? 'secondary' : 'outline'}
                          className='font-normal'
                        >
                          {formatConstraintChip(constraint, attributes, valueLists)}
                        </Badge>
                      ))}
                    </div>
                  )}
                </li>
              ))}
            </ul>
          </>
        )}

        <DialogFooter>
          <Button variant='outline' onClick={onClose}>
            Cancel
          </Button>
          <Button
            onClick={() => runImport.mutate(csv)}
            disabled={!canImport || runImport.isPending}
          >
            {runImport.isPending && <Loader2 className='animate-spin' />}
            Import
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
