package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
)

// configDir returns where credentials.json and token.json live.
// GMAIL_MCP_DATA_DIR (e.g. /data in Docker) overrides the default "data" folder under the process cwd.
func configDir() string {
	if d := os.Getenv("GMAIL_MCP_DATA_DIR"); d != "" {
		return d
	}
	return "data"
}

func getAuthClient(ctx context.Context) (*oauth2.Token, *oauth2.Config, error) {
	dir := configDir()
	if err := os.MkdirAll(dir, 0750); err != nil {
		return nil, nil, fmt.Errorf("create data dir: %w", err)
	}

	b, err := os.ReadFile(filepath.Join(dir, "credentials.json"))
	if err != nil {
		return nil, nil, fmt.Errorf("read credentials.json: %w", err)
	}

	config, err := google.ConfigFromJSON(b, gmail.GmailReadonlyScope)
	if err != nil {
		return nil, nil, fmt.Errorf("parse credentials: %w", err)
	}

	token, err := loadToken()
	if err != nil {
		// First-time OAuth flow
		token, err = runOAuthFlow(ctx, config)
		if err != nil {
			return nil, nil, err
		}
		if err := saveToken(token); err != nil {
			return nil, nil, err
		}
	}

	return token, config, nil
}

func loadToken() (*oauth2.Token, error) {
	f, err := os.Open(filepath.Join(configDir(), "token.json"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var token oauth2.Token
	return &token, json.NewDecoder(f).Decode(&token)
}

func saveToken(token *oauth2.Token) error {
	f, err := os.Create(filepath.Join(configDir(), "token.json"))
	if err != nil {
		return fmt.Errorf("save token: %w", err)
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(token)
}

func runOAuthFlow(ctx context.Context, config *oauth2.Config) (*oauth2.Token, error) {
	redirectURL := config.RedirectURL
	if r := os.Getenv("GMAIL_MCP_OAUTH_REDIRECT"); r != "" {
		redirectURL = r
	}
	if redirectURL == "" {
		redirectURL = "http://127.0.0.1:8099/oauth2/callback"
	}
	config.RedirectURL = redirectURL

	u, err := url.Parse(redirectURL)
	if err != nil || u.Scheme != "http" {
		return nil, fmt.Errorf("invalid OAuth redirect URL (need http): %q", redirectURL)
	}
	path := u.Path
	if path == "" {
		path = "/"
	}

	listenAddr := os.Getenv("GMAIL_MCP_OAUTH_LISTEN")
	if listenAddr == "" {
		_, port, err := net.SplitHostPort(u.Host)
		if err != nil {
			return nil, fmt.Errorf("redirect URL must include port (e.g. http://127.0.0.1:8099/...): %w", err)
		}
		listenAddr = net.JoinHostPort("127.0.0.1", port)
	}

	const expectedState = "state-token"

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if errCode := q.Get("error"); errCode != "" {
			select {
			case errCh <- fmt.Errorf("OAuth error: %s: %s", errCode, q.Get("error_description")):
			default:
			}
			http.Error(w, errCode, http.StatusBadRequest)
			return
		}
		code := q.Get("code")
		if code == "" {
			select {
			case errCh <- fmt.Errorf("OAuth callback missing code"):
			default:
			}
			http.Error(w, "missing code", http.StatusBadRequest)
			return
		}
		if q.Get("state") != expectedState {
			select {
			case errCh <- fmt.Errorf("invalid OAuth state"):
			default:
			}
			http.Error(w, "invalid state", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, "<p>Success. You can close this window.</p>")
		select {
		case codeCh <- code:
		default:
		}
	})

	srv := &http.Server{Handler: mux}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return nil, fmt.Errorf("oauth listen %s: %w", listenAddr, err)
	}
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			select {
			case errCh <- err:
			default:
			}
		}
	}()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	timeout := 5 * time.Minute
	if t := os.Getenv("GMAIL_MCP_OAUTH_TIMEOUT"); t != "" {
		if d, err := time.ParseDuration(t); err == nil {
			timeout = d
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	authURL := config.AuthCodeURL(expectedState, oauth2.AccessTypeOffline)
	fmt.Fprintf(os.Stderr, "Add this redirect URI in Google Cloud Console (APIs & Services → Credentials → your OAuth client):\n  %s\n\nThen open:\n%s\n\n", redirectURL, authURL)

	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("OAuth timed out or cancelled: %w", ctx.Err())
	case err := <-errCh:
		return nil, err
	case code := <-codeCh:
		tok, err := config.Exchange(ctx, code)
		if err != nil {
			return nil, fmt.Errorf("exchange token: %w", err)
		}
		return tok, nil
	}
}
