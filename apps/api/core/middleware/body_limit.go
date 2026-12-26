package core_middleware

import (
	"net/http"

	"pengi-med-saas/core/envelope"
	core_errors "pengi-med-saas/core/errors"

	"github.com/gin-gonic/gin"
)

// MaxRequestBody is the largest request body of any route not listed in
// uploadLimits.
const MaxRequestBody = 2 << 20

// uploadLimits are the routes that take larger bodies. Each is a little above
// the size its handler accepts, so the handler answers with its own message.
var uploadLimits = map[string]int64{
	"POST /api/v1/clinical/patients/:id/attachments": 17 << 20, // 15 MB file
	"POST /api/v1/clinical/exam-orders/:id/results":  17 << 20, // 15 MB file
	"POST /api/v1/clinical/imports/inspect":          7 << 20,  // 5 MB file
	"POST /api/v1/clinical/imports/preview":          7 << 20,
	"POST /api/v1/clinical/imports":                  7 << 20,
	"PUT /api/v1/tenants/logo":                       10 << 20, // a phone photo
	"POST /api/v1/webhooks/whatsapp":                 5 << 20,  // Meta's history chunks
}

// LimitRequestBody rejects a request whose declared body is over its route's
// limit with 413, before any other work, and stops reading one that doesn't
// declare its size (chunked) once it passes it. Register it after CORS and
// i18n, so the browser can read the answer, and before the routes.
func LimitRequestBody() gin.HandlerFunc {
	return func(c *gin.Context) {
		limit, ok := uploadLimits[c.Request.Method+" "+c.FullPath()]
		if !ok {
			limit = MaxRequestBody
		}
		if c.Request.ContentLength > limit {
			// Don't keep the connection to drain a body nobody will read.
			c.Header("Connection", "close")
			envelope.Abort(c, envelope.ErrorResponse(http.StatusRequestEntityTooLarge, "error.request_too_large", core_errors.ErrRequestTooLarge))
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

// UploadRoutes lists the "METHOD /path" keys of uploadLimits, for the test that
// checks they still exist.
func UploadRoutes() []string {
	routes := make([]string, 0, len(uploadLimits))
	for route := range uploadLimits {
		routes = append(routes, route)
	}
	return routes
}
