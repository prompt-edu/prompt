import {
  getPermissionString,
  Role,
  useAuthStore,
  useCourseStore,
} from '@tumaet/prompt-shared-state'
import { useParams } from 'react-router-dom'
import { CalendarDays, GraduationCap, Clock, Calendar, Archive, File } from 'lucide-react'
import { CourseTypeDetails } from '@tumaet/prompt-shared-state'
import { EditCourseDropdown } from './components/EditCourseDropdown'
import { CourseAvatar } from '../layout/Sidebar/CourseSwitchSidebar/components/CourseAvatar'
import { EmptyPage } from '../shared/components/EmptyPage'

const StatusBadge = ({ icon: Icon, label }: { icon: React.ElementType; label: string }) => (
  <span className='inline-flex items-center gap-1 text-xs font-medium text-muted-foreground'>
    <Icon className='h-3.5 w-3.5' />
    {label}
  </span>
)
const DetailRow = ({
  icon: Icon,
  label,
  value,
}: {
  icon: React.ElementType
  label: string
  value: React.ReactNode
}) => (
  <div className='flex items-start gap-3'>
    <Icon className='h-4 w-4 text-muted-foreground' />
    <div>
      <p className='text-sm text-muted-foreground'>{label}</p>
      <p className='text-sm'>{value}</p>
    </div>
  </div>
)

export const CourseOverview = (): JSX.Element => {
  const { courses } = useCourseStore()
  const { courseId } = useParams<{ courseId: string }>()
  console.log('courseId', courseId)
  const course = courses.find((c) => c.id === courseId)
  const { permissions } = useAuthStore()

  const formatDate = (dateString: string): string => {
    const [year, month, date] = dateString.split('-')
    return `${date}.${month}.${year}`
  }

  const canEdit =
    permissions.includes(
      getPermissionString(Role.COURSE_LECTURER, course?.name, course?.semesterTag),
    ) || permissions.includes(Role.PROMPT_ADMIN)

  const bgColor = course?.studentReadableData?.['bg-color'] || 'bg-gray-50'

  const description = 'Development and Operations'
  const descriptionLong =
    'The DevOps course introduces students to modern software delivery practices that combine development and operations into a unified, automated workflow. Students learn key concepts such as continuous integration, coninuous deployment, infrastructure as code, monitoring and cloud-native tooling. Through hand-on exercises and real-world pipelines, the course emphasizes reliability, automation, and rapid, high-quality delivery of software.'

  if (!course) {
    return (
      <div className='flex items-center justify-center h-screen'>
        <EmptyPage message='No course with the given ID exists. Please double check or select a new one from the sidebar.' />
      </div>
    )
  }

  return (
    <div key={courseId} className='container mx-auto px-4 pb-8 pt-4'>
      <div className='flex justify-between items-start'>
        <div>
          <CourseAvatar
            bgColor={bgColor}
            iconName={course.studentReadableData?.['icon'] || 'graduation-cap'}
          />

          <div className='flex gap-2 my-2'>
            {course.archived && <StatusBadge icon={Archive} label='Archived course' />}
            {course.template && <StatusBadge icon={File} label='Template course' />}
          </div>

          <h1 className='text-3xl font-bold text-black'>{course.name}</h1>
          {canEdit && <EditCourseDropdown />}
        </div>
      </div>
      <section className='flex flex-col gap-2 mt-4'>
        <p className='text-sm'>{description}</p>
        <p className='text-sm'>{descriptionLong}</p>
      </section>
      <section className='grid md:grid-cols-2 gap-8 px-2 mt-10'>
        <div className='space-y-6'>
          <DetailRow icon={CalendarDays} label='Semester' value={course.semesterTag} />
          <DetailRow
            icon={Calendar}
            label='Duration'
            value={
              course.startDate && course.endDate
                ? `${formatDate(course.startDate.toString())} – ${formatDate(course.endDate.toString())}`
                : 'N/A'
            }
          />
        </div>

        <div className='space-y-6'>
          <DetailRow
            icon={GraduationCap}
            label='Course type'
            value={CourseTypeDetails[course.courseType].name}
          />
          <DetailRow icon={Clock} label='ECTS' value={course.ects} />
        </div>
      </section>
    </div>
  )
}
