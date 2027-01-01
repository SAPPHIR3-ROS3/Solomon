package llm

import (
	"net/http"
	"os"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

type redirectingClient struct{ *http.Client }

func NewProviderClient(httpClient option.HTTPClient, opts ...option.RequestOption) openai.Client {
	if native, ok := httpClient.(*http.Client); ok {
		httpClient = redirectingClient{native}
	}
	settings := []option.RequestOption{option.WithHTTPClient(httpClient), option.WithMaxRetries(0)}
	if organization, ok := os.LookupEnv("OPENAI_ORG_ID"); ok {
		settings = append(settings, option.WithOrganization(organization))
	}
	if project, ok := os.LookupEnv("OPENAI_PROJECT_ID"); ok {
		settings = append(settings, option.WithProject(project))
	}
	settings = append(settings, opts...)
	return openai.Client{
		Options: settings,
		Chat:    openai.NewChatService(settings...),
		Images:  openai.NewImageService(settings...),
	}
}
