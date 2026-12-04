import {
  AvailableMailPlaceholders,
  availablePlaceholders,
  EmailTemplateEditor,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from '@tumaet/prompt-ui-components'
import { Mail } from 'lucide-react'
import { useState } from 'react'
import type { MailTemplate, MatchingConfigInput } from '../../../interfaces/matching'
import { createMailContentMapper } from '../../../utils/mailContent'
import { type ConfigChange, SettingsSection } from './SettingsLayout'

const MATCHING_PLACEHOLDERS = [
  { placeholder: '{{coursePhaseName}}', description: 'The name of this phase' },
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

interface TemplateEditorProps {
  mailKey: MailKey
  label: string
  config: MatchingConfigInput
  onChange: ConfigChange
  placeholders: string[]
}

// A tab mounts its editor again whenever it opens, so the mapper starts from the content it shows
const TemplateEditor = ({
  mailKey,
  label,
  config,
  onChange,
  placeholders,
}: TemplateEditorProps) => {
  const [mapContent] = useState(() => createMailContentMapper(config[mailKey].content))

  // The editor reports changes as input events named after the field
  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const field: keyof MailTemplate = e.target.name === `${mailKey}.subject` ? 'subject' : 'content'
    const value = field === 'content' ? mapContent(e.target.value) : e.target.value
    onChange((current) => ({ [mailKey]: { ...current[mailKey], [field]: value } }))
  }

  return (
    <EmailTemplateEditor
      subject={config[mailKey].subject}
      content={config[mailKey].content}
      onInputChange={handleChange}
      label={label}
      subjectHTMLLabel={`${mailKey}.subject`}
      contentHTMLLabel={`${mailKey}.content`}
      placeholders={placeholders}
    />
  )
}

interface MailSettingsSectionProps {
  config: MatchingConfigInput
  onChange: ConfigChange
}

export const MailSettingsSection = ({ config, onChange }: MailSettingsSectionProps) => {
  const placeholders = [
    ...MATCHING_PLACEHOLDERS,
    ...(config.waitlistAllowed ? WAITLIST_PLACEHOLDERS : []),
  ]
  const placeholderNames = [...availablePlaceholders, ...placeholders].map((p) => p.placeholder)

  return (
    <SettingsSection
      icon={<Mail className='h-5 w-5 text-primary' />}
      title='Mail Settings'
      description='Publishing the matching mails the students. The first publish sends the publish mail to every placed or waitlisted student. Later publishes send the change mail only to students whose placement changed.'
    >
      <AvailableMailPlaceholders customAdditionalPlaceholders={placeholders} />
      <Tabs defaultValue='publish' className='w-full'>
        <TabsList className='grid w-full grid-cols-2'>
          <TabsTrigger value='publish'>1. Publish</TabsTrigger>
          <TabsTrigger value='change'>2. Change</TabsTrigger>
        </TabsList>
        <TabsContent value='publish'>
          <TemplateEditor
            mailKey='publishMail'
            label='Publish'
            config={config}
            onChange={onChange}
            placeholders={placeholderNames}
          />
        </TabsContent>
        <TabsContent value='change'>
          <TemplateEditor
            mailKey='changeMail'
            label='Change'
            config={config}
            onChange={onChange}
            placeholders={placeholderNames}
          />
        </TabsContent>
      </Tabs>
    </SettingsSection>
  )
}
