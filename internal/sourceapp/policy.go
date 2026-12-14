package sourceapp

import (
	"sort"
	"sync"
)

// Policy is the in-memory view of persisted source-application permissions.
// Clipboard capture and shortcut handling read it without touching SQLite;
// the app replaces its contents after every database change.
type Policy struct {
	mu          sync.RWMutex
	permissions map[string]Permission
}

// NewPolicy returns an empty policy, where every application is allowed.
func NewPolicy() *Policy {
	return &Policy{permissions: map[string]Permission{}}
}

// Replace swaps the whole policy, typically after loading the database.
func (p *Policy) Replace(permissions []Permission) {
	if p == nil {
		return
	}
	next := make(map[string]Permission, len(permissions))
	for _, permission := range permissions {
		permission.Mode &^= permission.Mode.DisabledRules()
		if permission.AppID == "" || !IsMode(permission.Mode) {
			continue
		}
		next[permission.AppID] = permission
	}
	p.mu.Lock()
	p.permissions = next
	p.mu.Unlock()
}

// Apply records one changed permission without a full reload.
func (p *Policy) Apply(permission Permission) {
	permission.Mode &^= permission.Mode.DisabledRules()
	if p == nil || permission.AppID == "" || !IsMode(permission.Mode) {
		return
	}
	p.mu.Lock()
	p.permissions[permission.AppID] = permission
	p.mu.Unlock()
}

// Permissions returns a stable copy of every configured application.
func (p *Policy) Permissions() []Permission {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	out := make([]Permission, 0, len(p.permissions))
	for _, permission := range p.permissions {
		out = append(out, permission)
	}
	p.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].AppID < out[j].AppID })
	return out
}

// PermissionFor returns the stored permission for id, when one exists.
func (p *Policy) PermissionFor(id string) (Permission, bool) {
	if p == nil || id == "" {
		return Permission{}, false
	}
	p.mu.RLock()
	permission, ok := p.permissions[id]
	p.mu.RUnlock()
	return permission, ok
}

// ModeFor returns the stored mode for id, or ModeAllowed when the
// application has no permission record.
func (p *Policy) ModeFor(id string) Mode {
	permission, ok := p.PermissionFor(id)
	if !ok {
		return ModeAllowed
	}
	return permission.Mode
}

// BlocksCapture reports whether copies from id must stay out of history.
func (p *Policy) BlocksCapture(id string) bool {
	return p.ModeFor(id).Has(ModeBlockCapture)
}

// BlocksWake reports whether the global shortcut is ignored while id is
// frontmost.
func (p *Policy) BlocksWake(id string) bool {
	return p.ModeFor(id).Has(ModeBlockWake)
}

// CopyPlain reports whether copies from id are stored as plain text.
func (p *Policy) CopyPlain(id string) bool {
	return p.ModeFor(id).Has(ModeCopyPlain)
}

// PastePlain reports whether pasting into id must drop rich text.
func (p *Policy) PastePlain(id string) bool {
	return p.ModeFor(id).Has(ModePastePlain)
}
