import { usePhaseServerStatus } from '@managementConsole/shared/hooks/usePhaseServerStatus'
import { useCourseStore } from '@tumaet/prompt-shared-state'
import { Alert, AlertDescription, AlertTitle } from '@tumaet/prompt-ui-components'
import { AlertCircle } from 'lucide-react'
import { Suspense } from 'react'
import { useParams } from 'react-router-dom'
import { ApplicationRoutes } from './ExternalRoutes/ApplicationRoutes'
import { AssessmentRoutes } from './ExternalRoutes/AssessmentRoutes'
import { CertificateRoutes } from './ExternalRoutes/CertificateRoutes'
import { DevOpsChallengeRoutes } from './ExternalRoutes/DevOpsChallengeRoutes'
import { ExampleRoutes } from './ExternalRoutes/ExampleRoutes'
import { InfrastructureSetupRoutes } from './ExternalRoutes/InfrastructureSetupRoutes'
import { InterviewRoutes } from './ExternalRoutes/InterviewRoutes'
import { IntroCourseDeveloperRoutes } from './ExternalRoutes/IntroCourseDeveloperRoutes'
import { MatchingRoutes } from './ExternalRoutes/MatchingRoutes'
import { PresentationRoutes } from './ExternalRoutes/PresentationRoutes'
import { SelfTeamAllocationRoutes } from './ExternalRoutes/SelfTeamAllocationRoutes'
import { TeamAllocationRoutes } from './ExternalRoutes/TeamAllocationRoutes'

const PhaseRouter: { [key: string]: React.FC } = {
  example_component: ExampleRoutes,
  Application: ApplicationRoutes,
  Interview: InterviewRoutes,
  Matching: MatchingRoutes,
  'Intro Course Developer': IntroCourseDeveloperRoutes,
  Assessment: AssessmentRoutes,
  'DevOps Challenge': DevOpsChallengeRoutes,
  'Team Allocation': TeamAllocationRoutes,
  'Self Team Allocation': SelfTeamAllocationRoutes,
  Certificate: CertificateRoutes,
  Presentation: PresentationRoutes,
  'Infrastructure Setup': InfrastructureSetupRoutes,
}

export const PhaseRouterMapping = () => {
  const phaseId = useParams<{ phaseId: string }>().phaseId
  const courseId = useParams<{ courseId: string }>().courseId
  const { courses } = useCourseStore()

  const selectedPhase = courses
    .find((c) => c.id === courseId)
    ?.coursePhases.find((p) => p.id === phaseId)
  const serverStatus = usePhaseServerStatus(selectedPhase?.coursePhaseType ?? '')

  if (!selectedPhase) {
    return <div>Phase not found</div>
  }

  const PhaseComponent = PhaseRouter[selectedPhase.coursePhaseType]

  if (!PhaseComponent) {
    return <div>Phase Module not found</div>
  }

  // Degraded counts as down, as in the sidebar: the phase's requests would fail one by one.
  if (serverStatus === 'Offline' || serverStatus === 'OnlineUnhealthy') {
    return (
      <Alert variant='destructive'>
        <AlertCircle className='h-4 w-4' />
        <AlertTitle>Service unavailable</AlertTitle>
        <AlertDescription>
          The {selectedPhase.name} service is currently unavailable. Please try again later or
          contact support if the problem persists.
        </AlertDescription>
      </Alert>
    )
  }

  return (
    <Suspense fallback={<div>Loading...</div>}>
      <PhaseComponent />
    </Suspense>
  )
}
