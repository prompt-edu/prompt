import { isAxiosError } from 'axios'

// The service answers errors as { error: string }
export const serverErrorMessage = (error: unknown, fallback: string): string =>
  (isAxiosError<{ error?: string }>(error) && error.response?.data?.error) || fallback
