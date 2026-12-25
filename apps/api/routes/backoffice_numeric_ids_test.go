package routes

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	company_models "pengi-med-saas/features/companies/models"
)

// GORM runs a non-numeric string ID as raw SQL, so no backoffice route may let
// one through to its handler. Walks the registered routes, so a new route with
// a path parameter is covered too.
func TestBackofficeRoutes_RejectNonNumericIDs(t *testing.T) {
	router, db := backofficeRouter(t)
	createBackofficeAdmin(t, db)
	token, _ := backofficeLogin(t, router)
	company := company_models.Company{TradeName: "Clínica Norte", PlanCode: "pro"}
	if err := db.Create(&company).Error; err != nil {
		t.Fatal(err)
	}

	checked := 0
	for _, route := range router.Routes() {
		if !strings.HasPrefix(route.Path, "/backoffice/") || !strings.Contains(route.Path, "/:") {
			continue
		}
		segments := strings.Split(route.Path, "/")
		for bad := range segments {
			if !strings.HasPrefix(segments[bad], ":") {
				continue
			}
			path := make([]string, len(segments))
			for i, s := range segments {
				switch {
				case i == bad:
					path[i] = url.PathEscape("1 OR 1=1")
				case strings.HasPrefix(s, ":"):
					path[i] = "1"
				default:
					path[i] = s
				}
			}
			target := strings.Join(path, "/")
			if w := call(router, route.Method, target, token); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "E-INT-002") {
				t.Errorf("%s %s = %d %s, want 400 E-INT-002", route.Method, target, w.Code, w.Body.String())
			}
			checked++
		}
	}
	if checked < 30 {
		t.Fatalf("checked %d path parameters, the router was not built as expected", checked)
	}

	var left int64
	if err := db.Model(&company_models.Company{}).Count(&left).Error; err != nil || left != 1 {
		t.Fatalf("companies left = %d (%v), want 1", left, err)
	}
	if w := call(router, http.MethodDelete, "/backoffice/plans/999", token); w.Code != http.StatusNotFound {
		t.Fatalf("a numeric ID = %d, want it to reach the handler (404)", w.Code)
	}
}
