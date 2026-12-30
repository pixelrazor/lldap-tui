package lldap

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const defaultClientTimeout = 15 * time.Second

// Option configures a [Client] instance.
type Option func(*Client)

// WithHTTPClient sets a custom [http.Client] for outbound requests.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// WithToken sets the initial bearer JWT token on the [Client].
func WithToken(token string) Option {
	return func(c *Client) {
		c.token = token
	}
}

// WithRefreshToken sets the initial refresh token used by [Client.Refresh].
func WithRefreshToken(refreshToken string) Option {
	return func(c *Client) {
		c.refreshToken = refreshToken
	}
}

// WithOnTokenRefreshed registers a callback invoked whenever [Client.Refresh]
// obtains updated [AuthTokens].
func WithOnTokenRefreshed(fn func(AuthTokens)) Option {
	return func(c *Client) {
		c.onTokenRefreshed = fn
	}
}

// WithTimeout configures the default timeout on the underlying [http.Client].
func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) {
		if timeout > 0 {
			c.httpClient.Timeout = timeout
		}
	}
}

// Client communicates with an LLDAP server's auth and GraphQL endpoints.
// It implements [AuthProvider].
type Client struct {
	baseURL          string
	httpClient       *http.Client
	onTokenRefreshed func(AuthTokens)

	refreshMu    sync.Mutex
	mu           sync.RWMutex
	token        string
	refreshToken string
}

var _ AuthProvider = (*Client)(nil)

// NewClient creates a new [Client] targeting baseURL with the provided [Option]s.
// By default, HTTP redirects are disabled ([http.ErrUseLastResponse]) so
// Authorization and refresh-token headers are never forwarded across origins
// or downgraded from HTTPS to HTTP.
func NewClient(baseURL string, opts ...Option) *Client {
	c := &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		httpClient: &http.Client{
			Timeout: defaultClientTimeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// SetToken updates the bearer token used by [Client.DoGraphQL].
func (c *Client) SetToken(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = token
}

// SetTokens replaces both the bearer JWT and refresh token atomically.
func (c *Client) SetTokens(tokens AuthTokens) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = tokens.Token
	c.refreshToken = tokens.RefreshToken
}

// ClearTokens removes the stored bearer JWT and refresh token.
func (c *Client) ClearTokens() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = ""
	c.refreshToken = ""
}

// SetOnTokenRefreshed updates the callback invoked whenever [Client.Refresh]
// obtains updated [AuthTokens].
func (c *Client) SetOnTokenRefreshed(fn func(AuthTokens)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onTokenRefreshed = fn
}

func (c *Client) tokenRefreshCallback() func(AuthTokens) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.onTokenRefreshed
}

// Token returns the currently stored bearer token.
func (c *Client) Token() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.token
}

// RefreshToken returns the currently stored refresh token.
func (c *Client) RefreshToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.refreshToken
}

// Tokens returns a snapshot of the currently stored [AuthTokens].
func (c *Client) Tokens() AuthTokens {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return AuthTokens{
		Token:        c.token,
		RefreshToken: c.refreshToken,
	}
}

// Login authenticates against /auth/simple/login and stores the returned [AuthTokens].
func (c *Client) Login(ctx context.Context, username, password string) (AuthTokens, error) {
	payload := struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{
		Username: username,
		Password: password,
	}

	var tokens AuthTokens
	if err := c.postJSON(ctx, "/auth/simple/login", "", payload, &tokens); err != nil {
		return AuthTokens{}, fmt.Errorf("login failed: %w", err)
	}

	c.SetTokens(tokens)
	return tokens, nil
}

// Refresh exchanges the stored refresh token at GET /auth/refresh for a fresh JWT.
// If the server omits refreshToken in the response, the existing refresh token is kept.
func (c *Client) Refresh(ctx context.Context) (AuthTokens, error) {
	rt := c.RefreshToken()
	if rt == "" {
		return AuthTokens{}, fmt.Errorf("refresh failed: no refresh token available")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/auth/refresh", nil)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("build refresh request: %w", err)
	}
	req.Header.Set("refresh-token", rt)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("refresh request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readBounded(resp.Body, maxResponseBytes)
	if err != nil {
		return AuthTokens{}, fmt.Errorf("read refresh response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return AuthTokens{}, fmt.Errorf("refresh failed: %w", newHTTPStatusError(resp.StatusCode, respBody))
	}

	var tokens AuthTokens
	if err := json.Unmarshal(respBody, &tokens); err != nil {
		return AuthTokens{}, fmt.Errorf("decode refresh response: %w", err)
	}
	if tokens.RefreshToken == "" {
		tokens.RefreshToken = rt
	}

	c.SetTokens(tokens)
	if cb := c.tokenRefreshCallback(); cb != nil {
		cb(tokens)
	}
	return tokens, nil
}

// Logout revokes the current refresh token at GET /auth/logout and always clears
// stored tokens via [Client.ClearTokens].
func (c *Client) Logout(ctx context.Context) error {
	tokens := c.Tokens()
	defer c.ClearTokens()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/auth/logout", nil)
	if err != nil {
		return fmt.Errorf("build logout request: %w", err)
	}
	if tokens.RefreshToken != "" {
		req.Header.Set("refresh-token", tokens.RefreshToken)
	}
	if tokens.Token != "" {
		req.Header.Set("Authorization", "Bearer "+tokens.Token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("logout request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := readBounded(resp.Body, maxErrorTextBytes)
		return fmt.Errorf("logout failed: %w", newHTTPStatusError(resp.StatusCode, respBody))
	}
	return nil
}

// GetSettings retrieves public runtime flags from GET /settings.
func (c *Client) GetSettings(ctx context.Context) (ServerSettings, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/settings", nil)
	if err != nil {
		return ServerSettings{}, fmt.Errorf("build settings request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return ServerSettings{}, fmt.Errorf("settings request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readBounded(resp.Body, maxResponseBytes)
	if err != nil {
		return ServerSettings{}, fmt.Errorf("read settings response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ServerSettings{}, fmt.Errorf("settings failed: %w", newHTTPStatusError(resp.StatusCode, respBody))
	}

	var settings ServerSettings
	if err := json.Unmarshal(respBody, &settings); err != nil {
		return ServerSettings{}, fmt.Errorf("decode settings response: %w", err)
	}
	return settings, nil
}

// DoGraphQL executes a GraphQL query or mutation against /api/graphql and decodes
// the "data" field into out (if non-nil). Any GraphQL errors are returned as [GraphQLErrors].
// If the server responds with HTTP 401 and a refresh token is stored, [Client.Refresh]
// is called once and the request is retried.
func (c *Client) DoGraphQL(ctx context.Context, query string, variables map[string]any, out any) error {
	return c.doGraphQL(ctx, query, variables, out, true)
}

func (c *Client) refreshIfUnchanged(ctx context.Context, failedToken string) error {
	c.refreshMu.Lock()
	defer c.refreshMu.Unlock()
	if cur := c.Token(); cur != "" && cur != failedToken {
		return nil
	}
	_, err := c.Refresh(ctx)
	return err
}

func (c *Client) doGraphQL(ctx context.Context, query string, variables map[string]any, out any, allowRefresh bool) error {
	reqBody := struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables,omitempty"`
	}{
		Query:     query,
		Variables: variables,
	}

	encoded, err := json.Marshal(reqBody)
	if err != nil {
		return fmt.Errorf("marshal graphql request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/graphql", bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("build graphql request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	usedToken := c.Token()
	if usedToken != "" {
		req.Header.Set("Authorization", "Bearer "+usedToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("graphql request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := readBounded(resp.Body, maxResponseBytes)
	if err != nil {
		return fmt.Errorf("read graphql response: %w", err)
	}

	if resp.StatusCode == http.StatusUnauthorized && allowRefresh && c.RefreshToken() != "" {
		if refreshErr := c.refreshIfUnchanged(ctx, usedToken); refreshErr == nil {
			return c.doGraphQL(ctx, query, variables, out, false)
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("graphql request failed: %w", newHTTPStatusError(resp.StatusCode, respBody))
	}

	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors GraphQLErrors   `json:"errors"`
	}
	if err := json.Unmarshal(respBody, &envelope); err != nil {
		return fmt.Errorf("decode graphql envelope: %w", err)
	}
	if len(envelope.Errors) > 0 {
		return envelope.Errors
	}
	if out != nil && len(envelope.Data) > 0 && string(envelope.Data) != "null" {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			return fmt.Errorf("decode graphql data: %w", err)
		}
	}
	return nil
}

// APIVersion returns the LLDAP GraphQL API version string.
func (c *Client) APIVersion(ctx context.Context) (string, error) {
	var resp struct {
		APIVersion string `json:"apiVersion"`
	}
	err := c.DoGraphQL(ctx, `query { apiVersion }`, nil, &resp)
	return resp.APIVersion, err
}

// ListUsers fetches all users visible to the authenticated user.
func (c *Client) ListUsers(ctx context.Context) ([]User, error) {
	const query = `query {
		users {
			id
			email
			displayName
			firstName
			lastName
			creationDate
			uuid
			attributes {
				name
				value
			}
			groups {
				id
				displayName
			}
		}
	}`
	var resp struct {
		Users []User `json:"users"`
	}
	if err := c.DoGraphQL(ctx, query, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Users, nil
}

// GetUser fetches a single user by ID including attributes and group memberships.
func (c *Client) GetUser(ctx context.Context, userID string) (*User, error) {
	const query = `query ($userId: String!) {
		user(userId: $userId) {
			id
			email
			displayName
			firstName
			lastName
			creationDate
			uuid
			attributes {
				name
				value
			}
			groups {
				id
				displayName
			}
		}
	}`
	var resp struct {
		User *User `json:"user"`
	}
	if err := c.DoGraphQL(ctx, query, map[string]any{"userId": userID}, &resp); err != nil {
		return nil, err
	}
	return resp.User, nil
}

// ListGroups fetches all groups and their members.
func (c *Client) ListGroups(ctx context.Context) ([]Group, error) {
	const query = `query {
		groups {
			id
			displayName
			creationDate
			uuid
			attributes {
				name
				value
			}
			users {
				id
				displayName
				email
			}
		}
	}`
	var resp struct {
		Groups []Group `json:"groups"`
	}
	if err := c.DoGraphQL(ctx, query, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Groups, nil
}

// GetGroup fetches a single group by ID.
func (c *Client) GetGroup(ctx context.Context, groupID int) (*Group, error) {
	const query = `query ($groupId: Int!) {
		group(groupId: $groupId) {
			id
			displayName
			creationDate
			uuid
			attributes {
				name
				value
			}
			users {
				id
				displayName
				email
			}
		}
	}`
	var resp struct {
		Group *Group `json:"group"`
	}
	if err := c.DoGraphQL(ctx, query, map[string]any{"groupId": groupID}, &resp); err != nil {
		return nil, err
	}
	return resp.Group, nil
}

// GetSchema fetches the user and group attribute schema.
func (c *Client) GetSchema(ctx context.Context) (*Schema, error) {
	const query = `query {
		schema {
			userSchema {
				attributes {
					name
					attributeType
					isList
					isVisible
					isEditable
					isHardcoded
					isReadonly
				}
				extraLdapObjectClasses
				ldapObjectClasses {
					objectClass
					isHardcoded
				}
			}
			groupSchema {
				attributes {
					name
					attributeType
					isList
					isVisible
					isEditable
					isHardcoded
					isReadonly
				}
				extraLdapObjectClasses
				ldapObjectClasses {
					objectClass
					isHardcoded
				}
			}
		}
	}`
	var resp struct {
		Schema *Schema `json:"schema"`
	}
	if err := c.DoGraphQL(ctx, query, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Schema, nil
}

// CreateUser creates a new user record.
func (c *Client) CreateUser(ctx context.Context, input CreateUserInput) (*User, error) {
	const mutation = `mutation ($user: CreateUserInput!) {
		createUser(user: $user) {
			id
			email
			displayName
			firstName
			lastName
			creationDate
			uuid
		}
	}`
	var resp struct {
		CreateUser *User `json:"createUser"`
	}
	if err := c.DoGraphQL(ctx, mutation, map[string]any{"user": input}, &resp); err != nil {
		return nil, err
	}
	return resp.CreateUser, nil
}

// UpdateUser updates an existing user record via the updateUser mutation.
func (c *Client) UpdateUser(ctx context.Context, input UpdateUserInput) error {
	const mutation = `mutation ($user: UpdateUserInput!) {
		updateUser(user: $user) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{"user": input}, nil)
}

// DeleteUser removes a user by ID.
func (c *Client) DeleteUser(ctx context.Context, userID string) error {
	const mutation = `mutation ($userId: String!) {
		deleteUser(userId: $userId) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{"userId": userID}, nil)
}

// CreateGroup creates a new group with the given display name.
func (c *Client) CreateGroup(ctx context.Context, name string) (*Group, error) {
	const mutation = `mutation ($name: String!) {
		createGroup(name: $name) {
			id
			displayName
			creationDate
			uuid
		}
	}`
	var resp struct {
		CreateGroup *Group `json:"createGroup"`
	}
	if err := c.DoGraphQL(ctx, mutation, map[string]any{"name": name}, &resp); err != nil {
		return nil, err
	}
	return resp.CreateGroup, nil
}

// CreateGroupWithDetails creates a new group with optional attributes via
// createGroupWithDetails.
func (c *Client) CreateGroupWithDetails(ctx context.Context, input CreateGroupInput) (*Group, error) {
	const mutation = `mutation ($request: CreateGroupInput!) {
		createGroupWithDetails(request: $request) {
			id
			displayName
			creationDate
			uuid
		}
	}`
	var resp struct {
		CreateGroupWithDetails *Group `json:"createGroupWithDetails"`
	}
	if err := c.DoGraphQL(ctx, mutation, map[string]any{"request": input}, &resp); err != nil {
		return nil, err
	}
	return resp.CreateGroupWithDetails, nil
}

// UpdateGroup updates an existing group's display name or attributes.
func (c *Client) UpdateGroup(ctx context.Context, input UpdateGroupInput) error {
	const mutation = `mutation ($group: UpdateGroupInput!) {
		updateGroup(group: $group) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{"group": input}, nil)
}

// DeleteGroup removes a group by numeric ID.
func (c *Client) DeleteGroup(ctx context.Context, groupID int) error {
	const mutation = `mutation ($groupId: Int!) {
		deleteGroup(groupId: $groupId) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{"groupId": groupID}, nil)
}

// AddUserToGroup adds userID to groupID.
func (c *Client) AddUserToGroup(ctx context.Context, userID string, groupID int) error {
	const mutation = `mutation ($userId: String!, $groupId: Int!) {
		addUserToGroup(userId: $userId, groupId: $groupId) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{
		"userId":  userID,
		"groupId": groupID,
	}, nil)
}

// RemoveUserFromGroup removes userID from groupID.
func (c *Client) RemoveUserFromGroup(ctx context.Context, userID string, groupID int) error {
	const mutation = `mutation ($userId: String!, $groupId: Int!) {
		removeUserFromGroup(userId: $userId, groupId: $groupId) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{
		"userId":  userID,
		"groupId": groupID,
	}, nil)
}

// AddUserAttribute adds a custom attribute definition to the user schema.
func (c *Client) AddUserAttribute(ctx context.Context, input AddAttributeInput) error {
	const mutation = `mutation ($name: String!, $attributeType: AttributeType!, $isList: Boolean!, $isVisible: Boolean!, $isEditable: Boolean!) {
		addUserAttribute(name: $name, attributeType: $attributeType, isList: $isList, isVisible: $isVisible, isEditable: $isEditable) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{
		"name":          input.Name,
		"attributeType": input.AttributeType,
		"isList":        input.IsList,
		"isVisible":     input.IsVisible,
		"isEditable":    input.IsEditable,
	}, nil)
}

// AddGroupAttribute adds a custom attribute definition to the group schema.
func (c *Client) AddGroupAttribute(ctx context.Context, input AddAttributeInput) error {
	const mutation = `mutation ($name: String!, $attributeType: AttributeType!, $isList: Boolean!, $isVisible: Boolean!, $isEditable: Boolean!) {
		addGroupAttribute(name: $name, attributeType: $attributeType, isList: $isList, isVisible: $isVisible, isEditable: $isEditable) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{
		"name":          input.Name,
		"attributeType": input.AttributeType,
		"isList":        input.IsList,
		"isVisible":     input.IsVisible,
		"isEditable":    input.IsEditable,
	}, nil)
}

// DeleteUserAttribute removes a custom attribute from the user schema.
func (c *Client) DeleteUserAttribute(ctx context.Context, name string) error {
	const mutation = `mutation ($name: String!) {
		deleteUserAttribute(name: $name) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{"name": name}, nil)
}

// DeleteGroupAttribute removes a custom attribute from the group schema.
func (c *Client) DeleteGroupAttribute(ctx context.Context, name string) error {
	const mutation = `mutation ($name: String!) {
		deleteGroupAttribute(name: $name) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{"name": name}, nil)
}

// AddUserObjectClass adds an extra LDAP object class to the user schema.
func (c *Client) AddUserObjectClass(ctx context.Context, name string) error {
	const mutation = `mutation ($name: String!) {
		addUserObjectClass(name: $name) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{"name": name}, nil)
}

// AddGroupObjectClass adds an extra LDAP object class to the group schema.
func (c *Client) AddGroupObjectClass(ctx context.Context, name string) error {
	const mutation = `mutation ($name: String!) {
		addGroupObjectClass(name: $name) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{"name": name}, nil)
}

// DeleteUserObjectClass removes an extra LDAP object class from the user schema.
func (c *Client) DeleteUserObjectClass(ctx context.Context, name string) error {
	const mutation = `mutation ($name: String!) {
		deleteUserObjectClass(name: $name) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{"name": name}, nil)
}

// DeleteGroupObjectClass removes an extra LDAP object class from the group schema.
func (c *Client) DeleteGroupObjectClass(ctx context.Context, name string) error {
	const mutation = `mutation ($name: String!) {
		deleteGroupObjectClass(name: $name) {
			ok
		}
	}`
	return c.DoGraphQL(ctx, mutation, map[string]any{"name": name}, nil)
}
