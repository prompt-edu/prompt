import {
  Badge,
  Card,
  CardContent,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  Separator,
} from '@tumaet/prompt-ui-components'
import { Award, BookOpen, Gauge } from 'lucide-react'
import { LevelBadge } from '../../../components/LevelBadge'
import type { MatchingStudent, Workspace } from '../../../interfaces/matching'

const SKILL_PREFIX = 'skill:'

interface StudentDetailDialogProps {
  student: MatchingStudent | null
  workspace: Workspace
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function StudentDetailDialog({
  student,
  workspace,
  open,
  onOpenChange,
}: StudentDetailDialogProps) {
  if (!student) return null

  const { config } = workspace
  const teamNameById = new Map(workspace.teams.map((t) => [t.id, t.name]))
  const attributeLabelByKey = new Map(workspace.attributes.map((a) => [a.key, a.label]))
  const preferences = [...student.preferences].sort((a, b) => a.rank - b.rank)
  const skills = Object.entries(student.attributes)
    .filter(([key, values]) => key.startsWith(SKILL_PREFIX) && values.length > 0)
    .map(([key, values]) => ({
      key,
      label: attributeLabelByKey.get(key) ?? key.slice(SKILL_PREFIX.length),
      level: Number(values[0]),
    }))
    .sort((a, b) => a.label.localeCompare(b.label))
  const asksPreferences = config.surveyEnabled && config.preferenceMode !== 'none'
  const asksSkills = config.surveyEnabled && config.skillsEnabled

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className='flex flex-col sm:max-w-[650px] max-h-[90vh]'>
        <DialogHeader className='pb-2 pr-8'>
          <DialogTitle className='text-xl flex flex-wrap items-center gap-2'>
            <span className='font-semibold'>
              {student.firstName} {student.lastName}
            </span>
            <Badge variant='outline'>{student.email}</Badge>
          </DialogTitle>
          <DialogDescription>
            {student.surveySubmitted ? 'Survey submitted' : 'Survey not submitted'}
          </DialogDescription>
        </DialogHeader>

        <Separator className='mt-2' />

        <div className='flex-1 pr-1 overflow-y-auto space-y-6 mt-4'>
          {config.levelSource !== 'none' && (
            <div className='flex items-center gap-2'>
              <Gauge className='h-5 w-5 text-primary' />
              <h3 className='text-lg font-medium'>Level</h3>
              <LevelBadge level={student.level} showUnknown />
            </div>
          )}

          {asksSkills && (
            <div>
              <div className='flex items-center gap-2 mb-3'>
                <Award className='h-5 w-5 text-primary' />
                <h3 className='text-lg font-medium'>Skills</h3>
              </div>
              {skills.length > 0 ? (
                <div className='space-y-2'>
                  {skills.map((skill) => (
                    <Card key={skill.key}>
                      <CardContent className='p-3 flex items-center justify-between gap-2'>
                        <span className='font-medium'>{skill.label}</span>
                        <LevelBadge level={skill.level} showUnknown />
                      </CardContent>
                    </Card>
                  ))}
                </div>
              ) : (
                <p className='text-sm text-muted-foreground italic'>No skills provided</p>
              )}
            </div>
          )}

          {asksPreferences && (
            <div>
              <div className='flex items-center gap-2 mb-3'>
                <BookOpen className='h-5 w-5 text-primary' />
                <h3 className='text-lg font-medium'>Project Preferences</h3>
              </div>
              {preferences.length > 0 ? (
                <div className='space-y-2'>
                  {preferences.map((preference) => (
                    <Card key={preference.teamId}>
                      <CardContent className='p-3 flex items-center gap-2'>
                        <div className='bg-muted w-7 h-7 rounded-full flex items-center justify-center font-medium text-sm'>
                          {preference.rank}
                        </div>
                        <span className='font-medium'>
                          {teamNameById.get(preference.teamId) ?? 'A deleted project'}
                        </span>
                      </CardContent>
                    </Card>
                  ))}
                </div>
              ) : (
                <p className='text-sm text-muted-foreground italic'>
                  No project preferences submitted
                </p>
              )}
            </div>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
