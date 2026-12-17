// Runs saves one after another and skips values that a newer one replaced while a save was
// running, so a slow request never overwrites a newer value. A failed save does not stop later ones.
export const createSaveQueue = <T>(
  save: (value: T) => Promise<void>,
  onError: (error: unknown) => void,
) => {
  let pending: { value: T } | undefined
  let running = false

  const run = async () => {
    running = true
    while (pending) {
      const { value } = pending
      pending = undefined
      try {
        await save(value)
      } catch (error) {
        onError(error)
      }
    }
    running = false
  }

  return (value: T): void => {
    pending = { value }
    if (!running) void run()
  }
}
