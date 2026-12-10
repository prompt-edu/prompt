import { useCourseStore } from '@tumaet/prompt-shared-state'
import { ManagementPageHeader } from '@tumaet/prompt-ui-components'
import { useParams } from 'react-router-dom'
import { MailingConfigPage } from '../mailingConfig/MailingConfigPage'
import CourseDangerZone from './components/CourseDangerZone'
import { CourseGeneralSettings } from './components/CourseGeneralSettings'
import { CourseOrgSettings } from './components/CourseOrgSettings'

export const CourseSettingsPage = () => {
  const { courseId } = useParams<{ courseId: string }>()
  const { courses } = useCourseStore()
  const course = courses.find((c) => c.id === courseId)

  return (
    <div className='space-y-6'>
      <ManagementPageHeader>Settings</ManagementPageHeader>

      <CourseGeneralSettings />
      {course && <CourseOrgSettings key={course.id} course={course} />}
      <MailingConfigPage />
      <CourseDangerZone />
    </div>
  )
}
