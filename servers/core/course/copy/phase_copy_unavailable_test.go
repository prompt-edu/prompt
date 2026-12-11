package copy

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPhaseCopyUnavailable(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusBadRequest, http.StatusForbidden} {
		assert.True(t, phaseCopyUnavailable(status), status)
	}
	// A failed copy, or a token that expired during it, still fails the course copy
	for _, status := range []int{http.StatusOK, http.StatusUnauthorized, http.StatusInternalServerError, http.StatusBadGateway} {
		assert.False(t, phaseCopyUnavailable(status), status)
	}
}
