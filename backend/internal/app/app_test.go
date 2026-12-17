package app_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/HeadTDev/fitchallenge/internal/adapter/postgres"
	"github.com/HeadTDev/fitchallenge/internal/app"
	"github.com/HeadTDev/fitchallenge/internal/domain/models"
	"github.com/HeadTDev/fitchallenge/internal/domain/repositories"
	handler "github.com/HeadTDev/fitchallenge/internal/handler/http"
	"github.com/HeadTDev/fitchallenge/internal/pkg/jwt"
	"github.com/HeadTDev/fitchallenge/internal/testutil/apitest"
	"github.com/HeadTDev/fitchallenge/internal/testutil/pgtest"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRouter(enableDevAuth bool, users repositories.UserRepository) (*gin.Engine, *jwt.JWTManager) {
	jwtManager := jwt.NewJWTManager(strings.Repeat("k", 32), time.Minute, time.Hour)
	r := apitest.NewEngine()
	app.RegisterRoutes(r, enableDevAuth,
		handler.NewHealthHandler(nil, nil),
		handler.NewAuthHandler(jwtManager, users),
		nil, nil, jwtManager)
	return r, jwtManager
}

// SEC-01: without the explicit flag the unauthenticated token endpoint must not exist.
func TestRegisterDev_NotRoutedWithoutFlag(t *testing.T) {
	r, _ := newRouter(false, nil)

	w := apitest.Do(t, r, apitest.Request{Method: http.MethodPost, Path: "/auth/register-dev"})

	assert.Equal(t, http.StatusNotFound, w.Code)
}

// SEC-01: dev users are participants, never admins.
func TestRegisterDev_IssuesParticipantToken(t *testing.T) {
	users := postgres.NewUserRepo(pgtest.NewPool(t))
	r, jwtManager := newRouter(true, users)

	w := apitest.Do(t, r, apitest.Request{Method: http.MethodPost, Path: "/auth/register-dev"})

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var data struct {
		UserID      string `json:"user_id"`
		AccessToken string `json:"access_token"`
	}
	apitest.Decode(t, w, &data)

	claims, err := jwtManager.ValidateToken(data.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, string(models.RoleParticipant), claims.Role)

	stored, err := users.GetByID(context.Background(), uuid.MustParse(data.UserID))
	require.NoError(t, err)
	assert.Equal(t, models.RoleParticipant, stored.Role)
}
