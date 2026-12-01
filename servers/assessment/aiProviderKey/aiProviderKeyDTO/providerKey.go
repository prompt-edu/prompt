package aiProviderKeyDTO

import "time"

// ProviderKeyStatus describes the stored Logos key of a course phase. It never carries the key.
type ProviderKeyStatus struct {
	Configured bool       `json:"configured"`
	KeySuffix  string     `json:"keySuffix,omitempty"`
	SetBy      string     `json:"setBy,omitempty"`
	SetAt      *time.Time `json:"setAt,omitempty"`
}

type SetProviderKeyRequest struct {
	Key string `json:"key" binding:"required"`
}
