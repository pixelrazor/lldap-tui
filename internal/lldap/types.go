// Package lldap provides a minimal HTTP/GraphQL client for LLDAP
// matching https://github.com/lldap/lldap/blob/main/schema.graphql.
package lldap

import (
	"fmt"
	"strings"
)

// AuthTokens holds the JWT and refresh token returned by [Client.Login].
type AuthTokens struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refreshToken"`
}

// Supported LLDAP attribute types matching upstream AttributeType enum.
const (
	AttributeTypeString    = "STRING"
	AttributeTypeInteger   = "INTEGER"
	AttributeTypeDateTime  = "DATE_TIME"
	AttributeTypeJPEGPhoto = "JPEG_PHOTO"
)

// AttributeSchema describes a single user or group attribute definition in LLDAP.
type AttributeSchema struct {
	Name          string `json:"name"`
	AttributeType string `json:"attributeType"`
	IsList        bool   `json:"isList"`
	IsVisible     bool   `json:"isVisible"`
	IsEditable    bool   `json:"isEditable"`
	IsHardcoded   bool   `json:"isHardcoded"`
	IsReadonly    bool   `json:"isReadonly"`
}

// AddAttributeInput defines parameters for [Client.AddUserAttribute] and
// [Client.AddGroupAttribute].
type AddAttributeInput struct {
	Name          string `json:"name"`
	AttributeType string `json:"attributeType"`
	IsList        bool   `json:"isList"`
	IsVisible     bool   `json:"isVisible"`
	IsEditable    bool   `json:"isEditable"`
}

// AttributeValue represents an attribute value attached to a [User] or [Group].
type AttributeValue struct {
	Name   string           `json:"name"`
	Value  []string         `json:"value"`
	Schema *AttributeSchema `json:"schema,omitempty"`
}

// ObjectClassInfo describes an LDAP object class registered on LLDAP.
type ObjectClassInfo struct {
	ObjectClass string `json:"objectClass"`
	IsHardcoded bool   `json:"isHardcoded"`
}

// AttributeList holds [AttributeSchema] definitions and LDAP object classes.
type AttributeList struct {
	Attributes             []AttributeSchema `json:"attributes"`
	ExtraLdapObjectClasses []string          `json:"extraLdapObjectClasses"`
	LdapObjectClasses      []ObjectClassInfo `json:"ldapObjectClasses"`
}

// Schema represents the full LLDAP user and group [AttributeList] schema.
type Schema struct {
	UserSchema  AttributeList `json:"userSchema"`
	GroupSchema AttributeList `json:"groupSchema"`
}

// User represents an LLDAP user record.
type User struct {
	ID           string           `json:"id"`
	Email        string           `json:"email"`
	DisplayName  string           `json:"displayName"`
	FirstName    string           `json:"firstName"`
	LastName     string           `json:"lastName"`
	Avatar       string           `json:"avatar,omitempty"`
	CreationDate string           `json:"creationDate"`
	UUID         string           `json:"uuid"`
	Attributes   []AttributeValue `json:"attributes,omitempty"`
	Groups       []Group          `json:"groups,omitempty"`
}

// Group represents an LLDAP group record.
type Group struct {
	ID           int              `json:"id"`
	DisplayName  string           `json:"displayName"`
	CreationDate string           `json:"creationDate"`
	UUID         string           `json:"uuid"`
	Attributes   []AttributeValue `json:"attributes,omitempty"`
	Users        []User           `json:"users,omitempty"`
}

// AttributeValueInput is used when creating or updating [User] or [Group] attributes.
type AttributeValueInput struct {
	Name  string   `json:"name"`
	Value []string `json:"value"`
}

// CreateUserInput represents the GraphQL CreateUserInput type accepted by [Client.CreateUser].
type CreateUserInput struct {
	ID          string                `json:"id"`
	Email       string                `json:"email,omitempty"`
	DisplayName string                `json:"displayName,omitempty"`
	FirstName   string                `json:"firstName,omitempty"`
	LastName    string                `json:"lastName,omitempty"`
	Avatar      string                `json:"avatar,omitempty"`
	Attributes  []AttributeValueInput `json:"attributes,omitempty"`
}

// UpdateUserInput represents the GraphQL UpdateUserInput type accepted by [Client.UpdateUser].
type UpdateUserInput struct {
	ID               string                `json:"id"`
	Email            *string               `json:"email,omitempty"`
	DisplayName      *string               `json:"displayName,omitempty"`
	FirstName        *string               `json:"firstName,omitempty"`
	LastName         *string               `json:"lastName,omitempty"`
	Avatar           *string               `json:"avatar,omitempty"`
	RemoveAttributes []string              `json:"removeAttributes,omitempty"`
	InsertAttributes []AttributeValueInput `json:"insertAttributes,omitempty"`
}

// CreateGroupInput represents the GraphQL CreateGroupInput type accepted by
// [Client.CreateGroupWithDetails].
type CreateGroupInput struct {
	DisplayName string                `json:"displayName"`
	Attributes  []AttributeValueInput `json:"attributes,omitempty"`
}

// UpdateGroupInput represents the GraphQL UpdateGroupInput type accepted by
// [Client.UpdateGroup].
type UpdateGroupInput struct {
	ID               int                   `json:"id"`
	DisplayName      *string               `json:"displayName,omitempty"`
	RemoveAttributes []string              `json:"removeAttributes,omitempty"`
	InsertAttributes []AttributeValueInput `json:"insertAttributes,omitempty"`
}

// IsProtectedGroup reports whether name identifies a built-in LLDAP system group
// (prefixed with "lldap_") that should not be renamed or deleted.
func IsProtectedGroup(name string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(name)), "lldap_")
}

// IsCoreUserAttribute reports whether name is one of the core [User] struct
// fields rendered directly in user detail views.
func IsCoreUserAttribute(name string) bool {
	switch name {
	case "user_id", "mail", "display_name", "first_name", "last_name", "creation_date", "uuid":
		return true
	default:
		return false
	}
}

// IsManagedUserAttribute reports whether name is a built-in [User] attribute
// managed outside custom attribute forms (core fields plus timestamps and avatar).
func IsManagedUserAttribute(name string) bool {
	if IsCoreUserAttribute(name) {
		return true
	}
	switch name {
	case "modified_date", "password_modified_date", "avatar":
		return true
	default:
		return false
	}
}

// IsCoreGroupAttribute reports whether name is one of the core [Group] struct
// fields managed outside custom attribute forms.
func IsCoreGroupAttribute(name string) bool {
	switch name {
	case "group_id", "display_name", "creation_date", "uuid":
		return true
	default:
		return false
	}
}

// ValidateAttributeName checks that name matches upstream LLDAP rules:
// non-empty and containing only ASCII letters (a-z, A-Z), digits (0-9), and dash (-).
func ValidateAttributeName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return fmt.Errorf("name is required")
	}
	for _, r := range trimmed {
		isLetter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		isDigit := r >= '0' && r <= '9'
		if !isLetter && !isDigit && r != '-' {
			return fmt.Errorf("invalid character %q: allowed characters are a-z, A-Z, 0-9, and -", r)
		}
	}
	return nil
}

// GraphQLError represents a single error entry returned in a GraphQL response.
type GraphQLError struct {
	Message string `json:"message"`
}

// GraphQLErrors wraps one or more [GraphQLError] values as a Go error.
type GraphQLErrors []GraphQLError

func (e GraphQLErrors) Error() string {
	if len(e) == 0 {
		return "graphql error"
	}
	msgs := make([]string, len(e))
	for i, item := range e {
		msgs[i] = item.Message
	}
	return fmt.Sprintf("graphql error: %s", strings.Join(msgs, "; "))
}
