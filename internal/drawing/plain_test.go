package drawing

import (
	"strings"
	"testing"
)

func TestInPlain(t *testing.T) {
	for _, x := range [][3]string{
		{"DELETE", "/api/customers/{id}", "Delete a customer"},
		{"PATCH", "/order_items/:id", "Change an order item"},
		{"POST", "/v1/categories", "Create a category"},
		{"GET", "/orders", "Read orders"},
		{"GET", "/users/{id}/orders", "Read the orders of a user"},
		{"GET", "/userAddresses/{id}", "Read a user address"},
		{"POST", "/orders/{id}/cancel", "Send something to /orders/{id}/cancel"},
		{"POST", "/orders/{id}", "Send something to /orders/{id}"},
		{"GET", "/status", "Read /status"},
		{"GET", "/", "Read /"},
		{"DELETE", "/api/order/{orderId}", "Delete an order"},
		{"ACTION", "deleteTeamMember", "Delete a team member"},
		{"QUERY", "publishedPosts", "Read published posts"},
		{"MUTATION", "removeUser", "Delete a user"},
		{"MUTATION", "posts.remove", "Delete a post"},
		{"QUERY", "movies.list", "Read movies"},
		{"MUTATION", "movies.insert", "Create a movie"},
		{"ACTION", "app/admin/actions.getUsers", "Read users"},
		{"ACTION", "inviteFriend", "Invite friend"},
		{"POST", "/api/trpc/post.delete", "Delete a post"},
		{"POST", "/article/{slug}?/deleteComment", "Delete a comment"},
		{"GET", "/api/trpc/shop.order.byId", "Read an order"},
		{"POST", "/api/trpc/auth.renew", "Renew, of auth"},
		{"GET", "/order", "Read /order"},
		{"ANY", "/links", "Use /links"},
	} {
		if got := inPlain(newRequest(x[0], x[1])); got != x[2] {
			t.Errorf("%s %s: %q, want %q", x[0], x[1], got, x[2])
		}
	}
	for text, want := range map[string]bool{"POST /login": true, "GET /verify-email/{id}": true, "GET /unsubscribe/{signed_token}": true, "POST /links/:token/open": true, "POST /me/two-factor-challenge": true, "POST /register/confirm/resend": true, "PUT /users/{id}/password": false, "DELETE /token": false, "GET /orders": false, "POST /tokens": false, "GET /": false} {
		method, address, _ := strings.Cut(text, " ")
		q := newRequest(method, address)
		if isUsual(q) != want {
			t.Errorf("%s: usual %v", text, !want)
		}
	}
}
