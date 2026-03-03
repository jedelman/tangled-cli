package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// ===== PKCE helpers =====

// generateVerifier creates a random code_verifier for PKCE.
func generateVerifier() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// challenge derives the S256 code_challenge from a verifier.
func challenge(verifier string) string {
	h := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(h[:])
}

// generateState creates a random OAuth state parameter.
func generateState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ===== AT Protocol identity resolution =====

// atprotoMeta is the minimal structure we need from a PDS's OAuth metadata.
type atprotoMeta struct {
	Issuer                            string   `json:"issuer"`
	AuthorizationEndpoint             string   `json:"authorization_endpoint"`
	TokenEndpoint                     string   `json:"token_endpoint"`
	PushedAuthorizationRequestEndpoint string  `json:"pushed_authorization_request_endpoint"`
	ScopesSupported                   []string `json:"scopes_supported"`
}

// ResolvePDS resolves a handle (e.g. "user.bsky.social") to its PDS URL.
// It first tries DNS TXT _atproto.<handle>, then falls back to the handle
// itself as a PDS host if it ends in .bsky.social.
func ResolvePDS(ctx context.Context, handle string) (string, error) {
	// Try the AT Protocol DID document approach via the public resolver
	didURL := fmt.Sprintf("https://bsky.social/xrpc/com.atproto.identity.resolveHandle?handle=%s",
		url.QueryEscape(handle))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, didURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to resolve handle %q: %w", handle, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to resolve handle: %s", body)
	}

	var result struct {
		DID string `json:"did"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", err
	}
	if result.DID == "" {
		return "", fmt.Errorf("no DID found for handle %q", handle)
	}

	// Now resolve the DID to its PDS endpoint via plc.directory
	pdsURL, err := resolveDIDToPDS(ctx, result.DID)
	if err != nil {
		return "", err
	}
	return pdsURL, nil
}

// resolveDIDToPDS fetches the DID document and extracts the PDS service endpoint.
func resolveDIDToPDS(ctx context.Context, did string) (string, error) {
	var docURL string
	if strings.HasPrefix(did, "did:plc:") {
		docURL = "https://plc.directory/" + did
	} else if strings.HasPrefix(did, "did:web:") {
		// did:web:example.com -> https://example.com/.well-known/did.json
		host := strings.TrimPrefix(did, "did:web:")
		docURL = "https://" + host + "/.well-known/did.json"
	} else {
		return "", fmt.Errorf("unsupported DID method: %s", did)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, docURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch DID document: %w", err)
	}
	defer resp.Body.Close()

	var doc struct {
		Service []struct {
			ID              string `json:"id"`
			Type            string `json:"type"`
			ServiceEndpoint string `json:"serviceEndpoint"`
		} `json:"service"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return "", err
	}

	for _, svc := range doc.Service {
		if svc.Type == "AtprotoPersonalDataServer" {
			return svc.ServiceEndpoint, nil
		}
	}
	return "", fmt.Errorf("no AtprotoPersonalDataServer found in DID document for %s", did)
}

// fetchOAuthMeta fetches the OAuth authorization server metadata from a PDS.
func fetchOAuthMeta(ctx context.Context, pds string) (*atprotoMeta, error) {
	metaURL := strings.TrimRight(pds, "/") + "/.well-known/oauth-authorization-server"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metaURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch OAuth metadata from %s: %w", pds, err)
	}
	defer resp.Body.Close()

	var meta atprotoMeta
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

// ===== OAuth PKCE flow =====

// TokenResponse holds the tokens returned after a successful OAuth exchange.
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Sub          string `json:"sub"` // the user's DID
}

// PKCESession stores the in-flight state of an OAuth PKCE flow.
type PKCESession struct {
	Verifier    string
	State       string
	Meta        *atprotoMeta
	RedirectURI string
}

// clientID is the tangled-cli OAuth client identifier.
// AT Protocol clients use a URL-based client ID pointing to a client metadata document.
// For development, we use localhost. In production you'd host this at a stable URL.
const clientID = "http://localhost"

// StartPKCE prepares the PKCE session and returns the URL the user should visit.
// It also launches a local HTTP server to catch the redirect.
func StartPKCE(ctx context.Context, pds string) (*PKCESession, string, error) {
	meta, err := fetchOAuthMeta(ctx, pds)
	if err != nil {
		return nil, "", fmt.Errorf("OAuth metadata: %w", err)
	}

	verifier, err := generateVerifier()
	if err != nil {
		return nil, "", err
	}
	state, err := generateState()
	if err != nil {
		return nil, "", err
	}

	sess := &PKCESession{
		Verifier:    verifier,
		State:       state,
		Meta:        meta,
		RedirectURI: "http://127.0.0.1:7469/callback",
	}

	params := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {sess.RedirectURI},
		"scope":                 {"atproto transition:generic"},
		"state":                 {state},
		"code_challenge":        {challenge(verifier)},
		"code_challenge_method": {"S256"},
	}

	// Use PAR (Pushed Authorization Request) if the server supports it.
	// This is the preferred AT Protocol flow and avoids exposing params in the URL.
	if meta.PushedAuthorizationRequestEndpoint != "" {
		reqURI, err := pushAuthRequest(ctx, meta.PushedAuthorizationRequestEndpoint, params)
		if err != nil {
			// Fall back to standard auth URL
			fmt.Fprintf(os.Stderr, "PAR failed (%v), falling back to standard flow\n", err)
		} else {
			authURL := meta.AuthorizationEndpoint + "?" + url.Values{
				"client_id":   {clientID},
				"request_uri": {reqURI},
			}.Encode()
			return sess, authURL, nil
		}
	}

	authURL := meta.AuthorizationEndpoint + "?" + params.Encode()
	return sess, authURL, nil
}

// pushAuthRequest sends a PAR request and returns the request_uri.
func pushAuthRequest(ctx context.Context, endpoint string, params url.Values) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint,
		strings.NewReader(params.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		RequestURI string `json:"request_uri"`
		ExpiresIn  int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.RequestURI == "" {
		return "", fmt.Errorf("PAR response missing request_uri")
	}
	return result.RequestURI, nil
}

// WaitForCallback starts a local HTTP server and waits for the OAuth redirect.
// It returns the authorization code and verifies the state parameter.
func WaitForCallback(ctx context.Context, sess *PKCESession) (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:7469")
	if err != nil {
		return "", fmt.Errorf("could not start local callback server: %w", err)
	}

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		if errParam := q.Get("error"); errParam != "" {
			desc := q.Get("error_description")
			fmt.Fprintf(w, "<html><body><h2>Login failed: %s</h2><p>%s</p><p>You can close this window.</p></body></html>",
				errParam, desc)
			errCh <- fmt.Errorf("OAuth error: %s — %s", errParam, desc)
			return
		}

		if q.Get("state") != sess.State {
			fmt.Fprintf(w, "<html><body><h2>Login failed: state mismatch</h2><p>You can close this window.</p></body></html>")
			errCh <- fmt.Errorf("OAuth state mismatch (possible CSRF)")
			return
		}

		code := q.Get("code")
		if code == "" {
			fmt.Fprintf(w, "<html><body><h2>Login failed: no code</h2><p>You can close this window.</p></body></html>")
			errCh <- fmt.Errorf("OAuth callback missing code")
			return
		}

		fmt.Fprintf(w, `<html><body style="font-family:sans-serif;padding:2em;">
			<h2>✓ tangled-cli authenticated successfully</h2>
			<p>You can close this window and return to your terminal.</p>
		</body></html>`)
		codeCh <- code
	})

	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	defer srv.Shutdown(context.Background())

	select {
	case code := <-codeCh:
		return code, nil
	case err := <-errCh:
		return "", err
	case <-ctx.Done():
		return "", fmt.Errorf("timed out waiting for OAuth callback (5 minutes)")
	}
}

// ExchangeCode exchanges the authorization code for tokens.
func ExchangeCode(ctx context.Context, sess *PKCESession, code string) (*TokenResponse, error) {
	params := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {sess.RedirectURI},
		"client_id":     {clientID},
		"code_verifier": {sess.Verifier},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sess.Meta.TokenEndpoint,
		strings.NewReader(params.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token exchange failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token exchange error %d: %s", resp.StatusCode, body)
	}

	var tokens TokenResponse
	if err := json.Unmarshal(body, &tokens); err != nil {
		return nil, err
	}
	return &tokens, nil
}

// RefreshAccessToken uses a refresh token to get a new access token.
func RefreshAccessToken(ctx context.Context, tokenEndpoint, refreshToken string) (*TokenResponse, error) {
	params := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {clientID},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenEndpoint,
		strings.NewReader(params.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token refresh failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token refresh error %d: %s", resp.StatusCode, body)
	}

	var tokens TokenResponse
	if err := json.Unmarshal(body, &tokens); err != nil {
		return nil, err
	}
	return &tokens, nil
}
