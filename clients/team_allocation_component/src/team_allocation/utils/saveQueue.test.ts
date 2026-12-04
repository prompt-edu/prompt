import { describe, expect, it } from 'vitest'
import { createSaveQueue } from './saveQueue'

const deferred = () => {
  let resolve: () => void = () => {}
  let reject: (error: Error) => void = () => {}
  const promise = new Promise<void>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

const flush = () => new Promise((resolve) => setTimeout(resolve, 0))

describe('createSaveQueue', () => {
  it('saves only the newest value that arrived while a save was running', async () => {
    const saved: number[] = []
    const gates = [deferred(), deferred()]
    const push = createSaveQueue<number>(
      async (value) => {
        saved.push(value)
        await gates[saved.length - 1].promise
      },
      () => {},
    )

    push(1)
    push(2)
    push(3)
    expect(saved).toEqual([1])

    gates[0].resolve()
    await flush()
    expect(saved).toEqual([1, 3])

    gates[1].resolve()
    await flush()
    expect(saved).toEqual([1, 3])
  })

  it('reports a failed save and keeps saving later values', async () => {
    const saved: number[] = []
    const errors: unknown[] = []
    const push = createSaveQueue<number>(
      async (value) => {
        saved.push(value)
        if (value === 1) throw new Error('offline')
      },
      (error) => errors.push(error),
    )

    push(1)
    await flush()
    push(2)
    await flush()

    expect(saved).toEqual([1, 2])
    expect(errors).toHaveLength(1)
  })
})
