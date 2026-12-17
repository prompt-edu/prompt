// Matches all * _component files
declare module '*.css'

declare const __PROMPT_REMOTES__: import('./managementConsole/pages/SystemStatusPage/interfaces/clientInfo').ClientRemote[]
declare const __PROMPT_AI_REMOTE_ENTRY__: string

declare module '*_component/routes' {
  import { RouteObject } from 'react-router-dom'

  const routes: RouteObject[]
  export default routes
}

declare module '*_component/sidebar' {
  import { SidebarMenuItemProps } from '@tumaet/prompt-shared-state'

  const sidebar: SidebarMenuItemProps
  export default sidebar
  // Optional: remotes whose sidebar depends on phase data (e.g. a configured label).
  export const useSidebarElement: ((coursePhaseID: string) => SidebarMenuItemProps) | undefined
}

declare module '*_component/provide' {
  import React from 'react'

  export const StudentDetail: React.ComponentType<any>
}

// Remote code that core type-checks imports core's own components, so it sees the real exports
declare module 'core/provide' {
  export * from '@core/provide'
}
