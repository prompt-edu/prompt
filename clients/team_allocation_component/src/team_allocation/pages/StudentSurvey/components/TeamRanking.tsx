import { DragDropContext, Draggable, Droppable, type DropResult } from '@hello-pangea/dnd'
import {
  Badge,
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@tumaet/prompt-ui-components'
import { ClipboardList, GripVertical } from 'lucide-react'
import { useState } from 'react'
import type { SurveyTeam } from '../../../interfaces/surveyForm'

// shortcut: guesses from the text whether two lines cut it off, measure the element if it misfires
const isLong = (text: string) => text.length > 140 || text.split('\n').length > 2

interface TeamRankingProps {
  teamRanking: string[]
  teams: SurveyTeam[]
  // Only the first teams of the order count, the rest are not ranked
  rankedCount: number
  setTeamRanking: (teamRanking: string[]) => void
  disabled: boolean
}

export const TeamRanking = ({
  teamRanking,
  teams,
  rankedCount,
  setTeamRanking,
  disabled,
}: TeamRankingProps) => {
  const ranksEveryTeam = rankedCount >= teams.length
  const [expanded, setExpanded] = useState<Set<string>>(new Set())
  const toggle = (teamID: string) =>
    setExpanded((current) => {
      const next = new Set(current)
      if (!next.delete(teamID)) next.add(teamID)
      return next
    })

  const handleDragEnd = (result: DropResult) => {
    if (!result.destination) return
    const newOrder = Array.from(teamRanking)
    const [removed] = newOrder.splice(result.source.index, 1)
    newOrder.splice(result.destination.index, 0, removed)
    setTeamRanking(newOrder)
  }

  return (
    <Card>
      <CardHeader className='bg-muted/50'>
        <div className='flex items-center justify-between'>
          <div>
            <CardTitle className='flex items-center gap-2'>
              <ClipboardList className='h-5 w-5 text-primary' />
              Team Preferences
            </CardTitle>
            <CardDescription>
              {ranksEveryTeam
                ? 'Rank the teams by your preference (1st is most preferred). Drag and drop to reorder.'
                : `Drag your ${rankedCount} favorite teams to the top, the 1st is most preferred. Only these ${rankedCount} count.`}{' '}
              With the keyboard, focus a team, press space, move it with the arrow keys and press
              space again.
            </CardDescription>
          </div>
        </div>
      </CardHeader>
      <CardContent className='pt-6'>
        <DragDropContext onDragEnd={handleDragEnd}>
          <Droppable droppableId='teamRanking' isDropDisabled={disabled}>
            {(provided) => (
              <div className='space-y-4' {...provided.droppableProps} ref={provided.innerRef}>
                {teamRanking.map((teamID, index) => {
                  const team = teams.find((t) => t.id === teamID)
                  if (!team) return null
                  return (
                    <Draggable key={team.id} draggableId={team.id} index={index}>
                      {(prov, snapshot) => (
                        <div
                          ref={prov.innerRef}
                          {...prov.draggableProps}
                          {...prov.dragHandleProps}
                          className={`flex items-center justify-between p-3 border rounded-lg bg-card transition-colors ${
                            snapshot.isDragging ? 'bg-accent/10' : 'hover:bg-accent/5'
                          } ${index >= rankedCount ? 'text-muted-foreground border-dashed' : ''}`}
                        >
                          <div className='flex min-w-0 items-start gap-3'>
                            <Badge
                              variant='outline'
                              className='w-8 h-8 rounded-full flex items-center justify-center p-0'
                            >
                              {index < rankedCount ? index + 1 : '-'}
                            </Badge>
                            <div className='ml-2 min-w-0 space-y-1'>
                              <span className='font-medium'>{team.name}</span>
                              {team.description && (
                                <>
                                  <p
                                    className={`whitespace-pre-line text-sm text-muted-foreground ${
                                      expanded.has(team.id) ? '' : 'line-clamp-2'
                                    }`}
                                  >
                                    {team.description}
                                  </p>
                                  {isLong(team.description) && (
                                    <button
                                      type='button'
                                      className='text-sm text-primary hover:underline'
                                      aria-expanded={expanded.has(team.id)}
                                      onClick={() => toggle(team.id)}
                                    >
                                      {expanded.has(team.id) ? 'Show less' : 'Show more'}
                                    </button>
                                  )}
                                </>
                              )}
                            </div>
                          </div>
                          <GripVertical
                            className='h-5 w-5 shrink-0 text-muted-foreground cursor-grab'
                            aria-label='Drag handle'
                          />
                        </div>
                      )}
                    </Draggable>
                  )
                })}
                {provided.placeholder}
              </div>
            )}
          </Droppable>
        </DragDropContext>
      </CardContent>
    </Card>
  )
}
