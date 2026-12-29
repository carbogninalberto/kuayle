package service

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/dto"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"github.com/kuayle/kuayle-backend/pkg/crypto"
	"github.com/kuayle/kuayle-backend/pkg/forge"
	"github.com/kuayle/kuayle-backend/pkg/validate"
	log "github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/oauth2"
)

// SSOLoginStateTTL is how long a started SSO flow may be completed.
const SSOLoginStateTTL = 10 * time.Minute

// ssoInstanceMissTTL is how long a missing instance workspace is remembered,
// so a workspace created after startup gets the instance config without a
// restart.
const ssoInstanceMissTTL = 30 * time.Second

var (
	// ErrSSONotConfigured: the workspace has no enabled SSO configuration.
	ErrSSONotConfigured = errors.New("SSO is not configured for this workspace")
	// ErrSSOStateInvalid: the callback state is unknown, expired, already used,
	// belongs to another workspace or browser.
	ErrSSOStateInvalid = errors.New("SSO state is missing, expired or does not belong to this workspace")
	// ErrSSOEmailUnverified: the IdP did not assert a verified email address.
	ErrSSOEmailUnverified = errors.New("the identity provider did not verify the email address")
	// ErrSSODomainNotAllowed: the verified email is outside allowed_domains.
	ErrSSODomainNotAllowed = errors.New("the email domain is not allowed for this workspace")
	// ErrSSOTokenInvalid: the token exchange or ID token verification failed.
	ErrSSOTokenInvalid = errors.New("the identity provider response could not be verified")
	// ErrSSOInstanceManaged: the configuration comes from instance environment
	// variables and cannot be changed from the workspace settings.
	ErrSSOInstanceManaged = errors.New("SSO for this workspace is managed by the instance configuration")
	// ErrSSOInvalidInput is the base of a safe validation failure.
	ErrSSOInvalidInput = errors.New("invalid SSO configuration")
	// ErrSSOLinkRequired: the verified email belongs to an existing account,
	// which must link the identity from its own authenticated session.
	ErrSSOLinkRequired = errors.New("the existing account must sign in and link SSO")
	// ErrSSONotMember: the account is not a member of the workspace any more.
	ErrSSONotMember = errors.New("the account is not a member of this workspace")
	// ErrSSOIdentityTaken: the IdP subject is linked to another account.
	ErrSSOIdentityTaken = errors.New("this identity is already linked to another account")
	// ErrSSOSessionScoped: the SSO-minted session may only act in the
	// workspace whose IdP minted it.
	ErrSSOSessionScoped = errors.New("this session is limited to its SSO workspace")
)

// SSOConfigError is a validation failure whose message is safe to show to the
// workspace manager. It unwraps to ErrSSOInvalidInput.
type SSOConfigError struct{ message string }

func (e *SSOConfigError) Error() string { return e.message }

func (e *SSOConfigError) Is(target error) bool { return target == ErrSSOInvalidInput }

func ssoInvalidf(format string, args ...any) error {
	return &SSOConfigError{message: fmt.Sprintf(format, args...)}
}

// InstanceSSOConfig is the instance-level OIDC configuration. When its
// workspace slug matches, it wins over the workspace's database settings.
type InstanceSSOConfig struct {
	AccountWide    bool
	WorkspaceSlug  string
	IssuerURL      string
	ClientID       string
	ClientSecret   string
	AllowedDomains []string
	DefaultRole    string
	RequireSSO     bool
}

func (c InstanceSSOConfig) Configured() bool {
	return (c.AccountWide || strings.TrimSpace(c.WorkspaceSlug) != "") && strings.TrimSpace(c.IssuerURL) != "" && strings.TrimSpace(c.ClientID) != ""
}

// SSOWorkspaceLookup resolves a workspace slug and the caller's membership for
// the public sign-in routes.
type SSOWorkspaceLookup interface {
	GetBySlug(ctx context.Context, slug string) (*domain.Workspace, error)
	GetMember(ctx context.Context, workspaceID, userID uuid.UUID) (*domain.WorkspaceMember, error)
}

type resolvedSSOConfig struct {
	SAMLMetadata      string
	WorkspaceID       uuid.UUID
	IssuerURL         string
	ClientID          string
	ClientSecret      string
	AllowedDomains    []string
	ProviderName      string
	DefaultRole       string
	RequireSSO        bool
	Enabled           bool
	ManagedByInstance bool
	UpdatedAt         time.Time
}

type cachedSSOProvider struct {
	issuer    string
	clientID  string
	updatedAt time.Time
	provider  *oidc.Provider
}

// SSOService runs the OIDC and SAML flows and manages per-workspace
// configuration, identities and just-in-time provisioning.
type SSOService struct {
	samlKey       *rsa.PrivateKey
	samlCert      *x509.Certificate
	repo          repository.SSORepo
	users         repository.UserRepo
	workspaces    SSOWorkspaceLookup
	auth          *AuthService
	encryptionKey []byte
	frontendURL   string
	allowPrivate  bool
	httpClient    *http.Client
	instance      InstanceSSOConfig
	now           func() time.Time
	mu            sync.Mutex
	providers     map[uuid.UUID]cachedSSOProvider

	// The instance workspace ID is looked up once: slugs never change. A
	// missing workspace is remembered for ssoInstanceMissTTL.
	instanceMu        sync.Mutex
	instanceID        uuid.UUID
	instanceMissUntil time.Time
	instanceWarned    bool
}

func NewSSOService(
	repo repository.SSORepo,
	users repository.UserRepo,
	workspaces SSOWorkspaceLookup,
	auth *AuthService,
	encryptionKey []byte,
	frontendURL string,
	allowPrivateNetwork bool,
	instance InstanceSSOConfig,
) *SSOService {
	return &SSOService{
		repo:          repo,
		users:         users,
		workspaces:    workspaces,
		auth:          auth,
		encryptionKey: encryptionKey,
		frontendURL:   strings.TrimRight(frontendURL, "/"),
		allowPrivate:  allowPrivateNetwork,
		httpClient:    forge.NewHTTPClient(allowPrivateNetwork),
		instance:      instance,
		now:           time.Now,
		providers:     map[uuid.UUID]cachedSSOProvider{},
	}
}

// redirectURI is the callback an administrator registers at the IdP.
func (s *SSOService) redirectURI(slug string) string {
	if slug == "" {
		return s.frontendURL + "/api/auth/instance-sso/callback"
	}
	return s.frontendURL + "/api/auth/sso/" + url.PathEscape(slug) + "/callback"
}

func (s *SSOService) workspace(ctx context.Context, slug string) (*domain.Workspace, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, ErrSSONotConfigured
	}
	ws, err := s.workspaces.GetBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if ws == nil || ws.ID == uuid.Nil {
		return nil, ErrSSONotConfigured
	}
	return ws, nil
}

// instanceWorkspaceID returns the ID of the workspace named by the instance
// configuration, or uuid.Nil when there is no instance configuration or the
// workspace does not exist. A missing workspace is not an error: the instance
// configuration simply does not apply, so a typo cannot break every workspace.
func (s *SSOService) instanceWorkspaceID(ctx context.Context) (uuid.UUID, error) {
	if s.instance.AccountWide || !s.instance.Configured() {
		return uuid.Nil, nil
	}
	s.instanceMu.Lock()
	defer s.instanceMu.Unlock()
	if s.instanceID != uuid.Nil {
		return s.instanceID, nil
	}
	if s.now().Before(s.instanceMissUntil) {
		return uuid.Nil, nil
	}
	slug := strings.TrimSpace(s.instance.WorkspaceSlug)
	ws, err := s.workspaces.GetBySlug(ctx, slug)
	if err != nil {
		return uuid.Nil, err
	}
	if ws == nil {
		s.instanceMissUntil = s.now().Add(ssoInstanceMissTTL)
		if !s.instanceWarned {
			s.instanceWarned = true
			log.WithField("workspace_slug", slug).Warn("SSO_OIDC_WORKSPACE_SLUG names no existing workspace; the instance SSO configuration does not apply until it is created")
		}
		return uuid.Nil, nil
	}
	s.instanceID = ws.ID
	return ws.ID, nil
}

// CheckInstanceWorkspace looks up the instance SSO workspace at startup and
// logs when it is missing or cannot be read. It never fails.
func (s *SSOService) CheckInstanceWorkspace(ctx context.Context) {
	if _, err := s.instanceWorkspaceID(ctx); err != nil {
		log.WithField("workspace_slug", strings.TrimSpace(s.instance.WorkspaceSlug)).WithError(err).
			Warn("Could not look up the instance SSO workspace; it is retried on the next request")
	}
}

// resolved merges the instance-level configuration over the workspace one.
func (s *SSOService) resolved(ctx context.Context, workspaceID uuid.UUID) (*resolvedSSOConfig, error) {
	instanceID, err := s.instanceWorkspaceID(ctx)
	if err != nil {
		return nil, err
	}
	accountFlow := workspaceID == uuid.Nil && s.instance.AccountWide && s.instance.Configured()
	if accountFlow || (instanceID != uuid.Nil && instanceID == workspaceID) {
		return &resolvedSSOConfig{
			WorkspaceID:       workspaceID,
			IssuerURL:         strings.TrimSpace(s.instance.IssuerURL),
			ClientID:          s.instance.ClientID,
			ClientSecret:      s.instance.ClientSecret,
			AllowedDomains:    normalizeDomains(s.instance.AllowedDomains),
			ProviderName:      strings.TrimSpace(s.instance.WorkspaceSlug),
			DefaultRole:       normalizedDefaultRole(s.instance.DefaultRole),
			RequireSSO:        s.instance.RequireSSO,
			Enabled:           true,
			ManagedByInstance: true,
		}, nil
	}
	stored, err := s.repo.GetConfig(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if stored == nil {
		return nil, nil
	}
	secret := ""
	if stored.ClientSecretEncrypted != "" {
		secret, err = crypto.Decrypt(stored.ClientSecretEncrypted, s.encryptionKey)
		if err != nil {
			return nil, fmt.Errorf("decrypting the SSO client secret: %w", err)
		}
	}
	return &resolvedSSOConfig{
		SAMLMetadata:   stored.SAMLMetadata,
		WorkspaceID:    stored.WorkspaceID,
		IssuerURL:      strings.TrimSpace(stored.IssuerURL),
		ClientID:       stored.ClientID,
		ClientSecret:   secret,
		AllowedDomains: normalizeDomains(stored.AllowedDomains),
		ProviderName:   stored.ProviderName,
		DefaultRole:    normalizedDefaultRole(stored.DefaultRole),
		RequireSSO:     stored.RequireSSO,
		Enabled:        stored.Enabled,
		UpdatedAt:      stored.UpdatedAt,
	}, nil
}

// RequiresSSO reports whether a workspace blocks non-SSO sessions. It is used
// by the workspace membership middleware, so it reads only the stored flags and
// avoids decrypting the client secret on every authenticated request.
func (s *SSOService) RequiresSSO(ctx context.Context, workspaceID uuid.UUID) (bool, error) {
	instanceID, err := s.instanceWorkspaceID(ctx)
	if err != nil {
		return false, err
	}
	if instanceID != uuid.Nil && instanceID == workspaceID {
		return s.instance.RequireSSO, nil
	}
	return s.repo.RequiresSSO(ctx, workspaceID)
}

// UserSSORequired reports whether every workspace the user belongs to requires
// SSO, has a linked identity for the user and is not owned by them. It returns
// one workspace slug to start the flow from. A workspace without a linked
// identity never blocks the password sign-in: the user must be able to sign in
// first and link.
func (s *SSOService) UserSSORequired(ctx context.Context, userID uuid.UUID) (string, bool, error) {
	roles, err := s.repo.UserWorkspaceRoles(ctx, userID)
	if err != nil {
		return "", false, err
	}
	if len(roles) == 0 {
		return "", false, nil
	}
	slug := ""
	for _, membership := range roles {
		if membership.Role == domain.RoleOwner {
			return "", false, nil
		}
		required, err := s.RequiresSSO(ctx, membership.WorkspaceID)
		if err != nil {
			return "", false, err
		}
		if !required {
			return "", false, nil
		}
		hasIdentity, err := s.repo.HasIdentity(ctx, userID, membership.WorkspaceID)
		if err != nil {
			return "", false, err
		}
		if !hasIdentity {
			return "", false, nil
		}
		if slug == "" {
			slug = membership.Slug
		}
	}
	return slug, true, nil
}

// GetConfig returns the workspace's configuration for the settings page. It
// never includes the client secret, only whether one is stored.
func (s *SSOService) GetConfig(ctx context.Context, slug string) (*dto.SSOConfigResponse, error) {
	ws, err := s.workspace(ctx, slug)
	if err != nil {
		return nil, err
	}
	config, err := s.resolved(ctx, ws.ID)
	if err != nil {
		return nil, err
	}
	response := &dto.SSOConfigResponse{
		Protocol:          domain.ProviderOIDC,
		DefaultRole:       domain.RoleMember,
		AllowedDomains:    []string{},
		RedirectURI:       s.redirectURI(ws.Slug),
		ManagedByInstance: s.instance.Configured() && strings.TrimSpace(s.instance.WorkspaceSlug) == ws.Slug,
	}
	if config == nil {
		response.Enabled = false
		return response, nil
	}
	if config.SAMLMetadata != "" {
		response.Protocol = domain.ProviderSAML
	}
	response.IssuerURL = config.IssuerURL
	response.ClientID = config.ClientID
	response.HasClientSecret = config.ClientSecret != ""
	response.AllowedDomains = config.AllowedDomains
	response.DefaultRole = config.DefaultRole
	response.RequireSSO = config.RequireSSO
	response.Enabled = config.Enabled
	response.ProviderName = config.ProviderName
	response.ManagedByInstance = config.ManagedByInstance
	return response, nil
}

// SaveConfig creates or updates the workspace SSO configuration. A request
// without a client secret keeps the stored one.
func (s *SSOService) SaveConfig(ctx context.Context, slug string, req dto.SSOConfigRequest) (*dto.SSOConfigResponse, error) {
	ws, err := s.workspace(ctx, slug)
	if err != nil {
		return nil, err
	}
	if s.instance.Configured() && strings.TrimSpace(s.instance.WorkspaceSlug) == ws.Slug {
		return nil, ErrSSOInstanceManaged
	}
	if req.RequireSSO && !req.Enabled {
		return nil, ssoInvalidf("Require SSO needs SSO to be enabled")
	}
	if !validSSODefaultRole(req.DefaultRole) {
		return nil, ssoInvalidf("Default role must be member or guest")
	}
	domains, err := validDomains(req.AllowedDomains)
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.GetConfig(ctx, ws.ID)
	if err != nil {
		return nil, err
	}
	config := &domain.SSOConfig{
		WorkspaceID:    ws.ID,
		AllowedDomains: domains,
		ProviderName:   strings.TrimSpace(req.ProviderName),
		DefaultRole:    req.DefaultRole,
		RequireSSO:     req.RequireSSO,
		Enabled:        req.Enabled,
	}
	if req.Protocol == domain.ProviderSAML {
		if req.MetadataXML == "" && req.MetadataURL == "" && existing != nil && existing.SAMLMetadata != "" {
			config.SAMLMetadata = existing.SAMLMetadata
		} else {
			config.SAMLMetadata, err = s.readIDPMetadata(ctx, req)
		}
	} else {
		err = s.configureOIDC(ctx, config, existing, req)
	}
	if err != nil {
		return nil, err
	}
	if err := s.repo.SaveConfig(ctx, config); err != nil {
		return nil, err
	}
	s.invalidateProvider(ws.ID)
	return s.GetConfig(ctx, slug)
}

func (s *SSOService) configureOIDC(ctx context.Context, config, existing *domain.SSOConfig, req dto.SSOConfigRequest) error {
	rawIssuer := strings.TrimSpace(req.IssuerURL)
	issuer, err := validate.OperatorBaseURL(rawIssuer)
	if err != nil {
		return ssoInvalidf("Issuer URL %s", err.Error())
	}
	if issuer.Scheme != "https" && !s.allowPrivate {
		return ssoInvalidf("Issuer URL must use https; set OIDC_ALLOW_PRIVATE_NETWORK for a private http identity provider")
	}
	// go-oidc matches the issuer exactly. OperatorBaseURL drops a trailing
	// slash for dialing, so put it back when the admin entered one: Auth0's
	// issuer is "https://tenant.auth0.com/".
	issuerURL := issuer.String()
	if strings.HasSuffix(rawIssuer, "/") && !strings.HasSuffix(issuerURL, "/") {
		issuerURL += "/"
	}
	clientID := strings.TrimSpace(req.ClientID)
	if clientID == "" {
		return ssoInvalidf("Client ID is required")
	}
	if req.Enabled && len(config.AllowedDomains) == 0 && validate.SharedOIDCIssuer(issuerURL) {
		return ssoInvalidf("Allowed email domains are required for a shared identity provider such as Google or Microsoft /common")
	}

	// Discovery validates the issuer and must happen before the secret is
	// touched or stored. A failure never echoes the client secret.
	probe := &resolvedSSOConfig{IssuerURL: issuerURL, ClientID: clientID}
	probeCtx := oidc.ClientContext(ctx, s.httpClient)
	if _, err := oidc.NewProvider(probeCtx, probe.IssuerURL); err != nil {
		return ssoInvalidf("OIDC discovery failed for the issuer URL")
	}

	config.IssuerURL = issuerURL
	config.ClientID = clientID
	if existing != nil {
		config.ClientSecretEncrypted = existing.ClientSecretEncrypted
	}
	if req.ClientSecret != nil && strings.TrimSpace(*req.ClientSecret) != "" {
		encrypted, err := crypto.Encrypt(*req.ClientSecret, s.encryptionKey)
		if err != nil {
			return err
		}
		config.ClientSecretEncrypted = encrypted
	}
	return nil
}

// DeleteConfig removes the workspace's SSO configuration.
func (s *SSOService) DeleteConfig(ctx context.Context, slug string) error {
	ws, err := s.workspace(ctx, slug)
	if err != nil {
		return err
	}
	if s.instance.Configured() && strings.TrimSpace(s.instance.WorkspaceSlug) == ws.Slug {
		return ErrSSOInstanceManaged
	}
	if err := s.repo.DeleteConfig(ctx, ws.ID); err != nil {
		return err
	}
	s.invalidateProvider(ws.ID)
	return nil
}

// SignInEnabled reports whether at least one workspace offers SSO.
func (s *SSOService) SignInEnabled(ctx context.Context) (bool, error) {
	if !s.instance.AccountWide && s.instance.Configured() {
		info, err := s.PublicInfo(ctx, s.instance.WorkspaceSlug)
		if err != nil && !errors.Is(err, ErrSSONotConfigured) {
			return false, err
		}
		if err == nil && info.Enabled {
			return true, nil
		}
	}
	return s.repo.HasEnabledConfig(ctx)
}

// PublicInfo tells the sign-in page whether a workspace offers SSO.
func (s *SSOService) PublicInfo(ctx context.Context, slug string) (*dto.SSOPublicInfo, error) {
	ws, err := s.workspace(ctx, slug)
	if err != nil {
		return nil, err
	}
	config, err := s.resolved(ctx, ws.ID)
	if err != nil {
		return nil, err
	}
	if config == nil || !config.Enabled {
		return &dto.SSOPublicInfo{Enabled: false}, nil
	}
	name := strings.TrimSpace(config.ProviderName)
	if name == "" {
		name = "SSO"
	}
	return &dto.SSOPublicInfo{Enabled: true, ProviderName: name}, nil
}

// Only the dedicated instance routes have no slug. Workspace configuration,
// provisioning and membership checks always require a real workspace ID.
func (s *SSOService) flowWorkspace(ctx context.Context, slug string) (*domain.Workspace, error) {
	if slug != "" {
		return s.workspace(ctx, slug)
	}
	if !s.instance.AccountWide || !s.instance.Configured() {
		return nil, ErrSSONotConfigured
	}
	return &domain.Workspace{}, nil
}

// Start begins the sign-in flow and returns the IdP URL to send the
// browser to plus the binding value the callback cookie must carry.
func (s *SSOService) Start(ctx context.Context, slug, redirectAfter string) (string, string, error) {
	ws, err := s.flowWorkspace(ctx, slug)
	if err != nil {
		return "", "", err
	}
	return s.startFlow(ctx, ws, redirectAfter, nil)
}

// StartLink begins a sign-in flow that links the returned identity
// to the signed-in account. Only the account's own session may request it.
func (s *SSOService) StartLink(ctx context.Context, slug string, userID uuid.UUID, redirectAfter string) (string, string, error) {
	ws, err := s.flowWorkspace(ctx, slug)
	if err != nil {
		return "", "", err
	}
	if userID == uuid.Nil {
		return "", "", ErrSSONotMember
	}
	if ws.ID == uuid.Nil {
		return s.startFlow(ctx, ws, redirectAfter, &userID)
	}
	member, err := s.workspaces.GetMember(ctx, ws.ID, userID)
	if err != nil {
		return "", "", err
	}
	if member == nil {
		return "", "", ErrSSONotMember
	}
	return s.startFlow(ctx, ws, redirectAfter, &userID)
}

func (s *SSOService) startFlow(ctx context.Context, ws *domain.Workspace, redirectAfter string, linkUserID *uuid.UUID) (string, string, error) {
	config, err := s.resolved(ctx, ws.ID)
	if err != nil {
		return "", "", err
	}
	if config == nil || !config.Enabled {
		return "", "", ErrSSONotConfigured
	}
	state, err := randomValue()
	if err != nil {
		return "", "", err
	}
	nonce, err := randomValue()
	if err != nil {
		return "", "", err
	}
	bind, err := randomValue()
	if err != nil {
		return "", "", err
	}
	var authURL, encryptedVerifier string
	if config.SAMLMetadata != "" {
		authURL, nonce, err = s.startSAML(ws.Slug, config.SAMLMetadata, state)
		if err != nil {
			return "", "", err
		}
	} else {
		provider, err := s.provider(ctx, config)
		if err != nil {
			return "", "", err
		}

		verifier := oauth2.GenerateVerifier()
		encryptedVerifier, err = crypto.Encrypt(verifier, s.encryptionKey)
		if err != nil {
			return "", "", err
		}
		oauthConfig := s.oauthConfig(ws.Slug, config, provider)
		authURL = oauthConfig.AuthCodeURL(state,
			oidc.Nonce(nonce),
			oauth2.S256ChallengeOption(verifier),
		)
	}
	loginState := &domain.SSOLoginState{
		StateHash:             hashValue(state),
		WorkspaceID:           ws.ID,
		Nonce:                 nonce,
		CodeVerifierEncrypted: encryptedVerifier,
		BindHash:              hashValue(bind),
		RedirectAfter:         SanitizeRedirectAfter(redirectAfter),
		LinkUserID:            linkUserID,
		ExpiresAt:             s.now().Add(SSOLoginStateTTL),
	}
	if err := s.repo.CreateLoginState(ctx, loginState); err != nil {
		return "", "", err
	}
	// Opportunistic cleanup; a failure does not block a sign-in.
	_ = s.repo.DeleteExpiredLoginStates(ctx)

	return authURL, bind, nil
}

// Callback is CallbackRedirect without the stored post-sign-in destination.
func (s *SSOService) Callback(ctx context.Context, slug, state, code, bindValue string) (*domain.User, string, string, error) {
	user, accessToken, refreshToken, _, err := s.CallbackRedirect(ctx, slug, state, code, bindValue)
	return user, accessToken, refreshToken, err
}

// CallbackRedirect finishes the flow: verify state, browser binding, PKCE and the ID
// token, then link or provision the user and mint an SSO session.
func (s *SSOService) CallbackRedirect(ctx context.Context, slug, state, code, bindValue string) (*domain.User, string, string, string, error) {
	return s.completeCallback(ctx, slug, state, code, bindValue, false)
}

func (s *SSOService) SAMLCallback(ctx context.Context, slug, state, encoded, bind string) (*domain.User, string, string, string, error) {
	return s.completeCallback(ctx, slug, state, encoded, bind, true)
}

func (s *SSOService) completeCallback(ctx context.Context, slug, state, code, bindValue string, isSAML bool) (*domain.User, string, string, string, error) {
	ws, err := s.flowWorkspace(ctx, slug)
	if err != nil {
		return nil, "", "", "", err
	}
	config, err := s.resolved(ctx, ws.ID)
	if err != nil {
		return nil, "", "", "", err
	}
	if config == nil || !config.Enabled {
		return nil, "", "", "", ErrSSONotConfigured
	}
	if state == "" || bindValue == "" {
		return nil, "", "", "", ErrSSOStateInvalid
	}
	loginState, err := s.repo.ConsumeLoginState(ctx, hashValue(state))
	if err != nil {
		return nil, "", "", "", err
	}
	if loginState == nil || loginState.WorkspaceID != ws.ID ||
		!s.now().Before(loginState.ExpiresAt) ||
		subtle.ConstantTimeCompare([]byte(hashValue(bindValue)), []byte(loginState.BindHash)) != 1 {
		return nil, "", "", "", ErrSSOStateInvalid
	}
	if isSAML != (config.SAMLMetadata != "") || isSAML != (loginState.CodeVerifierEncrypted == "") {
		return nil, "", "", "", ErrSSOStateInvalid
	}
	var claims *ssoClaims
	if isSAML {
		claims, err = s.verifySAML(ws.Slug, config.SAMLMetadata, loginState.Nonce, code)
	} else {
		claims, err = s.verifyOIDC(ctx, ws, config, loginState, code)
	}
	if err != nil {
		return nil, "", "", "", err
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))

	identity, err := s.repo.GetIdentity(ctx, ws.ID, claims.Issuer, claims.Subject)
	if err != nil {
		return nil, "", "", "", err
	}
	if ws.ID == uuid.Nil {
		return s.completeAccountOIDC(ctx, config, loginState, claims, identity, email)
	}
	if loginState.LinkUserID != nil {
		// The session already proved the account, so the IdP only has to
		// prove the subject. Linking never adds membership.
		linkedUserID := *loginState.LinkUserID
		if identity != nil && identity.UserID != linkedUserID {
			return nil, "", "", "", ErrSSOIdentityTaken
		}
		member, err := s.workspaces.GetMember(ctx, ws.ID, linkedUserID)
		if err != nil {
			return nil, "", "", "", err
		}
		if member == nil {
			return nil, "", "", "", ErrSSONotMember
		}
		if len(config.AllowedDomains) > 0 && (email == "" || !domainAllowed(email, config.AllowedDomains)) {
			return nil, "", "", "", ErrSSODomainNotAllowed
		}
		if _, err := s.repo.LinkIdentity(ctx, linkedUserID, ws.ID, claims.Provider,
			claims.Issuer, claims.Subject, email); err != nil {
			if errors.Is(err, repository.ErrSSOIdentityTaken) {
				return nil, "", "", "", ErrSSOIdentityTaken
			}
			return nil, "", "", "", err
		}
		user, err := s.users.GetByID(ctx, linkedUserID)
		if err != nil {
			return nil, "", "", "", err
		}
		if user == nil {
			return nil, "", "", "", ErrSSOTokenInvalid
		}
		accessToken, refreshToken, err := s.auth.IssueSSOSession(ctx, user.ID, ws.ID)
		if err != nil {
			return nil, "", "", "", err
		}
		return user, accessToken, refreshToken, loginState.RedirectAfter, nil
	}

	if identity != nil {
		// A returning identity still needs current membership and, when the
		// workspace narrowed allowed_domains, a current email inside them.
		member, err := s.workspaces.GetMember(ctx, ws.ID, identity.UserID)
		if err != nil {
			return nil, "", "", "", err
		}
		if member == nil {
			return nil, "", "", "", ErrSSONotMember
		}
		if len(config.AllowedDomains) > 0 && (email == "" || !domainAllowed(email, config.AllowedDomains)) {
			return nil, "", "", "", ErrSSODomainNotAllowed
		}
		user, err := s.users.GetByID(ctx, identity.UserID)
		if err != nil {
			return nil, "", "", "", err
		}
		if user == nil {
			return nil, "", "", "", ErrSSOTokenInvalid
		}
		_ = s.repo.TouchIdentity(ctx, identity.ID)
		accessToken, refreshToken, err := s.auth.IssueSSOSession(ctx, user.ID, ws.ID)
		if err != nil {
			return nil, "", "", "", err
		}
		return user, accessToken, refreshToken, loginState.RedirectAfter, nil
	}

	if email == "" || !claimIsTrue(claims.EmailVerified) {
		return nil, "", "", "", ErrSSOEmailUnverified
	}
	if !domainAllowed(email, config.AllowedDomains) {
		return nil, "", "", "", ErrSSODomainNotAllowed
	}
	name := strings.TrimSpace(claims.Name)
	if name == "" {
		name = strings.TrimSpace(claims.PreferredUsername)
	}
	if name == "" {
		name = email
	}
	passwordHash, err := unusablePasswordHash()
	if err != nil {
		return nil, "", "", "", err
	}
	user, err := s.repo.ProvisionIdentity(ctx, repository.SSOProvisionParams{
		WorkspaceID:  ws.ID,
		Issuer:       claims.Issuer,
		Subject:      claims.Subject,
		Provider:     claims.Provider,
		Email:        email,
		Name:         name,
		DefaultRole:  normalizedDefaultRole(config.DefaultRole),
		PasswordHash: passwordHash,
	})
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrSSOLinkRequired):
			return nil, "", "", "", ErrSSOLinkRequired
		case errors.Is(err, repository.ErrSSOIdentityTaken):
			return nil, "", "", "", ErrSSOIdentityTaken
		}
		return nil, "", "", "", err
	}
	accessToken, refreshToken, err := s.auth.IssueSSOSession(ctx, user.ID, ws.ID)
	if err != nil {
		return nil, "", "", "", err
	}
	return user, accessToken, refreshToken, loginState.RedirectAfter, nil
}

// An operator identity is an account credential. Never provision by email,
// add a member, or mark the session as satisfying a workspace's own IdP.
func (s *SSOService) completeAccountOIDC(ctx context.Context, config *resolvedSSOConfig, state *domain.SSOLoginState, claims *ssoClaims, identity *domain.UserIdentity, email string) (*domain.User, string, string, string, error) {
	if strings.TrimSpace(claims.Subject) == "" {
		return nil, "", "", "", ErrSSOTokenInvalid
	}
	if len(config.AllowedDomains) > 0 {
		if email == "" || !claimIsTrue(claims.EmailVerified) {
			return nil, "", "", "", ErrSSOEmailUnverified
		}
		if !domainAllowed(email, config.AllowedDomains) {
			return nil, "", "", "", ErrSSODomainNotAllowed
		}
	}
	if state.LinkUserID != nil {
		var err error
		identity, err = s.repo.LinkIdentity(ctx, *state.LinkUserID, uuid.Nil, domain.ProviderOIDC, claims.Issuer, claims.Subject, email)
		if errors.Is(err, repository.ErrSSOIdentityTaken) {
			return nil, "", "", "", ErrSSOIdentityTaken
		}
		if err != nil {
			return nil, "", "", "", err
		}
	}
	if identity == nil {
		return nil, "", "", state.RedirectAfter, ErrSSOLinkRequired
	}
	user, err := s.users.GetByID(ctx, identity.UserID)
	if err != nil {
		return nil, "", "", "", err
	}
	if user == nil {
		return nil, "", "", "", ErrSSOTokenInvalid
	}
	access, refresh, err := s.auth.issueSession(ctx, user.ID, s.now(), nil)
	if err != nil {
		return nil, "", "", "", err
	}
	_ = s.repo.TouchIdentity(ctx, identity.ID)
	return user, access, refresh, state.RedirectAfter, nil
}

type ssoClaims struct {
	Issuer, Subject, Provider string `json:"-"`
	Email                     string `json:"email"`
	EmailVerified             any    `json:"email_verified"`
	Name                      string `json:"name"`
	PreferredUsername         string `json:"preferred_username"`
}

func (s *SSOService) verifyOIDC(ctx context.Context, ws *domain.Workspace, config *resolvedSSOConfig, loginState *domain.SSOLoginState, code string) (*ssoClaims, error) {
	verifier, err := crypto.Decrypt(loginState.CodeVerifierEncrypted, s.encryptionKey)
	if err != nil {
		return nil, ErrSSOStateInvalid
	}
	provider, err := s.provider(ctx, config)
	if err != nil {
		return nil, err
	}
	oauthConfig := s.oauthConfig(ws.Slug, config, provider)
	exchangeCtx := oidc.ClientContext(ctx, s.httpClient)
	token, err := oauthConfig.Exchange(exchangeCtx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, ErrSSOTokenInvalid
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return nil, ErrSSOTokenInvalid
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: config.ClientID}).Verify(exchangeCtx, rawIDToken)
	if err != nil {
		return nil, ErrSSOTokenInvalid
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(loginState.Nonce)) != 1 {
		return nil, ErrSSOTokenInvalid
	}

	claims := &ssoClaims{Issuer: idToken.Issuer, Subject: idToken.Subject, Provider: domain.ProviderOIDC}
	if err := idToken.Claims(claims); err != nil {
		return nil, ErrSSOTokenInvalid
	}
	return claims, nil
}

func (s *SSOService) oauthConfig(slug string, config *resolvedSSOConfig, provider *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  s.redirectURI(slug),
		Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
	}
}

func (s *SSOService) provider(ctx context.Context, config *resolvedSSOConfig) (*oidc.Provider, error) {
	s.mu.Lock()
	cached, ok := s.providers[config.WorkspaceID]
	s.mu.Unlock()
	if ok && cached.issuer == config.IssuerURL && cached.clientID == config.ClientID && cached.updatedAt.Equal(config.UpdatedAt) {
		return cached.provider, nil
	}
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, s.httpClient), config.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("OIDC discovery failed: %w", err)
	}
	s.mu.Lock()
	s.providers[config.WorkspaceID] = cachedSSOProvider{
		issuer: config.IssuerURL, clientID: config.ClientID, updatedAt: config.UpdatedAt, provider: provider,
	}
	s.mu.Unlock()
	return provider, nil
}

func (s *SSOService) invalidateProvider(workspaceID uuid.UUID) {
	s.mu.Lock()
	delete(s.providers, workspaceID)
	s.mu.Unlock()
}

// SanitizeRedirectAfter accepts only a same-origin relative path. Anything
// absolute, protocol-relative or containing control characters is dropped.
func SanitizeRedirectAfter(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") ||
		strings.Contains(raw, "\\") || strings.ContainsAny(raw, "\r\n\x00") {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.IsAbs() || parsed.Host != "" {
		return ""
	}
	return raw
}

func normalizeDomains(domains []string) []string {
	seen := make(map[string]struct{}, len(domains))
	out := make([]string, 0, len(domains))
	for _, domain := range domains {
		domain = strings.ToLower(strings.TrimSpace(domain))
		domain = strings.TrimPrefix(domain, "@")
		if domain == "" {
			continue
		}
		if _, ok := seen[domain]; ok {
			continue
		}
		seen[domain] = struct{}{}
		out = append(out, domain)
	}
	return out
}

func validDomains(domains []string) ([]string, error) {
	normalized := normalizeDomains(domains)
	for _, domain := range normalized {
		if !validDomainName(domain) {
			return nil, ssoInvalidf("%q is not a valid email domain", domain)
		}
	}
	if len(normalized) > 100 {
		return nil, ssoInvalidf("Too many allowed email domains")
	}
	return normalized, nil
}

func validDomainName(domain string) bool {
	if domain == "" || len(domain) > 253 || strings.ContainsAny(domain, " /@:?#\\") {
		return false
	}
	for _, label := range strings.Split(domain, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, character := range label {
			if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '-' {
				return false
			}
		}
	}
	return true
}

func domainAllowed(email string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	at := strings.LastIndex(email, "@")
	if at < 0 || at == len(email)-1 {
		return false
	}
	emailDomain := strings.ToLower(email[at+1:])
	for _, domain := range allowed {
		if domain == emailDomain {
			return true
		}
	}
	return false
}

func validSSODefaultRole(role string) bool {
	return role == domain.RoleMember || role == domain.RoleGuest
}

func normalizedDefaultRole(role string) string {
	if validSSODefaultRole(role) {
		return role
	}
	return domain.RoleMember
}

func claimIsTrue(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		return strings.EqualFold(typed, "true")
	default:
		return false
	}
}

func randomValue() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buffer), nil
}

func hashValue(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// unusablePasswordHash sets a random password nobody knows, so a JIT account
// cannot be signed into with a password.
func unusablePasswordHash() (string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword(buffer, bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}
