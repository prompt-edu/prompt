import {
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
  '{{coursePhaseName}}',
  '{{coursePhaseLink}}',
  '{{teamName}}',
  '{{placement}}',
]

const WAITLIST_PLACEHOLDERS = ['{{waitlistPosition}}', '{{waitlistTotal}}']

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
  // The editor's placeholder menu lists these, so the card needs no list of its own
  const placeholderNames = [
    ...availablePlaceholders.map((p) => p.placeholder),
    ...MATCHING_PLACEHOLDERS,
    ...(config.waitlistAllowed ? WAITLIST_PLACEHOLDERS : []),
  ]

  return (
    <SettingsSection
      icon={<Mail className='h-5 w-5 text-primary' />}
      title='Mail Settings'
      description='Publishing the matching mails the students. The first publish sends the publish mail to every placed or waitlisted student. Later publishes send the change mail only to students whose placement changed.'
    >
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
