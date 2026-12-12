package services

import (
	"regexp"
	"strings"

	"github.com/JorgeIba/Hurion/app/customerr/dataerr"
	"github.com/JorgeIba/Hurion/app/customerr/serviceerr"
	"github.com/JorgeIba/Hurion/app/data"
	"github.com/JorgeIba/Hurion/app/services/service_model"
)

// githubLoginPattern allows alphanumerics and hyphens with no leading hyphen; old
// accounts can have trailing or double hyphens. Length is checked separately.
var githubLoginPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

// GitHubIdentityService links Discord users to GitHub logins for reviewer pings.
type GitHubIdentityService struct {
	Authorizer Authorizer
	Datastore  data.DataStore
}

// Link links login to userID, replacing the user's old login. Users may link
// themselves; admins may link anyone and take over a login linked to another user.
func (s *GitHubIdentityService) Link(actor service_model.Actor, userID, login string) error {
	if err := validateAuthorizationInputs(s.Authorizer, actor); err != nil {
		return err
	}
	// GitHub logins are case-insensitive; storing them lowercase keeps lookups simple.
	login = strings.ToLower(strings.TrimSpace(login))
	if len(login) > 39 || !githubLoginPattern.MatchString(login) {
		return serviceerr.NewValidationError("A GitHub login has 1-39 letters, digits or hyphens, and cannot start with a hyphen.", nil)
	}

	if userID != actor.ID {
		if err := requirePermission(s.Authorizer.CanManageGitHubIdentities(actor)); err != nil {
			return err
		}
		return wrapLinkErr(s.Datastore.LinkGitHubIdentity(login, userID, true))
	}
	// The role lookup runs only when the login is taken; the write rechecks ownership.
	err := s.Datastore.LinkGitHubIdentity(login, userID, false)
	if !dataerr.IsRowConflict(err) {
		return wrapLinkErr(err)
	}
	admin, err := s.Authorizer.CanManageGitHubIdentities(actor)
	if err != nil {
		return serviceerr.NewInternalError("could not verify permissions", err)
	}
	if !admin {
		return serviceerr.NewConflictError("That GitHub login is already linked to another user. Ask an admin to fix it.", nil)
	}
	return wrapLinkErr(s.Datastore.LinkGitHubIdentity(login, userID, true))
}

func wrapLinkErr(err error) error {
	if err != nil {
		return serviceerr.MakeGeneralError(err)
	}
	return nil
}

// Unlink removes userID's link and reports whether one existed. Only admins may unlink other users.
func (s *GitHubIdentityService) Unlink(actor service_model.Actor, userID string) (bool, error) {
	if err := validateAuthorizationInputs(s.Authorizer, actor); err != nil {
		return false, err
	}
	if userID != actor.ID {
		if err := requirePermission(s.Authorizer.CanManageGitHubIdentities(actor)); err != nil {
			return false, err
		}
	}
	removed, err := s.Datastore.UnlinkGitHubIdentity(userID)
	if err != nil {
		return false, serviceerr.MakeGeneralError(err)
	}
	return removed, nil
}

// Login returns userID's linked GitHub login, or "" when there is none.
func (s *GitHubIdentityService) Login(userID string) (string, error) {
	identities, err := s.Datastore.GetGitHubIdentities()
	if err != nil {
		return "", serviceerr.MakeGeneralError(err)
	}
	for login, id := range identities {
		if id == userID {
			return login, nil
		}
	}
	return "", nil
}
