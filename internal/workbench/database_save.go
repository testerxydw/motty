package workbench

import (
	"fmt"
	"slices"
	"strings"

	"motty/internal/vault"
)

type databaseSaveCoordinator struct {
	state            *State
	draft            databaseProfileDraft
	previous         databaseProfile
	previousIndex    int
	previousSelected string
	secretChanges    []vault.Change
	before           savedState
	appended         bool
}

func (state *State) newDatabaseSaveCoordinator(draft databaseProfileDraft) *databaseSaveCoordinator {
	coordinator := &databaseSaveCoordinator{
		state:            state,
		draft:            draft,
		previousIndex:    -1,
		previousSelected: state.database.library.selected,
	}
	index := slices.IndexFunc(state.database.profiles, func(entry databaseProfile) bool {
		return entry.ID == draft.Profile.ID
	})
	if index >= 0 {
		coordinator.previousIndex = index
		coordinator.previous = state.database.profiles[index]
	}
	return coordinator
}

func (c *databaseSaveCoordinator) prepare() string {
	m := c.state.messages.Database
	profile := c.draft.Profile
	switch {
	case profile.Name == "":
		return m.ErrorName
	case c.nameTaken(profile):
		return m.ErrorNameTaken
	case c.previousIndex < 0 && len(c.state.database.profiles) >= maxDatabaseProfiles:
		return m.ErrorTooMany
	case profile.JumpHostID != "" && c.state.databaseHostChoice(profile.JumpHostID) != profile.JumpHostID:
		return m.ErrorHostUnavailable
	}
	c.before = c.state.snapshot()
	name := databaseSecretName(profile.ID)
	vaultFile := c.state.secrets.vault
	switch {
	case profile.CredentialID != "":
		if c.previous.CredentialID == "" && vaultFile != nil {
			if _, found, err := vaultFile.Get(name); err == nil && found {
				c.secretChanges = append(c.secretChanges, vault.Change{Name: name, Delete: true})
			}
		}
	case c.draft.RemovePassword:
		if vaultFile == nil {
			return fmt.Sprintf(m.ErrorVaultFmt, c.state.messages.VaultUnavailable)
		}
		c.secretChanges = append(c.secretChanges, vault.Change{Name: name, Delete: true})
	case c.draft.PasswordTouched && c.draft.Password != "":
		if vaultFile == nil {
			return fmt.Sprintf(m.ErrorVaultFmt, c.state.messages.VaultUnavailable)
		}
		c.secretChanges = append(c.secretChanges, vault.Change{Name: name, Value: c.draft.Password})
	}
	return ""
}

// nameTaken reports whether a different bookmark already owns the name. The
// bookmark being edited is skipped by index and by identity, so both the new
// and the edit path judge the name against the other bookmarks only.
func (c *databaseSaveCoordinator) nameTaken(profile databaseProfile) bool {
	for index, entry := range c.state.database.profiles {
		if index == c.previousIndex || entry.ID == profile.ID {
			continue
		}
		if entry.Kind == profile.Kind && strings.EqualFold(entry.Name, profile.Name) {
			return true
		}
	}
	return false
}

func (c *databaseSaveCoordinator) commit() error {
	state := c.state
	if c.previousIndex >= 0 {
		state.database.profiles[c.previousIndex] = c.draft.Profile
	} else {
		state.database.profiles = append(state.database.profiles, c.draft.Profile)
		c.appended = true
	}
	state.database.library.selected = c.draft.Profile.ID
	return state.saveWithResultWithoutRefresh()
}

func (c *databaseSaveCoordinator) rollback() {
	state := c.state
	if c.previousIndex >= 0 {
		if c.previousIndex < len(state.database.profiles) {
			state.database.profiles[c.previousIndex] = c.previous
		}
	} else if c.appended && len(state.database.profiles) > 0 &&
		state.database.profiles[len(state.database.profiles)-1].ID == c.draft.Profile.ID {
		state.database.profiles = state.database.profiles[:len(state.database.profiles)-1]
	}
	state.database.library.selected = c.previousSelected
}

func (c *databaseSaveCoordinator) run() string {
	m := c.state.messages.Database
	if problem := c.prepare(); problem != "" {
		return problem
	}
	var err error
	if len(c.secretChanges) > 0 {
		err = c.state.secrets.vault.ApplyWithCommit(c.secretChanges, c.commit)
	} else {
		err = c.commit()
	}
	if err != nil {
		c.rollback()
		return fmt.Sprintf(m.ErrorSaveFmt, c.state.vaultErrorText(err))
	}
	if changes := changedSavedFields(c.before, *c.state.lastSaved()); len(changes) > 0 {
		c.state.configurationSaved(changes, false, false)
	}
	c.state.closeDatabaseWindowsForProfile(c.draft.Profile.ID)
	if c.draft.OpenAfterSave {
		c.state.openDatabaseWindow(c.draft.Profile)
	}
	return ""
}
