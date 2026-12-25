package routes

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gorilla/mux"

	"internal/models/token"

	"middleware/auth"
)

func setupAPI() *mux.Router {
	router := mux.NewRouter()

	// Protected route
	router.HandleFunc("/protected", func(w http.ResponseWriter, r *http.Request) {
		user, _ := r.Context().Value("user").(jwt.MapClaims)
		fmt.Fprintf(w, "Hello, %s! You have access to this protected route.", user["username"])
	}).Methods("GET").Use(auth.AuthMiddleware)

	return router
}
