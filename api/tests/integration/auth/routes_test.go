package auth_test

import (
	"net/http"
	"testing"
)

func TestProtectedRoutes(t *testing.T) {
	s := newTestServer(t)
	_, orgID, _ := s.company(t, "Test Workshop")
	anonymous := s.newClient(t)

	t.Run("no session gives 401", func(t *testing.T) {
		for _, path := range []string{"/me", "/products", "/users", "/route-that-does-not-exist"} {
			status, body := anonymous.request("GET", path, nil)
			expect(t, status, http.StatusUnauthorized, body)
		}
	})

	t.Run("X-Org-ID does nothing with dev mode off", func(t *testing.T) {
		status, body := anonymous.request("GET", "/products", nil, "X-Org-ID", orgID)
		expect(t, status, http.StatusUnauthorized, body)
	})

	t.Run("a made-up cookie gives 401", func(t *testing.T) {
		req, _ := http.NewRequest("GET", s.srv.URL+"/me", nil)
		req.AddCookie(&http.Cookie{Name: "trazo_session", Value: "made-up-token"})
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		expect(t, res.StatusCode, http.StatusUnauthorized, nil)
	})

	t.Run("logout is public", func(t *testing.T) {
		status, body := anonymous.request("POST", "/auth/logout", nil)
		expect(t, status, http.StatusNoContent, body)
	})
}
