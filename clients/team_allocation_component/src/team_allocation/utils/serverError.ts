import { isAxiosError } from 'axios'

// The service answers errors as { error: string }, and conflicts the client handles add a code
interface ErrorBody {
  error?: string
  code?: string
}

export const serverErrorMessage = (error: unknown, fallback = 'Something went wrong.'): string =>
  (isAxiosError<ErrorBody>(error) && error.response?.data?.error) || fallback

export const isNotFound = (error: unknown): boolean =>
  isAxiosError(error) && error.response?.status === 404

export const isConflict = (error: unknown, code: string): boolean =>
  isAxiosError<ErrorBody>(error) &&
  error.response?.status === 409 &&
  error.response.data?.code === code
