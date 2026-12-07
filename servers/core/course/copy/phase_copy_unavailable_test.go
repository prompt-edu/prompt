package copy

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPhaseCopyUnavailable(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden} {
		assert.True(t, phaseCopyUnavailable(status), status)
	}
	// A failed copy of a phase that copies for this caller still fails the course copy
	for _, status := range []int{http.StatusOK, http.StatusInternalServerError, http.StatusBadGateway} {
		assert.False(t, phaseCopyUnavailable(status), status)
	}
}
