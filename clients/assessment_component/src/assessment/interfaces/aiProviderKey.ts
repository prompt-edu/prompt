// The Logos key itself never comes back from the server, only whether one is set and its last
// four characters.
export interface AIProviderKeyStatus {
  configured: boolean
  keySuffix?: string
  setBy?: string
  setAt?: string
}

export interface SetAIProviderKeyRequest {
  key: string
}
