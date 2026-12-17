import { useQueryClient } from '@tanstack/react-query'
import { Star } from 'lucide-react'
import { useParams } from 'react-router-dom'
import type { Skill } from '../../../interfaces/skill'
import { teamAllocationCache } from '../../../network/cache'
import { createSkills } from '../../../network/mutations/createSkills'
import { deleteSkill } from '../../../network/mutations/deleteSkill'
import { updateSkill } from '../../../network/mutations/updateSkill'
import { EntitySettings } from './EntitySettings'

interface SkillSettingsProps {
  skills: Skill[]
}

export const SkillSettings = ({ skills }: SkillSettingsProps) => {
  const phaseId = useParams<{ phaseId: string }>().phaseId ?? ''
  const queryClient = useQueryClient()

  return (
    <EntitySettings<Skill>
      items={skills}
      createFn={(names) => createSkills(phaseId, names)}
      updateFn={(id, newName) => updateSkill(phaseId, id, newName)}
      deleteFn={(id) => deleteSkill(phaseId, id)}
      onChanged={() => teamAllocationCache.skillsChanged(queryClient, phaseId)}
      title='Skill'
      description='Students rate themselves from very bad to very good in each skill. Constraints can ask for a skill level.'
      icon={<Star className='h-4 w-4 text-primary' />}
      emptyIcon={<Star className='h-8 w-8 mx-auto mb-2 opacity-20' />}
      emptyMessage='No skills yet'
      emptySubtext='Add the first skill above.'
    />
  )
}
