package integration

import (
	"context"
	"errors"
	"net/url"
	"testing"
)

func TestServiceAvailableProvidersIncludesMockProviderWithFrontendShape(t *testing.T) {
	service := NewService(nil)

	providers := service.AvailableProviders()

	var mockProvider *Provider
	for index := range providers.Social {
		if providers.Social[index].Identifier == ProviderMock {
			mockProvider = &providers.Social[index]
			break
		}
	}
	if mockProvider == nil {
		t.Fatalf("expected %q provider in %#v", ProviderMock, providers.Social)
	}
	if mockProvider.Name != "Mock" {
		t.Fatalf("expected mock provider name Mock, got %q", mockProvider.Name)
	}
	if mockProvider.Editor != "normal" {
		t.Fatalf("expected mock provider editor normal, got %q", mockProvider.Editor)
	}
	if mockProvider.IsExternal || mockProvider.IsWeb3 || mockProvider.IsChromeExtension {
		t.Fatalf("expected mock provider to be a local non-external provider, got %#v", mockProvider)
	}
	if len(providers.Article) != 0 {
		t.Fatalf("expected empty article providers, got %#v", providers.Article)
	}
}

func TestServiceConnectMockUpsertsPrismaCompatibleIntegration(t *testing.T) {
	store := &recordingStore{
		upsertResult: Integration{
			ID:                 "integration_1",
			InternalID:         "mock-account",
			OrganizationID:     "org_1",
			Name:               "Mock Channel",
			ProviderIdentifier: ProviderMock,
			Type:               "social",
			Token:              "mock-token",
			Profile:            "mock.profile",
			PostingTimes:       `[{"time":500},{"time":790},{"time":1080}]`,
			AdditionalSettings: "[]",
		},
	}
	service := NewService(store)

	got, err := service.ConnectMock(context.Background(), "org_1", MockConnectRequest{
		Name:       "  Mock Channel  ",
		InternalID: "mock-account",
		Username:   "mock.profile",
		Timezone:   60,
	})
	if err != nil {
		t.Fatalf("connect mock: %v", err)
	}

	if store.upsert.OrganizationID != "org_1" {
		t.Fatalf("expected org_1, got %q", store.upsert.OrganizationID)
	}
	if store.upsert.Name != "Mock Channel" {
		t.Fatalf("expected trimmed name, got %q", store.upsert.Name)
	}
	if store.upsert.InternalID != "mock-account" {
		t.Fatalf("expected explicit internal id, got %q", store.upsert.InternalID)
	}
	if store.upsert.ProviderIdentifier != ProviderMock || store.upsert.Type != "social" {
		t.Fatalf("unexpected provider/type: %#v", store.upsert)
	}
	if store.upsert.Token != "mock-token" || store.upsert.RefreshToken != "" {
		t.Fatalf("unexpected token fields: %#v", store.upsert)
	}
	if store.upsert.Profile != "mock.profile" {
		t.Fatalf("expected profile mock.profile, got %q", store.upsert.Profile)
	}
	if store.upsert.PostingTimes != `[{"time":500},{"time":790},{"time":1080}]` {
		t.Fatalf("expected timezone-adjusted posting times, got %q", store.upsert.PostingTimes)
	}
	if store.upsert.AdditionalSettings != "[]" {
		t.Fatalf("expected default additional settings, got %q", store.upsert.AdditionalSettings)
	}
	if got.ID != "integration_1" {
		t.Fatalf("expected store result, got %#v", got)
	}
}

func TestServiceConnectMockUsesStableDefaults(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store)

	_, err := service.ConnectMock(context.Background(), "org_1", MockConnectRequest{})
	if err != nil {
		t.Fatalf("connect mock: %v", err)
	}

	if store.upsert.InternalID != "mock-account" {
		t.Fatalf("expected default internal id, got %q", store.upsert.InternalID)
	}
	if store.upsert.Name != "Mock Channel" {
		t.Fatalf("expected default channel name, got %q", store.upsert.Name)
	}
	if store.upsert.Profile != "mock" {
		t.Fatalf("expected default profile, got %q", store.upsert.Profile)
	}
	if store.upsert.PostingTimes != DefaultPostingTimes {
		t.Fatalf("expected default posting times, got %q", store.upsert.PostingTimes)
	}
}

func TestServiceSocialAuthURLReturnsLocalMockCallback(t *testing.T) {
	service := NewService(nil)

	got, err := service.SocialAuthURL(ProviderMock, SocialAuthURLRequest{
		Refresh:     "integration_1",
		ExternalURL: "https://external.example",
		RedirectURL: "postiz://integrations",
		Onboarding:  true,
	}, "http://frontend.local")
	if err != nil {
		t.Fatalf("social auth url: %v", err)
	}

	parsed, err := url.Parse(got.URL)
	if err != nil {
		t.Fatalf("parse callback url: %v", err)
	}
	if parsed.Scheme != "http" || parsed.Host != "frontend.local" || parsed.Path != "/integrations/social/mock" {
		t.Fatalf("unexpected callback url: %q", got.URL)
	}
	query := parsed.Query()
	if query.Get("state") != "local-mock-auth" || query.Get("code") != "local-mock-code" || query.Get("refresh") != "integration_1" {
		t.Fatalf("unexpected callback query: %s", parsed.RawQuery)
	}
	if query.Get("externalUrl") != "https://external.example" || query.Get("redirectUrl") != "postiz://integrations" || query.Get("onboarding") != "true" {
		t.Fatalf("missing forwarded query values: %s", parsed.RawQuery)
	}

	signedState, err := service.SocialAuthURL(ProviderMock, SocialAuthURLRequest{State: "signed-state", Code: "signed-code"}, "")
	if err != nil {
		t.Fatalf("social auth url with state: %v", err)
	}
	parsedSigned, err := url.Parse(signedState.URL)
	if err != nil {
		t.Fatalf("parse signed callback url: %v", err)
	}
	if parsedSigned.Query().Get("state") != "signed-state" || parsedSigned.Query().Get("code") != "signed-code" {
		t.Fatalf("expected provided state/code, got %s", parsedSigned.RawQuery)
	}

	if _, err := service.SocialAuthURL("unknown", SocialAuthURLRequest{}, ""); !errors.Is(err, ErrProviderNotSupported) {
		t.Fatalf("expected unsupported provider error, got %v", err)
	}
}

func TestServiceListConnectedMapsRowsToFrontendShape(t *testing.T) {
	store := &recordingStore{
		listResult: []Integration{
			{
				ID:                 "integration_1",
				InternalID:         "mock-account",
				OrganizationID:     "org_1",
				Name:               "Mock Channel",
				ProviderIdentifier: ProviderMock,
				Type:               "social",
				Profile:            "mock.profile",
				PostingTimes:       `[{"time":120},{"time":400}]`,
				AdditionalSettings: "",
				Customer:           &Customer{ID: "customer_1", Name: "Acme"},
			},
		},
	}
	service := NewService(store)

	got, err := service.ListConnected(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list connected: %v", err)
	}

	if store.listOrgID != "org_1" {
		t.Fatalf("expected list org_1, got %q", store.listOrgID)
	}
	if len(got.Integrations) != 1 {
		t.Fatalf("expected one integration, got %#v", got)
	}
	integration := got.Integrations[0]
	if integration.ID != "integration_1" || integration.InternalID != "mock-account" {
		t.Fatalf("unexpected identifiers: %#v", integration)
	}
	if integration.Picture != "/no-picture.jpg" {
		t.Fatalf("expected fallback picture, got %q", integration.Picture)
	}
	if integration.Identifier != ProviderMock || integration.Editor != "normal" {
		t.Fatalf("unexpected frontend provider fields: %#v", integration)
	}
	if integration.Display != "mock.profile" || integration.Type != "social" {
		t.Fatalf("unexpected display/type: %#v", integration)
	}
	if customer, ok := integration.Customer.(*Customer); !ok || customer.ID != "customer_1" {
		t.Fatalf("expected customer in connected response, got %#v", integration.Customer)
	}
	if len(integration.Time) != 2 || integration.Time[0].Time != 120 || integration.Time[1].Time != 400 {
		t.Fatalf("expected parsed posting times, got %#v", integration.Time)
	}
	if integration.AdditionalSettings != "[]" {
		t.Fatalf("expected [] additional settings fallback, got %q", integration.AdditionalSettings)
	}
	if integration.StripLinks || integration.IsCustomFields || integration.ChangeProfilePicture || integration.ChangeNickName {
		t.Fatalf("expected false optional provider flags, got %#v", integration)
	}
}

func TestServiceListConnectedParsesDefaultPostingTimes(t *testing.T) {
	service := NewService(&recordingStore{
		listResult: []Integration{
			{
				ID:                 "integration_1",
				ProviderIdentifier: ProviderMock,
				PostingTimes:       DefaultPostingTimes,
			},
		},
	})

	got, err := service.ListConnected(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("list connected: %v", err)
	}
	if len(got.Integrations) != 1 {
		t.Fatalf("expected one integration, got %#v", got)
	}
	times := got.Integrations[0].Time
	if len(times) != 3 || times[0].Time != 120 || times[1].Time != 400 || times[2].Time != 700 {
		t.Fatalf("expected default posting times, got %#v", times)
	}
}

func TestServiceListConnectedRejectsUnknownProviderRows(t *testing.T) {
	service := NewService(&recordingStore{
		listResult: []Integration{
			{
				ID:                 "integration_1",
				ProviderIdentifier: "unknown",
				PostingTimes:       DefaultPostingTimes,
			},
		},
	})

	_, err := service.ListConnected(context.Background(), "org_1")
	if !errors.Is(err, ErrProviderNotSupported) {
		t.Fatalf("expected ErrProviderNotSupported, got %v", err)
	}
}

func TestServicePublicSettingsReturnsMockProviderMetadata(t *testing.T) {
	store := &recordingStore{
		integrationByIDResult: &Integration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: ProviderMock,
		},
	}
	service := NewService(store)

	got, err := service.PublicSettings(context.Background(), "org_1", "integration_1")
	if err != nil {
		t.Fatalf("public settings: %v", err)
	}
	if store.integrationByIDOrgID != "org_1" || store.integrationByIDID != "integration_1" {
		t.Fatalf("unexpected integration lookup: %#v", store)
	}
	if got.Output.MaxLength != MockMaxLength || got.Output.Settings != "No additional settings required" || len(got.Output.Tools) != 0 {
		t.Fatalf("unexpected public settings: %#v", got)
	}
}

func TestServicePublicSettingsRequiresExistingIntegration(t *testing.T) {
	service := NewService(&recordingStore{})

	_, err := service.PublicSettings(context.Background(), "org_1", "missing")
	if !errors.Is(err, ErrIntegrationNotFound) {
		t.Fatalf("expected ErrIntegrationNotFound, got %v", err)
	}
}

func TestServicePublicIntegrationTriggerReturnsContractErrors(t *testing.T) {
	t.Run("missing integration", func(t *testing.T) {
		service := NewService(&recordingStore{})

		_, err := service.PublicIntegrationTrigger(context.Background(), "org_1", "missing", TriggerRequest{MethodName: "tool"})
		if !errors.Is(err, ErrIntegrationNotFound) {
			t.Fatalf("expected ErrIntegrationNotFound, got %v", err)
		}
	})

	t.Run("unknown provider", func(t *testing.T) {
		service := NewService(&recordingStore{
			integrationByIDResult: &Integration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "unknown",
			},
		})

		_, err := service.PublicIntegrationTrigger(context.Background(), "org_1", "integration_1", TriggerRequest{MethodName: "tool"})
		if !errors.Is(err, ErrProviderNotFound) {
			t.Fatalf("expected ErrProviderNotFound, got %v", err)
		}
	})

	t.Run("mock tool missing", func(t *testing.T) {
		service := NewService(&recordingStore{
			integrationByIDResult: &Integration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: ProviderMock,
			},
		})

		_, err := service.PublicIntegrationTrigger(context.Background(), "org_1", "integration_1", TriggerRequest{MethodName: "tool"})
		if !errors.Is(err, ErrToolNotFound) {
			t.Fatalf("expected ErrToolNotFound, got %v", err)
		}
	})
}

func TestServiceFunctionIntegrationReturnsContractErrors(t *testing.T) {
	t.Run("missing integration", func(t *testing.T) {
		service := NewService(&recordingStore{})

		_, err := service.FunctionIntegration(context.Background(), "org_1", IntegrationFunctionRequest{ID: "missing", Name: "tool"})
		if !errors.Is(err, ErrIntegrationNotFound) {
			t.Fatalf("expected ErrIntegrationNotFound, got %v", err)
		}
	})

	t.Run("unknown provider", func(t *testing.T) {
		service := NewService(&recordingStore{
			integrationByIDResult: &Integration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: "unknown",
			},
		})

		_, err := service.FunctionIntegration(context.Background(), "org_1", IntegrationFunctionRequest{ID: "integration_1", Name: "tool"})
		if !errors.Is(err, ErrProviderNotFound) {
			t.Fatalf("expected ErrProviderNotFound, got %v", err)
		}
	})

	t.Run("mock tool missing", func(t *testing.T) {
		store := &recordingStore{
			integrationByIDResult: &Integration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				ProviderIdentifier: ProviderMock,
			},
		}
		service := NewService(store)

		_, err := service.FunctionIntegration(context.Background(), "org_1", IntegrationFunctionRequest{ID: "integration_1", Name: "tool"})
		if !errors.Is(err, ErrToolNotFound) {
			t.Fatalf("expected ErrToolNotFound, got %v", err)
		}
		if store.integrationByIDOrgID != "org_1" || store.integrationByIDID != "integration_1" {
			t.Fatalf("unexpected integration lookup: %#v", store)
		}
	})
}

func TestServiceExtensionRefreshValidatesIntegrationAndProvider(t *testing.T) {
	t.Run("missing integration", func(t *testing.T) {
		service := NewService(&recordingStore{})

		_, err := service.ExtensionRefresh(context.Background(), ExtensionRefreshRequest{
			IntegrationID:  "missing",
			OrganizationID: "org_1",
			InternalID:     "mock-account",
			Provider:       ProviderMock,
			Cookies:        "e30=",
		})
		if !errors.Is(err, ErrIntegrationNotFound) {
			t.Fatalf("expected ErrIntegrationNotFound, got %v", err)
		}
	})

	t.Run("internal id mismatch", func(t *testing.T) {
		service := NewService(&recordingStore{
			integrationByIDResult: &Integration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				InternalID:         "other-account",
				ProviderIdentifier: ProviderMock,
			},
		})

		_, err := service.ExtensionRefresh(context.Background(), ExtensionRefreshRequest{
			IntegrationID:  "integration_1",
			OrganizationID: "org_1",
			InternalID:     "mock-account",
			Provider:       ProviderMock,
			Cookies:        "e30=",
		})
		if !errors.Is(err, ErrIntegrationNotFound) {
			t.Fatalf("expected ErrIntegrationNotFound, got %v", err)
		}
	})

	t.Run("mock provider is not a chrome extension", func(t *testing.T) {
		store := &recordingStore{
			integrationByIDResult: &Integration{
				ID:                 "integration_1",
				OrganizationID:     "org_1",
				InternalID:         "mock-account",
				ProviderIdentifier: ProviderMock,
			},
		}
		service := NewService(store)

		_, err := service.ExtensionRefresh(context.Background(), ExtensionRefreshRequest{
			IntegrationID:  "integration_1",
			OrganizationID: "org_1",
			InternalID:     "mock-account",
			Provider:       ProviderMock,
			Cookies:        "e30=",
		})
		if !errors.Is(err, ErrNotChromeExtension) {
			t.Fatalf("expected ErrNotChromeExtension, got %v", err)
		}
		if store.integrationByIDOrgID != "org_1" || store.integrationByIDID != "integration_1" {
			t.Fatalf("unexpected integration lookup: %#v", store)
		}
	})
}

func TestServiceIntegrationForOrderDelegatesToStore(t *testing.T) {
	store := &recordingStore{
		orderIntegration: &OrderIntegration{ID: "integration_1", Name: "Mock Channel"},
	}
	service := NewService(store)

	got, err := service.IntegrationForOrder(context.Background(), "integration_1", "order_1", "user_1", "org_1")
	if err != nil {
		t.Fatalf("integration for order: %v", err)
	}
	if got == nil || got.ID != "integration_1" || store.orderLookupID != "integration_1" || store.orderLookupOrder != "order_1" || store.orderLookupUserID != "user_1" || store.orderLookupOrgID != "org_1" {
		t.Fatalf("unexpected order integration result=%#v store=%#v", got, store)
	}
}

func TestServiceMentionsReturnsCachedMentionShape(t *testing.T) {
	store := &recordingStore{
		providerIdentifier: ProviderMock,
		mentionsResult: []Mention{
			{Name: "Ada Lovelace", Username: "ada", Image: "/ada.png"},
			{Name: "", Username: "empty-label", Image: "/empty.png"},
			{Name: "Duplicate", Username: "ada", Image: "/duplicate.png"},
		},
	}
	service := NewService(store)

	got, err := service.Mentions(context.Background(), "org_1", IntegrationFunctionRequest{
		ID:   "integration_1",
		Name: "mentions",
		Data: map[string]any{"query": "ada"},
	})
	if err != nil {
		t.Fatalf("mentions: %v", err)
	}
	if store.providerOrgID != "org_1" || store.providerIntegrationID != "integration_1" || store.mentionsPlatform != ProviderMock || store.mentionsQuery != "ada" {
		t.Fatalf("unexpected mention lookup: %#v", store)
	}
	if len(got) != 1 || got[0].ID != "ada" || got[0].Label != "Ada Lovelace" || got[0].Image != "/ada.png" {
		t.Fatalf("unexpected mentions result: %#v", got)
	}
}

func TestServiceUpdatesProviderSettings(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store)

	if err := service.UpdateProviderSettings(context.Background(), "org_1", "integration_1", `[{"name":"setting"}]`); err != nil {
		t.Fatalf("update provider settings: %v", err)
	}

	if store.settingsOrgID != "org_1" || store.settingsIntegrationID != "integration_1" || store.settings != `[{"name":"setting"}]` {
		t.Fatalf("unexpected settings update: %#v", store)
	}
}

func TestServiceSetPostingTimes(t *testing.T) {
	store := &recordingStore{timeResult: UpdateResult{ID: "integration_1"}}
	service := NewService(store)

	got, err := service.SetPostingTimes(context.Background(), "org_1", "integration_1", PostingTimesRequest{
		Time: []PostingTime{{Time: 120}, {Time: 400}},
	})
	if err != nil {
		t.Fatalf("set posting times: %v", err)
	}

	if got.ID != "integration_1" || store.timeOrgID != "org_1" || len(store.times) != 2 || store.times[1].Time != 400 {
		t.Fatalf("unexpected set posting times result=%#v store=%#v", got, store)
	}
}

func TestServiceEnableDisableChannels(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store)

	if err := service.Disable(context.Background(), "org_1", "integration_1"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if store.disabledOrgID != "org_1" || store.disabledIntegrationID != "integration_1" || !store.disabled {
		t.Fatalf("unexpected disable request: %#v", store)
	}
	if err := service.Enable(context.Background(), "org_1", "integration_1"); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if store.disabled {
		t.Fatalf("expected enable to set disabled=false: %#v", store)
	}
}

func TestServiceDeleteChannelDelegatesToStore(t *testing.T) {
	store := &recordingStore{}
	service := NewService(store)

	if err := service.DeleteChannel(context.Background(), "org_1", "integration_1"); err != nil {
		t.Fatalf("delete channel: %v", err)
	}
	if store.deleteOrgID != "org_1" || store.deleteIntegrationID != "integration_1" {
		t.Fatalf("unexpected delete request: %#v", store)
	}
}

func TestServiceUpdateNameAndURLDelegatesToStore(t *testing.T) {
	store := &recordingStore{nameResult: UpdateResult{ID: "integration_1"}}
	service := NewService(store)

	result, err := service.UpdateNameAndURL(context.Background(), "org_1", "integration_1", NameAndURLRequest{
		Name:    "New name",
		Picture: "https://cdn.local/pic.png",
	})
	if err != nil {
		t.Fatalf("update name and url: %v", err)
	}
	if result.ID != "integration_1" || store.nameOrgID != "org_1" || store.nameIntegrationID != "integration_1" || store.nameRequest.Name != "New name" {
		t.Fatalf("unexpected name update result=%#v store=%#v", result, store)
	}
}

func TestServicePlugRoutesDelegateToStore(t *testing.T) {
	store := &recordingStore{
		plugsResult:    []Plug{{ID: "plug_1", OrganizationID: "org_1", IntegrationID: "integration_1", PlugFunction: "autoThread", Data: "[]", Activated: true}},
		plugMutation:   PlugMutationResult{Activated: true},
		plugActivation: PlugActivationResult{ID: "plug_1"},
	}
	service := NewService(store)

	plugs, err := service.PlugsByIntegration(context.Background(), "org_1", "integration_1")
	if err != nil {
		t.Fatalf("plugs by integration: %v", err)
	}
	if len(plugs) != 1 || plugs[0].ID != "plug_1" || store.plugsOrgID != "org_1" || store.plugsIntegrationID != "integration_1" {
		t.Fatalf("unexpected plug list result=%#v store=%#v", plugs, store)
	}

	mutation, err := service.CreateOrUpdatePlug(context.Background(), "org_1", "integration_1", PlugRequest{
		Function: "autoThread",
		Fields:   []PlugField{{Name: "count", Value: "2"}},
	})
	if err != nil {
		t.Fatalf("create or update plug: %v", err)
	}
	if !mutation.Activated || store.plugRequest.Function != "autoThread" || store.plugIntegrationID != "integration_1" {
		t.Fatalf("unexpected plug mutation result=%#v store=%#v", mutation, store)
	}

	activation, err := service.SetPlugActivated(context.Background(), "org_1", "plug_1", false)
	if err != nil {
		t.Fatalf("set plug activated: %v", err)
	}
	if activation.ID != "plug_1" || store.plugActivationOrgID != "org_1" || store.plugActivationID != "plug_1" || store.plugActivationStatus {
		t.Fatalf("unexpected plug activation result=%#v store=%#v", activation, store)
	}
}

func TestServiceCustomersAndCustomerAssignments(t *testing.T) {
	store := &recordingStore{
		customersResult: []Customer{{ID: "customer_1", Name: "Acme", OrgID: "org_1"}},
		groupResult:     UpdateResult{ID: "integration_1"},
		customerResult:  UpdateResult{ID: "integration_1"},
	}
	service := NewService(store)

	customers, err := service.Customers(context.Background(), "org_1")
	if err != nil {
		t.Fatalf("customers: %v", err)
	}
	if len(customers) != 1 || customers[0].Name != "Acme" || store.customersOrgID != "org_1" {
		t.Fatalf("unexpected customers result=%#v store=%#v", customers, store)
	}

	groupResult, err := service.UpdateIntegrationGroup(context.Background(), "org_1", "integration_1", IntegrationGroupRequest{Group: "customer_1"})
	if err != nil {
		t.Fatalf("update integration group: %v", err)
	}
	if groupResult.ID != "integration_1" || store.groupOrgID != "org_1" || store.group != "customer_1" {
		t.Fatalf("unexpected group update result=%#v store=%#v", groupResult, store)
	}

	customerResult, err := service.UpdateCustomerName(context.Background(), "org_1", "integration_1", CustomerNameRequest{Name: "  New Customer  "})
	if err != nil {
		t.Fatalf("update customer name: %v", err)
	}
	if customerResult.ID != "integration_1" || store.customerName != "New Customer" {
		t.Fatalf("unexpected customer update result=%#v store=%#v", customerResult, store)
	}
}

func TestServiceSaveProviderPageFetchesAndPersistsSelection(t *testing.T) {
	store := &recordingStore{
		integrationByIDResult: &Integration{
			ID:                 "integration_1",
			OrganizationID:     "org_1",
			ProviderIdentifier: "facebook",
			Token:              "provider-token",
			InBetweenSteps:     true,
		},
	}
	fetcher := &recordingPageFetcher{
		page: ProviderPageInformation{
			ID:          "page_1",
			Picture:     "https://cdn.local/page.png",
			Name:        "Page One",
			AccessToken: "page-token",
			Username:    "page.one",
		},
	}
	service := NewService(store)
	service.RegisterProviderPageFetcher("facebook", fetcher)

	result, err := service.SaveProviderPage(context.Background(), "org_1", "integration_1", map[string]any{"page": "page_1"})
	if err != nil {
		t.Fatalf("save provider page: %v", err)
	}
	if !result.Success {
		t.Fatalf("expected success response, got %#v", result)
	}
	if fetcher.token != "provider-token" || fetcher.data["page"] != "page_1" {
		t.Fatalf("unexpected fetcher call: %#v", fetcher)
	}
	if store.providerPageOrgID != "org_1" || store.providerPageIntegrationID != "integration_1" || store.providerPage.ID != "page_1" || store.providerPage.AccessToken != "page-token" {
		t.Fatalf("unexpected provider page save: %#v", store)
	}
}

func TestServiceSaveProviderPageValidatesBetweenStepAndFetcher(t *testing.T) {
	notBetween := NewService(&recordingStore{
		integrationByIDResult: &Integration{
			ID:                 "integration_1",
			ProviderIdentifier: "facebook",
			InBetweenSteps:     false,
		},
	})
	if _, err := notBetween.SaveProviderPage(context.Background(), "org_1", "integration_1", map[string]any{}); !errors.Is(err, ErrProviderPageInvalidRequest) {
		t.Fatalf("expected invalid request for non-between-step integration, got %v", err)
	}

	unsupported := NewService(&recordingStore{
		integrationByIDResult: &Integration{
			ID:                 "integration_1",
			ProviderIdentifier: "facebook",
			InBetweenSteps:     true,
		},
	})
	if _, err := unsupported.SaveProviderPage(context.Background(), "org_1", "integration_1", map[string]any{}); !errors.Is(err, ErrProviderPageNotSupported) {
		t.Fatalf("expected unsupported provider page selection, got %v", err)
	}
}

type recordingStore struct {
	upsert                    UpsertIntegration
	upsertResult              Integration
	listOrgID                 string
	listResult                []Integration
	integrationByIDOrgID      string
	integrationByIDID         string
	integrationByIDResult     *Integration
	orderLookupID             string
	orderLookupOrder          string
	orderLookupUserID         string
	orderLookupOrgID          string
	orderIntegration          *OrderIntegration
	providerOrgID             string
	providerIntegrationID     string
	providerIdentifier        string
	mentionsPlatform          string
	mentionsQuery             string
	mentionsResult            []Mention
	settingsOrgID             string
	settingsIntegrationID     string
	settings                  string
	timeOrgID                 string
	timeIntegrationID         string
	times                     []PostingTime
	timeResult                UpdateResult
	disabledOrgID             string
	disabledIntegrationID     string
	disabled                  bool
	deleteOrgID               string
	deleteIntegrationID       string
	nameOrgID                 string
	nameIntegrationID         string
	nameRequest               NameAndURLRequest
	nameResult                UpdateResult
	plugsOrgID                string
	plugsIntegrationID        string
	plugsResult               []Plug
	plugOrgID                 string
	plugIntegrationID         string
	plugRequest               PlugRequest
	plugMutation              PlugMutationResult
	plugActivationOrgID       string
	plugActivationID          string
	plugActivationStatus      bool
	plugActivation            PlugActivationResult
	customersOrgID            string
	customersResult           []Customer
	groupOrgID                string
	groupIntegrationID        string
	group                     string
	groupResult               UpdateResult
	customerOrgID             string
	customerIntegrationID     string
	customerName              string
	customerResult            UpdateResult
	providerPageOrgID         string
	providerPageIntegrationID string
	providerPage              ProviderPageInformation
}

func (s *recordingStore) UpsertIntegration(_ context.Context, req UpsertIntegration) (Integration, error) {
	s.upsert = req
	if s.upsertResult.ID == "" {
		s.upsertResult = Integration(req)
	}
	return s.upsertResult, nil
}

func (s *recordingStore) ListByOrganization(_ context.Context, orgID string) ([]Integration, error) {
	s.listOrgID = orgID
	return s.listResult, nil
}

func (s *recordingStore) IntegrationByID(_ context.Context, orgID string, id string) (*Integration, error) {
	s.integrationByIDOrgID = orgID
	s.integrationByIDID = id
	return s.integrationByIDResult, nil
}

func (s *recordingStore) IntegrationForOrder(_ context.Context, id string, order string, userID string, orgID string) (*OrderIntegration, error) {
	s.orderLookupID = id
	s.orderLookupOrder = order
	s.orderLookupUserID = userID
	s.orderLookupOrgID = orgID
	return s.orderIntegration, nil
}

func (s *recordingStore) ProviderIdentifier(_ context.Context, orgID string, id string) (string, error) {
	s.providerOrgID = orgID
	s.providerIntegrationID = id
	return s.providerIdentifier, nil
}

func (s *recordingStore) Mentions(_ context.Context, platform string, query string) ([]Mention, error) {
	s.mentionsPlatform = platform
	s.mentionsQuery = query
	return s.mentionsResult, nil
}

func (s *recordingStore) UpdateProviderSettings(_ context.Context, orgID string, id string, settings string) error {
	s.settingsOrgID = orgID
	s.settingsIntegrationID = id
	s.settings = settings
	return nil
}

func (s *recordingStore) UpdateNameAndURL(_ context.Context, orgID string, id string, req NameAndURLRequest) (UpdateResult, error) {
	s.nameOrgID = orgID
	s.nameIntegrationID = id
	s.nameRequest = req
	return s.nameResult, nil
}

func (s *recordingStore) SetPostingTimes(_ context.Context, orgID string, id string, times []PostingTime) (UpdateResult, error) {
	s.timeOrgID = orgID
	s.timeIntegrationID = id
	s.times = times
	return s.timeResult, nil
}

func (s *recordingStore) SetDisabled(_ context.Context, orgID string, id string, disabled bool) error {
	s.disabledOrgID = orgID
	s.disabledIntegrationID = id
	s.disabled = disabled
	return nil
}

func (s *recordingStore) DeleteChannel(_ context.Context, orgID string, id string) error {
	s.deleteOrgID = orgID
	s.deleteIntegrationID = id
	return nil
}

func (s *recordingStore) PlugsByIntegration(_ context.Context, orgID string, integrationID string) ([]Plug, error) {
	s.plugsOrgID = orgID
	s.plugsIntegrationID = integrationID
	return s.plugsResult, nil
}

func (s *recordingStore) CreateOrUpdatePlug(_ context.Context, orgID string, integrationID string, req PlugRequest) (PlugMutationResult, error) {
	s.plugOrgID = orgID
	s.plugIntegrationID = integrationID
	s.plugRequest = req
	return s.plugMutation, nil
}

func (s *recordingStore) SetPlugActivated(_ context.Context, orgID string, plugID string, active bool) (PlugActivationResult, error) {
	s.plugActivationOrgID = orgID
	s.plugActivationID = plugID
	s.plugActivationStatus = active
	return s.plugActivation, nil
}

func (s *recordingStore) Customers(_ context.Context, orgID string) ([]Customer, error) {
	s.customersOrgID = orgID
	return s.customersResult, nil
}

func (s *recordingStore) UpdateIntegrationGroup(_ context.Context, orgID string, id string, group string) (UpdateResult, error) {
	s.groupOrgID = orgID
	s.groupIntegrationID = id
	s.group = group
	return s.groupResult, nil
}

func (s *recordingStore) UpdateCustomerName(_ context.Context, orgID string, id string, name string) (UpdateResult, error) {
	s.customerOrgID = orgID
	s.customerIntegrationID = id
	s.customerName = name
	return s.customerResult, nil
}

func (s *recordingStore) SaveProviderPage(_ context.Context, orgID string, integrationID string, page ProviderPageInformation) error {
	s.providerPageOrgID = orgID
	s.providerPageIntegrationID = integrationID
	s.providerPage = page
	return nil
}

type recordingPageFetcher struct {
	page  ProviderPageInformation
	token string
	data  map[string]any
}

func (f *recordingPageFetcher) FetchPageInformation(_ context.Context, token string, data map[string]any) (ProviderPageInformation, error) {
	f.token = token
	f.data = data
	return f.page, nil
}
