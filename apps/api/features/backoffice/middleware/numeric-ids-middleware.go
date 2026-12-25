package backoffice_middleware

import (
	"net/http"
	"strconv"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"

	"github.com/gin-gonic/gin"
)

// NumericIDs answers 400 when a path parameter is not a number. Every
// backoffice path parameter is a row ID, and the handlers pass it as a string
// to GORM's First/Delete, which run a non-numeric string as raw SQL. It goes
// after the auth middleware so a rejected change still reaches the audit log
// with its admin.
func NumericIDs(c *gin.Context) {
	for _, p := range c.Params {
		if _, err := strconv.ParseUint(p.Value, 10, 63); err != nil {
			envelope.Abort(c, envelope.ErrorResponse(http.StatusBadRequest, "error.invalid_request", core_errors.ErrInvalidRequest))
			return
		}
	}
	c.Next()
}
