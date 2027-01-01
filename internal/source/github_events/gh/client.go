package gh

import (
	"errors"
	"net/http"

	"github.com/bradleyfalzon/ghinstallation/v2"
	"github.com/google/go-github/v94/github"
	"github.com/sirupsen/logrus"
	"golang.org/x/oauth2"

	"github.com/iggy/botkube/pkg/config"
	"github.com/iggy/botkube/pkg/httpx"
	"github.com/iggy/botkube/pkg/loggerx"
	multierrx "github.com/iggy/botkube/pkg/multierror"
)

type (
	ClientConfig struct {
		// Auth allows you to set either PAT or APP credentials.
		// If none provided then watch functionality could not work properly, e.g. you can reach the API calls quota or if you are setting GitHub Enterprise base URL then an unauthorized error can occur.
		Auth AuthConfig `yaml:"auth"`

		// The GitHub base URL for API requests. Defaults to the public GitHub API, but can be set to a domain endpoint to use with GitHub Enterprise.
		// Default: https://api.github.com/
		BaseURL string `yaml:"baseUrl"`

		// The GitHub upload URL for uploading files. It is taken into account only when the BaseURL is also set. If only the BaseURL is provided then this parameter defaults to the BaseURL value.
		// Default: https://uploads.github.com/
		UploadURL string `yaml:"uploadUrl"`
	}

	// AuthConfig represents the authentication configuration.
	AuthConfig struct {
		// The GitHub access token.
		// Instruction for creating a token can be found here: https://help.github.com/articles/creating-a-personal-access-token-for-the-command-line/#creating-a-token.
		AccessToken string `yaml:"accessToken"`

		// AppConfig represents the GitHub App configuration.
		// This replaces the AccessToken
		App AppConfig `yaml:"app"`
	}

	// AppConfig represents the GitHub App configuration.
	AppConfig struct {
		// GitHub App ID for authentication.
		ID int64 `yaml:"id"`

		// GitHub App Installation ID.
		InstallationID int64 `yaml:"installationId"`

		// GitHub App private key in PEM format.
		PrivateKey string `yaml:"privateKey"`
	}
)

// Validate validates if provided client options are valid.
func (c *ClientConfig) Validate() error {
	if c.Auth.AccessToken != "" && c.Auth.App.ID != 0 {
		return errors.New("GitHub Access Token cannot be provided when App ID is specified")
	}

	issues := multierrx.New()
	if c.Auth.App.ID != 0 {
		if c.Auth.App.InstallationID == 0 {
			issues = multierrx.Append(issues, errors.New("GitHub App Installation ID is required with App ID"))
		}
		if c.Auth.App.PrivateKey == "" {
			issues = multierrx.Append(issues, errors.New("GitHub App Private Key is required with App ID"))
		}
	}

	return issues.ErrorOrNil()
}

func NewClient(cfg *ClientConfig, log config.Logger) (*github.Client, error) {
	err := cfg.Validate()
	if err != nil {
		return nil, err
	}

	var opts []github.ClientOptionsFunc

	switch {
	case cfg.Auth.AccessToken != "":
		ts := oauth2.StaticTokenSource(
			&oauth2.Token{AccessToken: cfg.Auth.AccessToken},
		)

		opts = append(opts, github.WithTokenSource(oauth2.ReuseTokenSource(nil, ts)))
	case cfg.Auth.App.ID != 0:
		itr, err := createAppInstallationTransport(cfg)
		if err != nil {
			return nil, err
		}
		opts = append(opts, github.WithTransport(itr))
	}

	opts = append(opts, github.WithTimeout(httpx.DefaultTimeout))

	baseURL, uploadURL := cfg.BaseURL, cfg.UploadURL

	if baseURL != "" || uploadURL != "" {
		if uploadURL == "" { // often the baseURL is same as the uploadURL, so we do not require to provide both of them
			uploadURL = baseURL
		}

		bURL, uURL := httpx.CanonicalURLPath(baseURL), httpx.CanonicalURLPath(uploadURL)
		opts = append(opts, github.WithEnterpriseURLs(bURL, uURL))
	}

	if log.Level == "debug" {
		opts = append(opts, github.WithTransport(&LogRateLimitHeaders{
			underlying: http.DefaultTransport,
			log:        loggerx.New(log),
		}))
	}

	return github.NewClient(opts...)
}

func createAppInstallationTransport(cfg *ClientConfig) (http.RoundTripper, error) {
	itr, err := ghinstallation.New(http.DefaultTransport, cfg.Auth.App.ID, cfg.Auth.App.InstallationID, []byte(cfg.Auth.App.PrivateKey))
	if err != nil {
		return nil, err
	}

	return itr, nil
}

var headers = map[string]struct{}{
	"X-RateLimit-Limit":     {},
	"X-RateLimit-Remaining": {},
	"X-RateLimit-Reset":     {},
	"Retry-After":           {},
}

type LogRateLimitHeaders struct {
	underlying http.RoundTripper
	log        logrus.FieldLogger
}

func (l LogRateLimitHeaders) RoundTrip(request *http.Request) (*http.Response, error) {
	resp, err := l.underlying.RoundTrip(request)
	if resp != nil {
		values := map[string]string{}
		for name := range headers {
			values[name] = resp.Header.Get(name)
		}

		l.log.WithField("url", request.URL.String()).Debugf("Request headers: %v", values)
	}
	return resp, err
}

func createAppInstallationHTTPClient(cfg *ClientConfig) (client *http.Client, err error) {
	itr, err := ghinstallation.New(http.DefaultTransport, cfg.Auth.App.ID, cfg.Auth.App.InstallationID, []byte(cfg.Auth.App.PrivateKey))
	if err != nil {
		return nil, err
	}

	return &http.Client{Transport: itr}, nil
}
