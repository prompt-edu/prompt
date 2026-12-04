import { type RefObject, useEffect } from 'react'

// The missing settings banner changes after a save, above the setting that was changed. The browser's
// scroll anchoring does not catch that in the management console, so this scrolls by the shift and
// keeps the content below the banner where the lecturer is looking.
export const useKeepContentInPlace = (bannerRef: RefObject<HTMLElement | null>) => {
  useEffect(() => {
    const banner = bannerRef.current
    if (!banner) return
    const contentTop = () =>
      (banner.nextElementSibling?.getBoundingClientRect().top ?? 0) + window.scrollY
    let lastTop = contentTop()
    const observer = new ResizeObserver(() => {
      const top = contentTop()
      // At the very top the lecturer reads the page from the start, so the content may move
      if (window.scrollY > 0 && top !== lastTop) window.scrollBy(0, top - lastTop)
      lastTop = contentTop()
    })
    observer.observe(banner)
    return () => observer.disconnect()
  }, [bannerRef])
}
