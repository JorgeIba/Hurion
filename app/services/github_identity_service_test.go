package services

import (
	"errors"
	"strings"
	"testing"

	"github.com/JorgeIba/Hurion/app/customerr/dataerr"
	"github.com/JorgeIba/Hurion/app/customerr/serviceerr"
	"github.com/JorgeIba/Hurion/app/data/mock_data"
	"github.com/JorgeIba/Hurion/app/services/mock_services"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

func TestGitHubIdentityServiceLink(t *testing.T) {
	t.Parallel()
	conflict := dataerr.NewRowConflictError("taken", nil)
	tests := []struct {
		name    string
		target  string
		login   string
		links   []error // results of each LinkGitHubIdentity call: first without, then with takeover
		admin   *bool   // nil: the authorizer must not be asked
		wantErr error
	}{
		{name: "a user links themselves, lowercased", target: "me", login: " Alice-B ", links: []error{nil}},
		{name: "a login linked to another user is rejected", target: "me", login: "alice", links: []error{conflict}, admin: new(false), wantErr: &serviceerr.ConflictError{}},
		{name: "an admin may take over a linked login", target: "me", login: "alice", links: []error{conflict, nil}, admin: new(true)},
		{name: "a non-admin cannot link another user", target: "other", login: "alice", admin: new(false), wantErr: &serviceerr.PermissionDeniedError{}},
		{name: "an admin links another user with takeover", target: "other", login: "alice", links: []error{nil}, admin: new(true)},
		{name: "a write failure is internal", target: "me", login: "alice", links: []error{errors.New("db down")}, wantErr: &serviceerr.InternalError{}},
		{name: "accepts old-style trailing and double hyphens", target: "me", login: "a--b-", links: []error{nil}},
		{name: "accepts 39 characters", target: "me", login: strings.Repeat("a", 39), links: []error{nil}},
		{name: "rejects an empty login", target: "me", login: "", wantErr: &serviceerr.ValidationError{}},
		{name: "rejects a leading hyphen", target: "me", login: "-alice", wantErr: &serviceerr.ValidationError{}},
		{name: "rejects other characters", target: "me", login: "a_b", wantErr: &serviceerr.ValidationError{}},
		{name: "rejects 40 characters", target: "me", login: strings.Repeat("a", 40), wantErr: &serviceerr.ValidationError{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			store := mock_data.NewMockDataStore(ctrl)
			auth := mock_services.NewMockAuthorizer(ctrl)
			if tt.admin != nil {
				auth.EXPECT().CanManageGitHubIdentities(UserActor("me")).Return(*tt.admin, nil)
			}
			wantLogin := strings.ToLower(strings.TrimSpace(tt.login))
			for i, err := range tt.links {
				takeover := i > 0 || tt.target != "me"
				store.EXPECT().LinkGitHubIdentity(wantLogin, tt.target, takeover).Return(err)
			}

			err := (&GitHubIdentityService{Authorizer: auth, Datastore: store}).Link(UserActor("me"), tt.target, tt.login)
			if tt.wantErr != nil {
				assert.IsType(t, tt.wantErr, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestGitHubIdentityServiceUnlink(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		target     string
		admin      *bool
		wantRemove bool
		wantErr    error
	}{
		{name: "a user unlinks themselves", target: "me", wantRemove: true},
		{name: "a non-admin cannot unlink another user", target: "other", admin: new(false), wantErr: &serviceerr.PermissionDeniedError{}},
		{name: "an admin unlinks another user", target: "other", admin: new(true), wantRemove: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			store := mock_data.NewMockDataStore(ctrl)
			auth := mock_services.NewMockAuthorizer(ctrl)
			if tt.admin != nil {
				auth.EXPECT().CanManageGitHubIdentities(UserActor("me")).Return(*tt.admin, nil)
			}
			if tt.wantErr == nil {
				store.EXPECT().UnlinkGitHubIdentity(tt.target).Return(true, nil)
			}

			removed, err := (&GitHubIdentityService{Authorizer: auth, Datastore: store}).Unlink(UserActor("me"), tt.target)
			if tt.wantErr != nil {
				assert.IsType(t, tt.wantErr, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.wantRemove, removed)
		})
	}
}

func TestGitHubIdentityServiceLogin(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	store := mock_data.NewMockDataStore(ctrl)
	service := &GitHubIdentityService{Datastore: store}

	store.EXPECT().GetGitHubIdentities().Return(map[string]string{"alice": "me", "bob": "other"}, nil)
	login, err := service.Login("me")
	assert.NoError(t, err)
	assert.Equal(t, "alice", login)

	store.EXPECT().GetGitHubIdentities().Return(nil, errors.New("db down"))
	_, err = service.Login("me")
	assert.IsType(t, &serviceerr.InternalError{}, err)
}
