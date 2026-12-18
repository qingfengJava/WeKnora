package service

import (
	"context"
	"errors"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
)

// usernameLoginRepo adds username lookup on top of the auth stub so the
// login identifier branch can be exercised without a database.
type usernameLoginRepo struct {
	*stubUserRepoForAuth
	byUsername map[string]*types.User
}

func (r *usernameLoginRepo) GetUserByUsername(_ context.Context, username string) (*types.User, error) {
	if u, ok := r.byUsername[username]; ok {
		return u, nil
	}
	return nil, errors.New("user not found")
}

// Login must accept the workspace username as well as the email, keep the
// generic failure message for unknown identifiers, and tolerate surrounding
// whitespace on the username branch.
func TestLoginAcceptsUsernameOrEmail(t *testing.T) {
	// Tenantless identity keeps the partial DI graph valid: Login only
	// dereferences tenantService when a non-zero tenant was resolved.
	user := persistedTestUser(t, 0, "qingfeng@example.com", "Secure9!")
	user.Username = "qingfeng"
	repo := &usernameLoginRepo{
		stubUserRepoForAuth: &stubUserRepoForAuth{
			users: map[string]*types.User{"user-1": user},
		},
		byUsername: map[string]*types.User{"qingfeng": user},
	}
	svc := &userService{userRepo: repo, tokenRepo: &stubAuthTokenRepo{}}

	for _, identifier := range []string{"qingfeng@example.com", "qingfeng", " qingfeng "} {
		resp, err := svc.Login(context.Background(), &types.LoginRequest{
			Email:    identifier,
			Password: "Secure9!",
		})
		require.NoError(t, err)
		require.True(t, resp.Success, "identifier %q rejected: %s", identifier, resp.Message)
	}

	resp, err := svc.Login(context.Background(), &types.LoginRequest{
		Email:    "nobody",
		Password: "Secure9!",
	})
	require.NoError(t, err)
	require.False(t, resp.Success)
	require.Equal(t, "Invalid email or password", resp.Message)
}