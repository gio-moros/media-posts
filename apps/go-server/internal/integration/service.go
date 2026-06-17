package integration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	ProviderMock        = "mock"
	DefaultPostingTimes = `[{"time":120}, {"time":400}, {"time":700}]`
)

var (
	ErrProviderNotSupported = errors.New("integration provider not supported")
	ErrStoreUnavailable     = errors.New("integration store unavailable")
)

type Store interface {
	UpsertIntegration(ctx context.Context, req UpsertIntegration) (Integration, error)
	ListByOrganization(ctx context.Context, orgID string) ([]Integration, error)
	IntegrationForOrder(ctx context.Context, id string, order string, userID string, orgID string) (*OrderIntegration, error)
	ProviderIdentifier(ctx context.Context, orgID string, id string) (string, error)
	Mentions(ctx context.Context, platform string, query string) ([]Mention, error)
	UpdateProviderSettings(ctx context.Context, orgID string, id string, settings string) error
	UpdateNameAndURL(ctx context.Context, orgID string, id string, req NameAndURLRequest) (UpdateResult, error)
	SetPostingTimes(ctx context.Context, orgID string, id string, times []PostingTime) (UpdateResult, error)
	SetDisabled(ctx context.Context, orgID string, id string, disabled bool) error
	DeleteChannel(ctx context.Context, orgID string, id string) error
	PlugsByIntegration(ctx context.Context, orgID string, integrationID string) ([]Plug, error)
	CreateOrUpdatePlug(ctx context.Context, orgID string, integrationID string, req PlugRequest) (PlugMutationResult, error)
	SetPlugActivated(ctx context.Context, orgID string, plugID string, active bool) (PlugActivationResult, error)
	Customers(ctx context.Context, orgID string) ([]Customer, error)
	UpdateIntegrationGroup(ctx context.Context, orgID string, id string, group string) (UpdateResult, error)
	UpdateCustomerName(ctx context.Context, orgID string, id string, name string) (UpdateResult, error)
}

type Service struct {
	store Store
}

type ProvidersResponse struct {
	Social  []Provider `json:"social"`
	Article []Provider `json:"article"`
}

type Provider struct {
	Name              string `json:"name"`
	Identifier        string `json:"identifier"`
	ToolTip           string `json:"toolTip,omitempty"`
	Editor            string `json:"editor"`
	IsExternal        bool   `json:"isExternal"`
	IsWeb3            bool   `json:"isWeb3"`
	IsChromeExtension bool   `json:"isChromeExtension"`
}

type Integration struct {
	ID                 string
	InternalID         string
	OrganizationID     string
	Name               string
	Picture            string
	ProviderIdentifier string
	Type               string
	Token              string
	Disabled           bool
	RefreshToken       string
	Profile            string
	Deleted            bool
	InBetweenSteps     bool
	RefreshNeeded      bool
	PostingTimes       string
	AdditionalSettings string
	Customer           *Customer
}

type UpsertIntegration Integration

type MockConnectRequest struct {
	Name       string `json:"name"`
	InternalID string `json:"internalId"`
	Username   string `json:"username"`
	Timezone   int    `json:"timezone"`
}

type ConnectedResponse struct {
	Integrations []ConnectedIntegration `json:"integrations"`
}

type ConnectedIntegration struct {
	Name                 string        `json:"name"`
	ID                   string        `json:"id"`
	InternalID           string        `json:"internalId"`
	Disabled             bool          `json:"disabled"`
	Editor               string        `json:"editor"`
	StripLinks           bool          `json:"stripLinks"`
	Picture              string        `json:"picture"`
	Identifier           string        `json:"identifier"`
	InBetweenSteps       bool          `json:"inBetweenSteps"`
	RefreshNeeded        bool          `json:"refreshNeeded"`
	IsCustomFields       bool          `json:"isCustomFields"`
	Display              string        `json:"display"`
	Type                 string        `json:"type"`
	Time                 []PostingTime `json:"time"`
	ChangeProfilePicture bool          `json:"changeProfilePicture"`
	ChangeNickName       bool          `json:"changeNickName"`
	Customer             any           `json:"customer"`
	AdditionalSettings   string        `json:"additionalSettings"`
}

type Customer struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	OrgID     string     `json:"orgId,omitempty"`
	CreatedAt time.Time  `json:"createdAt,omitempty"`
	UpdatedAt time.Time  `json:"updatedAt,omitempty"`
	DeletedAt *time.Time `json:"deletedAt,omitempty"`
}

type IntegrationFunctionRequest struct {
	ID   string         `json:"id"`
	Name string         `json:"name"`
	Data map[string]any `json:"data"`
}

type Mention struct {
	Name     string
	Username string
	Image    string
}

type MentionResult struct {
	ID    string `json:"id"`
	Image string `json:"image"`
	Label string `json:"label"`
}

type Plug struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organizationId"`
	PlugFunction   string `json:"plugFunction"`
	Data           string `json:"data"`
	IntegrationID  string `json:"integrationId"`
	Activated      bool   `json:"activated"`
}

type PlugField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type PlugRequest struct {
	Function string      `json:"func"`
	Fields   []PlugField `json:"fields"`
}

type PlugMutationResult struct {
	Activated bool `json:"activated"`
}

type PlugActivationRequest struct {
	Status bool `json:"status"`
}

type PlugActivationResult struct {
	ID string `json:"id"`
}

type OrderIntegration struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Picture            string `json:"picture"`
	InBetweenSteps     bool   `json:"inBetweenSteps"`
	ProviderIdentifier string `json:"providerIdentifier"`
}

type PostingTime struct {
	Time int `json:"time"`
}

type PostingTimesRequest struct {
	Time []PostingTime `json:"time"`
}

type UpdateResult struct {
	ID string `json:"id"`
}

type CustomerNameRequest struct {
	Name string `json:"name"`
}

type IntegrationGroupRequest struct {
	Group string `json:"group"`
}

type NameAndURLRequest struct {
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) AvailableProviders() ProvidersResponse {
	return ProvidersResponse{
		Social:  []Provider{providerDefinitions()[ProviderMock]},
		Article: []Provider{},
	}
}

func (s *Service) ConnectMock(ctx context.Context, orgID string, req MockConnectRequest) (Integration, error) {
	if s.store == nil {
		return Integration{}, ErrStoreUnavailable
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Mock Channel"
	}
	internalID := strings.TrimSpace(req.InternalID)
	if internalID == "" {
		internalID = "mock-account"
	}
	profile := strings.TrimSpace(req.Username)
	if profile == "" {
		profile = "mock"
	}

	postingTimes := DefaultPostingTimes
	if req.Timezone != 0 {
		postingTimes = fmt.Sprintf(`[{"time":%d},{"time":%d},{"time":%d}]`, 560-req.Timezone, 850-req.Timezone, 1140-req.Timezone)
	}

	return s.store.UpsertIntegration(ctx, UpsertIntegration{
		OrganizationID:     orgID,
		Name:               name,
		InternalID:         internalID,
		ProviderIdentifier: ProviderMock,
		Type:               "social",
		Token:              "mock-token",
		RefreshToken:       "",
		Profile:            profile,
		PostingTimes:       postingTimes,
		AdditionalSettings: "[]",
	})
}

func (s *Service) ListConnected(ctx context.Context, orgID string) (ConnectedResponse, error) {
	if s.store == nil {
		return ConnectedResponse{}, ErrStoreUnavailable
	}

	rows, err := s.store.ListByOrganization(ctx, orgID)
	if err != nil {
		return ConnectedResponse{}, err
	}

	definitions := providerDefinitions()
	response := ConnectedResponse{
		Integrations: make([]ConnectedIntegration, 0, len(rows)),
	}
	for _, row := range rows {
		provider, ok := definitions[row.ProviderIdentifier]
		if !ok {
			return ConnectedResponse{}, ErrProviderNotSupported
		}

		var times []PostingTime
		if err := json.Unmarshal([]byte(row.PostingTimes), &times); err != nil {
			return ConnectedResponse{}, err
		}

		picture := row.Picture
		if picture == "" {
			picture = "/no-picture.jpg"
		}
		additionalSettings := row.AdditionalSettings
		if additionalSettings == "" {
			additionalSettings = "[]"
		}

		response.Integrations = append(response.Integrations, ConnectedIntegration{
			Name:               row.Name,
			ID:                 row.ID,
			InternalID:         row.InternalID,
			Disabled:           row.Disabled,
			Editor:             provider.Editor,
			Picture:            picture,
			Identifier:         row.ProviderIdentifier,
			InBetweenSteps:     row.InBetweenSteps,
			RefreshNeeded:      row.RefreshNeeded,
			Display:            row.Profile,
			Type:               row.Type,
			Time:               times,
			Customer:           row.Customer,
			AdditionalSettings: additionalSettings,
		})
	}

	return response, nil
}

func (s *Service) IntegrationForOrder(ctx context.Context, id string, order string, userID string, orgID string) (*OrderIntegration, error) {
	if s.store == nil {
		return nil, ErrStoreUnavailable
	}
	return s.store.IntegrationForOrder(ctx, id, order, userID, orgID)
}

func (s *Service) Mentions(ctx context.Context, orgID string, req IntegrationFunctionRequest) ([]MentionResult, error) {
	if s.store == nil {
		return nil, ErrStoreUnavailable
	}
	platform, err := s.store.ProviderIdentifier(ctx, orgID, req.ID)
	if err != nil {
		return nil, err
	}
	if platform == "" {
		return nil, errors.New("Invalid integration")
	}

	query := ""
	if req.Data != nil {
		query, _ = req.Data["query"].(string)
	}
	rows, err := s.store.Mentions(ctx, platform, query)
	if err != nil {
		return nil, err
	}

	result := make([]MentionResult, 0, len(rows))
	seen := map[string]bool{}
	for _, row := range rows {
		if row.Name == "" || row.Username == "" || seen[row.Username] {
			continue
		}
		seen[row.Username] = true
		result = append(result, MentionResult{
			ID:    row.Username,
			Image: row.Image,
			Label: row.Name,
		})
	}
	return result, nil
}

func (s *Service) UpdateProviderSettings(ctx context.Context, orgID string, id string, settings string) error {
	if s.store == nil {
		return ErrStoreUnavailable
	}
	return s.store.UpdateProviderSettings(ctx, orgID, id, settings)
}

func (s *Service) UpdateNameAndURL(ctx context.Context, orgID string, id string, req NameAndURLRequest) (UpdateResult, error) {
	if s.store == nil {
		return UpdateResult{}, ErrStoreUnavailable
	}
	return s.store.UpdateNameAndURL(ctx, orgID, id, req)
}

func (s *Service) SetPostingTimes(ctx context.Context, orgID string, id string, req PostingTimesRequest) (UpdateResult, error) {
	if s.store == nil {
		return UpdateResult{}, ErrStoreUnavailable
	}
	return s.store.SetPostingTimes(ctx, orgID, id, req.Time)
}

func (s *Service) Disable(ctx context.Context, orgID string, id string) error {
	if s.store == nil {
		return ErrStoreUnavailable
	}
	return s.store.SetDisabled(ctx, orgID, id, true)
}

func (s *Service) Enable(ctx context.Context, orgID string, id string) error {
	if s.store == nil {
		return ErrStoreUnavailable
	}
	return s.store.SetDisabled(ctx, orgID, id, false)
}

func (s *Service) DeleteChannel(ctx context.Context, orgID string, id string) error {
	if s.store == nil {
		return ErrStoreUnavailable
	}
	return s.store.DeleteChannel(ctx, orgID, id)
}

func (s *Service) PlugsByIntegration(ctx context.Context, orgID string, integrationID string) ([]Plug, error) {
	if s.store == nil {
		return nil, ErrStoreUnavailable
	}
	return s.store.PlugsByIntegration(ctx, orgID, integrationID)
}

func (s *Service) CreateOrUpdatePlug(ctx context.Context, orgID string, integrationID string, req PlugRequest) (PlugMutationResult, error) {
	if s.store == nil {
		return PlugMutationResult{}, ErrStoreUnavailable
	}
	return s.store.CreateOrUpdatePlug(ctx, orgID, integrationID, req)
}

func (s *Service) SetPlugActivated(ctx context.Context, orgID string, plugID string, active bool) (PlugActivationResult, error) {
	if s.store == nil {
		return PlugActivationResult{}, ErrStoreUnavailable
	}
	return s.store.SetPlugActivated(ctx, orgID, plugID, active)
}

func (s *Service) Customers(ctx context.Context, orgID string) ([]Customer, error) {
	if s.store == nil {
		return nil, ErrStoreUnavailable
	}
	return s.store.Customers(ctx, orgID)
}

func (s *Service) UpdateIntegrationGroup(ctx context.Context, orgID string, id string, req IntegrationGroupRequest) (UpdateResult, error) {
	if s.store == nil {
		return UpdateResult{}, ErrStoreUnavailable
	}
	return s.store.UpdateIntegrationGroup(ctx, orgID, id, req.Group)
}

func (s *Service) UpdateCustomerName(ctx context.Context, orgID string, id string, req CustomerNameRequest) (UpdateResult, error) {
	if s.store == nil {
		return UpdateResult{}, ErrStoreUnavailable
	}
	return s.store.UpdateCustomerName(ctx, orgID, id, strings.TrimSpace(req.Name))
}

func providerDefinitions() map[string]Provider {
	return map[string]Provider{
		ProviderMock: {
			Name:       "Mock",
			Identifier: ProviderMock,
			Editor:     "normal",
		},
	}
}
