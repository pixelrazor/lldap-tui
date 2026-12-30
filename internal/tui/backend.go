package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/pixelrazor/lldap-tui/internal/lldap"
)

// DirectorySnapshot holds a point-in-time directory dataset returned by [DirectoryBackend.Fetch].
type DirectorySnapshot struct {
	Users  []lldap.User
	Groups []lldap.Group
	Schema *lldap.Schema
}

// DirectoryBackend abstracts all LLDAP directory reads and mutations behind a
// single interface implemented by [LiveBackend] and [DemoBackend].
type DirectoryBackend interface {
	IsDemo() bool
	Fetch(ctx context.Context, selfService bool, selfID string) (DirectorySnapshot, error)

	CreateUser(ctx context.Context, input lldap.CreateUserInput) error
	UpdateUser(ctx context.Context, input lldap.UpdateUserInput) error
	DeleteUser(ctx context.Context, userID string) error

	CreateGroup(ctx context.Context, displayName string) error
	UpdateGroup(ctx context.Context, input lldap.UpdateGroupInput) error
	DeleteGroup(ctx context.Context, groupID int) error

	AddUserToGroup(ctx context.Context, userID string, groupID int) error
	RemoveUserFromGroup(ctx context.Context, userID string, groupID int) error

	SetPassword(ctx context.Context, userID, newPassword string) error
	ChangeOwnPassword(ctx context.Context, userID, oldPassword, newPassword string) error

	AddAttribute(ctx context.Context, scope string, input lldap.AddAttributeInput) error
	DeleteAttribute(ctx context.Context, scope, name string) error
	AddObjectClass(ctx context.Context, scope, name string) error
	DeleteObjectClass(ctx context.Context, scope, name string) error
}

// LiveBackend executes [DirectoryBackend] operations against an [*lldap.Client].
type LiveBackend struct {
	client *lldap.Client
}

// NewLiveBackend returns a [LiveBackend] backed by client.
func NewLiveBackend(client *lldap.Client) *LiveBackend {
	return &LiveBackend{client: client}
}

// IsDemo reports false for [LiveBackend].
func (b *LiveBackend) IsDemo() bool { return false }

// Fetch implements [DirectoryBackend].
func (b *LiveBackend) Fetch(ctx context.Context, selfService bool, selfID string) (DirectorySnapshot, error) {
	if b == nil || b.client == nil {
		return DirectorySnapshot{}, errors.New("not signed in")
	}
	if selfService {
		if selfID == "" {
			return DirectorySnapshot{}, errors.New("unable to determine signed-in user")
		}
		u, err := b.client.GetUser(ctx, selfID)
		if err != nil {
			return DirectorySnapshot{}, err
		}
		// Non-fatal: older servers or restricted proxies may omit schema for regular users.
		s, _ := b.client.GetSchema(ctx)
		var userList []lldap.User
		if u != nil {
			userList = []lldap.User{*u}
		}
		return DirectorySnapshot{
			Users:  userList,
			Groups: selfServiceGroups(u),
			Schema: s,
		}, nil
	}
	u, err := b.client.ListUsers(ctx)
	if err != nil {
		return DirectorySnapshot{}, err
	}
	g, err := b.client.ListGroups(ctx)
	if err != nil {
		return DirectorySnapshot{}, err
	}
	s, err := b.client.GetSchema(ctx)
	if err != nil {
		return DirectorySnapshot{}, err
	}
	return DirectorySnapshot{Users: u, Groups: g, Schema: s}, nil
}

// CreateUser implements [DirectoryBackend].
func (b *LiveBackend) CreateUser(ctx context.Context, input lldap.CreateUserInput) error {
	_, err := b.client.CreateUser(ctx, input)
	return err
}

// UpdateUser implements [DirectoryBackend].
func (b *LiveBackend) UpdateUser(ctx context.Context, input lldap.UpdateUserInput) error {
	return b.client.UpdateUser(ctx, input)
}

// DeleteUser implements [DirectoryBackend].
func (b *LiveBackend) DeleteUser(ctx context.Context, userID string) error {
	return b.client.DeleteUser(ctx, userID)
}

// CreateGroup implements [DirectoryBackend].
func (b *LiveBackend) CreateGroup(ctx context.Context, displayName string) error {
	_, err := b.client.CreateGroup(ctx, displayName)
	return err
}

// UpdateGroup implements [DirectoryBackend].
func (b *LiveBackend) UpdateGroup(ctx context.Context, input lldap.UpdateGroupInput) error {
	return b.client.UpdateGroup(ctx, input)
}

// DeleteGroup implements [DirectoryBackend].
func (b *LiveBackend) DeleteGroup(ctx context.Context, groupID int) error {
	return b.client.DeleteGroup(ctx, groupID)
}

// AddUserToGroup implements [DirectoryBackend].
func (b *LiveBackend) AddUserToGroup(ctx context.Context, userID string, groupID int) error {
	return b.client.AddUserToGroup(ctx, userID, groupID)
}

// RemoveUserFromGroup implements [DirectoryBackend].
func (b *LiveBackend) RemoveUserFromGroup(ctx context.Context, userID string, groupID int) error {
	return b.client.RemoveUserFromGroup(ctx, userID, groupID)
}

// SetPassword implements [DirectoryBackend].
func (b *LiveBackend) SetPassword(ctx context.Context, userID, newPassword string) error {
	return b.client.SetPassword(ctx, userID, newPassword)
}

// ChangeOwnPassword implements [DirectoryBackend].
func (b *LiveBackend) ChangeOwnPassword(ctx context.Context, userID, oldPassword, newPassword string) error {
	return b.client.ChangeOwnPassword(ctx, userID, oldPassword, newPassword)
}

// AddAttribute implements [DirectoryBackend].
func (b *LiveBackend) AddAttribute(ctx context.Context, scope string, input lldap.AddAttributeInput) error {
	if scope == "group" {
		return b.client.AddGroupAttribute(ctx, input)
	}
	return b.client.AddUserAttribute(ctx, input)
}

// DeleteAttribute implements [DirectoryBackend].
func (b *LiveBackend) DeleteAttribute(ctx context.Context, scope, name string) error {
	if scope == "group" {
		return b.client.DeleteGroupAttribute(ctx, name)
	}
	return b.client.DeleteUserAttribute(ctx, name)
}

// AddObjectClass implements [DirectoryBackend].
func (b *LiveBackend) AddObjectClass(ctx context.Context, scope, name string) error {
	if scope == "group" {
		return b.client.AddGroupObjectClass(ctx, name)
	}
	return b.client.AddUserObjectClass(ctx, name)
}

// DeleteObjectClass implements [DirectoryBackend].
func (b *LiveBackend) DeleteObjectClass(ctx context.Context, scope, name string) error {
	if scope == "group" {
		return b.client.DeleteGroupObjectClass(ctx, name)
	}
	return b.client.DeleteUserObjectClass(ctx, name)
}

// DemoBackend is a thread-safe in-memory [DirectoryBackend] seeded from [demoData].
type DemoBackend struct {
	mu     sync.RWMutex
	users  []lldap.User
	groups []lldap.Group
	schema *lldap.Schema
}

// NewDemoBackend creates a [DemoBackend] populated with sample directory records.
func NewDemoBackend() *DemoBackend {
	u, g, s := demoData()
	return &DemoBackend{users: u, groups: g, schema: s}
}

// IsDemo reports true for [DemoBackend].
func (b *DemoBackend) IsDemo() bool { return true }

func cloneAttrs(in []lldap.AttributeValue) []lldap.AttributeValue {
	if len(in) == 0 {
		return nil
	}
	out := make([]lldap.AttributeValue, len(in))
	for i, a := range in {
		out[i] = lldap.AttributeValue{
			Name:   a.Name,
			Value:  slices.Clone(a.Value),
			Schema: a.Schema,
		}
	}
	return out
}

func cloneSnapshot(users []lldap.User, groups []lldap.Group, schema *lldap.Schema) DirectorySnapshot {
	outUsers := make([]lldap.User, len(users))
	for i, u := range users {
		u.Attributes = cloneAttrs(u.Attributes)
		u.Groups = slices.Clone(u.Groups)
		outUsers[i] = u
	}
	outGroups := make([]lldap.Group, len(groups))
	for i, g := range groups {
		g.Attributes = cloneAttrs(g.Attributes)
		g.Users = slices.Clone(g.Users)
		outGroups[i] = g
	}
	var outSchema *lldap.Schema
	if schema != nil {
		s := lldap.Schema{
			UserSchema: lldap.AttributeList{
				Attributes:             slices.Clone(schema.UserSchema.Attributes),
				ExtraLdapObjectClasses: slices.Clone(schema.UserSchema.ExtraLdapObjectClasses),
				LdapObjectClasses:      slices.Clone(schema.UserSchema.LdapObjectClasses),
			},
			GroupSchema: lldap.AttributeList{
				Attributes:             slices.Clone(schema.GroupSchema.Attributes),
				ExtraLdapObjectClasses: slices.Clone(schema.GroupSchema.ExtraLdapObjectClasses),
				LdapObjectClasses:      slices.Clone(schema.GroupSchema.LdapObjectClasses),
			},
		}
		outSchema = &s
	}
	return DirectorySnapshot{Users: outUsers, Groups: outGroups, Schema: outSchema}
}

// Fetch implements [DirectoryBackend].
func (b *DemoBackend) Fetch(_ context.Context, _ bool, _ string) (DirectorySnapshot, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return cloneSnapshot(b.users, b.groups, b.schema), nil
}

// CreateUser implements [DirectoryBackend].
func (b *DemoBackend) CreateUser(_ context.Context, input lldap.CreateUserInput) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if slices.ContainsFunc(b.users, func(u lldap.User) bool { return u.ID == input.ID }) {
		return fmt.Errorf("user already exists: %s", input.ID)
	}
	b.users = append(b.users, lldap.User{
		ID:           input.ID,
		Email:        input.Email,
		DisplayName:  input.DisplayName,
		FirstName:    input.FirstName,
		LastName:     input.LastName,
		Avatar:       input.Avatar,
		CreationDate: time.Now().UTC().Format(time.RFC3339),
	})
	return nil
}

// UpdateUser implements [DirectoryBackend].
func (b *DemoBackend) UpdateUser(_ context.Context, input lldap.UpdateUserInput) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	idx := slices.IndexFunc(b.users, func(u lldap.User) bool { return u.ID == input.ID })
	if idx < 0 {
		return fmt.Errorf("user not found: %s", input.ID)
	}
	u := &b.users[idx]
	if input.Email != nil {
		u.Email = *input.Email
	}
	if input.DisplayName != nil {
		u.DisplayName = *input.DisplayName
	}
	if input.FirstName != nil {
		u.FirstName = *input.FirstName
	}
	if input.LastName != nil {
		u.LastName = *input.LastName
	}
	if len(input.InsertAttributes) > 0 || len(input.RemoveAttributes) > 0 {
		u.Attributes = applyDemoAttributes(u.Attributes, input.InsertAttributes, input.RemoveAttributes)
	}
	if input.Avatar != nil {
		u.Avatar = *input.Avatar
	} else if slices.Contains(input.RemoveAttributes, "avatar") {
		u.Avatar = ""
	}
	return nil
}

// DeleteUser implements [DirectoryBackend].
func (b *DemoBackend) DeleteUser(_ context.Context, userID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.users = slices.DeleteFunc(b.users, func(u lldap.User) bool { return u.ID == userID })
	for gi := range b.groups {
		b.groups[gi].Users = slices.DeleteFunc(b.groups[gi].Users, func(u lldap.User) bool { return u.ID == userID })
	}
	return nil
}

// CreateGroup implements [DirectoryBackend].
func (b *DemoBackend) CreateGroup(_ context.Context, displayName string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	nextID := 1
	for _, g := range b.groups {
		if g.ID >= nextID {
			nextID = g.ID + 1
		}
	}
	b.groups = append(b.groups, lldap.Group{
		ID:           nextID,
		DisplayName:  displayName,
		CreationDate: time.Now().UTC().Format(time.RFC3339),
	})
	return nil
}

// UpdateGroup implements [DirectoryBackend].
func (b *DemoBackend) UpdateGroup(_ context.Context, input lldap.UpdateGroupInput) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	idx := slices.IndexFunc(b.groups, func(g lldap.Group) bool { return g.ID == input.ID })
	if idx < 0 {
		return fmt.Errorf("group not found: %d", input.ID)
	}
	if input.DisplayName != nil {
		name := *input.DisplayName
		b.groups[idx].DisplayName = name
		for ui := range b.users {
			for gi := range b.users[ui].Groups {
				if b.users[ui].Groups[gi].ID == input.ID {
					b.users[ui].Groups[gi].DisplayName = name
				}
			}
		}
	}
	if len(input.InsertAttributes) > 0 || len(input.RemoveAttributes) > 0 {
		b.groups[idx].Attributes = applyDemoAttributes(b.groups[idx].Attributes, input.InsertAttributes, input.RemoveAttributes)
	}
	return nil
}

// DeleteGroup implements [DirectoryBackend].
func (b *DemoBackend) DeleteGroup(_ context.Context, groupID int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.groups = slices.DeleteFunc(b.groups, func(g lldap.Group) bool { return g.ID == groupID })
	for ui := range b.users {
		b.users[ui].Groups = slices.DeleteFunc(b.users[ui].Groups, func(g lldap.Group) bool { return g.ID == groupID })
	}
	return nil
}

// AddUserToGroup implements [DirectoryBackend].
func (b *DemoBackend) AddUserToGroup(_ context.Context, userID string, groupID int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	uIdx := slices.IndexFunc(b.users, func(u lldap.User) bool { return u.ID == userID })
	gIdx := slices.IndexFunc(b.groups, func(g lldap.Group) bool { return g.ID == groupID })
	if uIdx < 0 || gIdx < 0 {
		return nil
	}
	if !slices.ContainsFunc(b.users[uIdx].Groups, func(g lldap.Group) bool { return g.ID == groupID }) {
		b.users[uIdx].Groups = append(b.users[uIdx].Groups, lldap.Group{
			ID:          b.groups[gIdx].ID,
			DisplayName: b.groups[gIdx].DisplayName,
		})
	}
	if !slices.ContainsFunc(b.groups[gIdx].Users, func(u lldap.User) bool { return u.ID == userID }) {
		b.groups[gIdx].Users = append(b.groups[gIdx].Users, lldap.User{
			ID:          b.users[uIdx].ID,
			DisplayName: b.users[uIdx].DisplayName,
			Email:       b.users[uIdx].Email,
		})
	}
	return nil
}

// RemoveUserFromGroup implements [DirectoryBackend].
func (b *DemoBackend) RemoveUserFromGroup(_ context.Context, userID string, groupID int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if uIdx := slices.IndexFunc(b.users, func(u lldap.User) bool { return u.ID == userID }); uIdx >= 0 {
		b.users[uIdx].Groups = slices.DeleteFunc(b.users[uIdx].Groups, func(g lldap.Group) bool { return g.ID == groupID })
	}
	if gIdx := slices.IndexFunc(b.groups, func(g lldap.Group) bool { return g.ID == groupID }); gIdx >= 0 {
		b.groups[gIdx].Users = slices.DeleteFunc(b.groups[gIdx].Users, func(u lldap.User) bool { return u.ID == userID })
	}
	return nil
}

// SetPassword implements [DirectoryBackend].
func (b *DemoBackend) SetPassword(context.Context, string, string) error { return nil }

// ChangeOwnPassword implements [DirectoryBackend].
func (b *DemoBackend) ChangeOwnPassword(context.Context, string, string, string) error { return nil }

func (b *DemoBackend) schemaListLocked(scope string) *lldap.AttributeList {
	if b.schema == nil {
		b.schema = &lldap.Schema{}
	}
	if scope == "group" {
		return &b.schema.GroupSchema
	}
	return &b.schema.UserSchema
}

// AddAttribute implements [DirectoryBackend].
func (b *DemoBackend) AddAttribute(_ context.Context, scope string, input lldap.AddAttributeInput) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := b.schemaListLocked(scope)
	if slices.ContainsFunc(list.Attributes, func(a lldap.AttributeSchema) bool { return a.Name == input.Name }) {
		return fmt.Errorf("attribute %s.%s already exists", scope, input.Name)
	}
	list.Attributes = append(list.Attributes, lldap.AttributeSchema{
		Name:          input.Name,
		AttributeType: input.AttributeType,
		IsList:        input.IsList,
		IsVisible:     input.IsVisible,
		IsEditable:    input.IsEditable,
	})
	return nil
}

// DeleteAttribute implements [DirectoryBackend].
func (b *DemoBackend) DeleteAttribute(_ context.Context, scope, name string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := b.schemaListLocked(scope)
	list.Attributes = slices.DeleteFunc(list.Attributes, func(a lldap.AttributeSchema) bool { return a.Name == name })
	return nil
}

// AddObjectClass implements [DirectoryBackend].
func (b *DemoBackend) AddObjectClass(_ context.Context, scope, name string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := b.schemaListLocked(scope)
	if slices.Contains(list.ExtraLdapObjectClasses, name) ||
		slices.ContainsFunc(list.LdapObjectClasses, func(oc lldap.ObjectClassInfo) bool { return oc.ObjectClass == name }) {
		return fmt.Errorf("object class %q already exists on %s schema", name, scope)
	}
	list.ExtraLdapObjectClasses = append(list.ExtraLdapObjectClasses, name)
	list.LdapObjectClasses = append(list.LdapObjectClasses, lldap.ObjectClassInfo{
		ObjectClass: name,
		IsHardcoded: false,
	})
	return nil
}

// DeleteObjectClass implements [DirectoryBackend].
func (b *DemoBackend) DeleteObjectClass(_ context.Context, scope, name string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := b.schemaListLocked(scope)
	list.ExtraLdapObjectClasses = slices.DeleteFunc(list.ExtraLdapObjectClasses, func(c string) bool { return c == name })
	list.LdapObjectClasses = slices.DeleteFunc(list.LdapObjectClasses, func(oc lldap.ObjectClassInfo) bool { return oc.ObjectClass == name })
	return nil
}
