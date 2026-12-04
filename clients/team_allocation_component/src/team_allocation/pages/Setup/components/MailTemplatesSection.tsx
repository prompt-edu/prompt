import {
  AvailableMailPlaceholders,
  availablePlaceholders,
  EmailTemplateEditor,
} from '@tumaet/prompt-ui-components'
import { Mail } from 'lucide-react'
import { useState } from 'react'
import type { MailTemplate, MatchingConfigInput } from '../../../interfaces/matching'
import { createMailContentMapper } from '../../../utils/mailContent'
import { type ConfigChange, SetupSection } from './SetupLayout'

const MATCHING_PLACEHOLDERS = [
  { placeholder: '{{phaseName}}', description: 'The name of this phase' },
  { placeholder: '{{coursePhaseLink}}', description: 'The link to this phase in PROMPT' },
  { placeholder: '{{teamName}}', description: 'The team of the student, empty on the waitlist' },
  {
    placeholder: '{{placement}}',
    description:
      'One sentence on the placement, for example "You are in team Aurora." or "You are on the waitlist, position 3 of 12."',
  },
]

const WAITLIST_PLACEHOLDERS = [
  {
    placeholder: '{{waitlistPosition}}',
    description: 'The waitlist position of the student, empty when positions are hidden',
  },
  { placeholder: '{{waitlistTotal}}', description: 'The number of students on the waitlist' },
]

type MailKey = 'publishMail' | 'changeMail'

interface MailTemplatesSectionProps {
  config: MatchingConfigInput
  onChange: ConfigChange
}

export const MailTemplatesSection = ({ config, onChange }: MailTemplatesSectionProps) => {
  const placeholders = [
    ...MATCHING_PLACEHOLDERS,
    ...(config.waitlistAllowed ? WAITLIST_PLACEHOLDERS : []),
  ]
  const placeholderNames = [...availablePlaceholders, ...placeholders].map((p) => p.placeholder)

  // Mounted again on revert, so the mappers always start from the saved templates
  const [contentMappers] = useState(() => ({
    publishMail: createMailContentMapper(config.publishMail.content),
    changeMail: createMailContentMapper(config.changeMail.content),
  }))

  // The editor reports changes as input events named after the field
  const handleChange = (key: MailKey) => (e: React.ChangeEvent<HTMLInputElement>) => {
    const field: keyof MailTemplate = e.target.name === `${key}.subject` ? 'subject' : 'content'
    const value = field === 'content' ? contentMappers[key](e.target.value) : e.target.value
    onChange((current) => ({ [key]: { ...current[key], [field]: value } }))
  }

  return (
    <SetupSection
      icon={<Mail className='h-5 w-5 text-primary' />}
      title='Mail Templates'
      description='Publishing the matching mails the students. The first publish uses the publish template for every placed or waitlisted student, later publishes send the change template only to students whose placement changed.'
    >
      <AvailableMailPlaceholders customAdditionalPlaceholders={placeholders} />
      <EmailTemplateEditor
        subject={config.publishMail.subject}
        content={config.publishMail.content}
        onInputChange={handleChange('publishMail')}
        label='Publish'
        subjectHTMLLabel='publishMail.subject'
        contentHTMLLabel='publishMail.content'
        placeholders={placeholderNames}
      />
      <EmailTemplateEditor
        subject={config.changeMail.subject}
        content={config.changeMail.content}
        onInputChange={handleChange('changeMail')}
        label='Change'
        subjectHTMLLabel='changeMail.subject'
        contentHTMLLabel='changeMail.content'
        placeholders={placeholderNames}
      />
    </SetupSection>
  )
}
