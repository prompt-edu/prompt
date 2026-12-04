import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Alert,
  AlertDescription,
  AlertTitle,
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
  Input,
  Label,
  openFileDownload,
  Textarea,
  useToast,
} from '@tumaet/prompt-ui-components'
import { AlertCircle, CheckCircle2, Download, FileUp, Loader2 } from 'lucide-react'
import { useState } from 'react'
import type { AttributeDef } from '../../../interfaces/matching'
import type { TeamImportResult } from '../../../interfaces/team'
import { teamAllocationCache } from '../../../network/cache'
import { importTeams } from '../../../network/mutations/importTeams'
import { serverErrorMessage } from '../../../utils/serverError'
import { buildExampleCsv } from '../../../utils/teamCsv'

interface CsvImportDialogProps {
  phaseId: string
  attributes: AttributeDef[]
  // The matching was saved before, so the import changes rules a lecturer already relied on
  savedOnce: boolean
}

const downloadExample = (attributes: AttributeDef[]) => {
  const url = URL.createObjectURL(new Blob([buildExampleCsv(attributes)], { type: 'text/csv' }))
  void openFileDownload({ downloadUrl: url, fileName: 'projects-example.csv' }).finally(() =>
    URL.revokeObjectURL(url),
  )
}

export const CsvImportDialog = ({ phaseId, attributes, savedOnce }: CsvImportDialogProps) => {
  const queryClient = useQueryClient()
  const { toast } = useToast()
  const [open, setOpen] = useState(false)
  const [csv, setCsv] = useState('')
  // The dry run of exactly this text, so the import only runs after a clean preview
  const [preview, setPreview] = useState<{ csv: string; result: TeamImportResult } | null>(null)

  const close = () => {
    setOpen(false)
    setCsv('')
    setPreview(null)
  }

  const dryRun = useMutation({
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
    onSuccess: (imported) => {
      teamAllocationCache.teamsChanged(queryClient, phaseId)
      if (imported.errors.length > 0) {
        setPreview({ csv, result: imported })
        return
      }
      toast({
        title: 'Projects imported',
        description: `${imported.created} created, ${imported.updated} updated, ${imported.constraints} constraints.`,
      })
      close()
    },
    onError: (error) =>
      toast({
        title: 'Could not import the projects',
        description: serverErrorMessage(error, 'Please try again.'),
        variant: 'destructive',
      }),
  })

  const result = preview?.csv === csv ? preview.result : null
  const canImport = result !== null && result.errors.length === 0

  return (
    <Dialog open={open} onOpenChange={(next) => (next ? setOpen(true) : close())}>
      <DialogTrigger asChild>
        <Button variant='outline' size='sm'>
          <FileUp className='h-4 w-4 mr-2' />
          Import CSV
        </Button>
      </DialogTrigger>
      <DialogContent className='sm:max-w-2xl max-h-[90vh] overflow-y-auto'>
        <DialogHeader>
          <DialogTitle>Import projects from CSV</DialogTitle>
          <DialogDescription>
            One row per project with the columns name, minSize and maxSize, then one column per
            constraint such as device=MacBook or skill:id&gt;=4. Start a column with ~ for a soft
            constraint. A cell holds the count of matching members: 2 (exactly), 1-3, 2- (at least)
            or -3 (at most). Projects are matched by name, and the constraints of an existing
            project are replaced. Nothing is written when a row has an error.
          </DialogDescription>
        </DialogHeader>

        <div className='flex flex-wrap items-center gap-2'>
          <Button variant='outline' size='sm' onClick={() => downloadExample(attributes)}>
            <Download className='h-4 w-4 mr-2' />
            Download example
          </Button>
          <Label htmlFor='csv-file' className='sr-only'>
            CSV file
          </Label>
          <Input
            id='csv-file'
            type='file'
            accept='.csv,text/csv'
            className='w-auto'
            onChange={async (e) => {
              const file = e.target.files?.[0]
              if (file) setCsv(await file.text())
            }}
          />
        </div>

        <div className='space-y-2'>
          <Label htmlFor='csv-text'>CSV</Label>
          <Textarea
            id='csv-text'
            rows={8}
            className='font-mono text-xs'
            value={csv}
            onChange={(e) => setCsv(e.target.value)}
            placeholder='name,minSize,maxSize'
          />
        </div>

        {result && result.errors.length > 0 && (
          <Alert variant='destructive'>
            <AlertCircle className='h-4 w-4' />
            <AlertTitle>The file has {result.errors.length} errors</AlertTitle>
            <AlertDescription>
              <ul className='mt-1 list-disc pl-4'>
                {result.errors.map((error) => (
                  <li key={`${error.line}-${error.message}`}>
                    Line {error.line}: {error.message}
                  </li>
                ))}
              </ul>
            </AlertDescription>
          </Alert>
        )}

        {canImport && (
          <Alert>
            <CheckCircle2 className='h-4 w-4' />
            <AlertTitle>Ready to import</AlertTitle>
            <AlertDescription>
              {result.created} projects will be created and {result.updated} updated, with{' '}
              {result.constraints} constraints.
              {savedOnce &&
                ' The matching was saved before: the next matching run uses the new sizes and constraints.'}
            </AlertDescription>
          </Alert>
        )}

        <DialogFooter>
          <Button variant='outline' onClick={close}>
            Cancel
          </Button>
          {canImport ? (
            <Button onClick={() => runImport.mutate(csv)} disabled={runImport.isPending}>
              {runImport.isPending && <Loader2 className='h-4 w-4 mr-2 animate-spin' />}
              Import
            </Button>
          ) : (
            <Button onClick={() => dryRun.mutate(csv)} disabled={!csv.trim() || dryRun.isPending}>
              {dryRun.isPending && <Loader2 className='h-4 w-4 mr-2 animate-spin' />}
              Check file
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
