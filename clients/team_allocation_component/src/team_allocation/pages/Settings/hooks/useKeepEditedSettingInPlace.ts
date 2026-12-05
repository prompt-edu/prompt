import { type RefObject, useEffect } from 'react'

const documentTop = (element: Element) => element.getBoundingClientRect().top + window.scrollY

// The missing settings box at the top changes after a save, above the setting that was changed. The
// browser's scroll anchoring does not catch that in the management console, so this scrolls by the
// shift and keeps the setting the lecturer last touched where it was on screen.
export const useKeepEditedSettingInPlace = (boxRef: RefObject<HTMLElement | null>) => {
  useEffect(() => {
    const box = boxRef.current
    if (!box) return
    let edited: Element | null = null
    let editedTop = 0
    // Pointer and focus both, as a click does not focus a button in every browser
    const remember = (event: Event) => {
      if (!(event.target instanceof Element)) return
      edited = event.target
      editedTop = documentTop(edited)
    }
    const observer = new ResizeObserver(() => {
      if (!edited?.isConnected) return
      const top = documentTop(edited)
      if (top !== editedTop) window.scrollBy(0, top - editedTop)
      editedTop = documentTop(edited)
    })
    observer.observe(box)
    document.addEventListener('pointerdown', remember, true)
    document.addEventListener('focusin', remember)
    return () => {
      observer.disconnect()
      document.removeEventListener('pointerdown', remember, true)
      document.removeEventListener('focusin', remember)
    }
  }, [boxRef])
}
