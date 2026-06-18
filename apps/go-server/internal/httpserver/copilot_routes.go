package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/copilot"
)

type copilotRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *copilot.Service
}

func RegisterCopilotRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *copilot.Service) {
	routes := copilotRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("POST /copilot/chat", routes.runtime(false))
	mux.HandleFunc("POST /copilot/agent", routes.runtime(true))
	mux.HandleFunc("GET /copilot/credits", routes.credits)
	mux.HandleFunc("GET /copilot/list", routes.list)
	mux.HandleFunc("GET /copilot/{thread}/list", routes.messages)
}

func (c copilotRoutes) credits(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, c.cfg, c.resolver)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, c.service.Credits(authContext.Organization, r.URL.Query().Get("type")))
}

func (c copilotRoutes) list(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, c.cfg, c.resolver)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, c.service.Threads(r.Context(), authContext.Organization))
}

func (c copilotRoutes) messages(w http.ResponseWriter, r *http.Request) {
	authContext, ok := resolveAuthContext(w, r, c.cfg, c.resolver)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, c.service.Messages(r.Context(), authContext.Organization, r.PathValue("thread")))
}

func (c copilotRoutes) runtime(agent bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authContext, ok := resolveAuthContext(w, r, c.cfg, c.resolver)
		if !ok {
			return
		}
		w.Header().Set("X-CopilotKit-Runtime-Version", "1.10.6")

		var req copilotGraphQLRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeTextError(w, http.StatusBadRequest, err)
			return
		}
		switch {
		case req.isAvailableAgents():
			writeJSON(w, http.StatusOK, map[string]any{
				"data": map[string]any{
					"availableAgents": map[string]any{
						"agents": []map[string]string{{
							"name":        "postiz",
							"id":          "postiz",
							"description": "Agent that helps manage and schedule social media posts for users",
						}},
					},
				},
			})
			return
		case req.isLoadAgentState():
			c.writeLoadAgentState(w, r, authContext.Organization, req)
			return
		case !req.isGenerateCopilotResponse():
			writeTextError(w, http.StatusBadRequest, errors.New("unsupported copilot operation"))
			return
		}

		resp, err := c.service.Generate(r.Context(), authContext.Organization, copilot.RuntimeGenerateRequest{
			ThreadID:   req.Variables.Data.ThreadID,
			RunID:      req.Variables.Data.RunID,
			Messages:   req.runtimeMessages(),
			Properties: req.Variables.Properties,
			Agent:      agent,
		})
		if err != nil {
			if errors.Is(err, copilot.ErrRuntimeUnavailable) {
				writeTextError(w, http.StatusNotImplemented, errors.New("copilot runtime is not configured"))
				return
			}
			writeTextError(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, copilotGraphQLGenerateResponse(resp))
	}
}

func (c copilotRoutes) writeLoadAgentState(w http.ResponseWriter, r *http.Request, org account.Organization, req copilotGraphQLRequest) {
	threadID := strings.TrimSpace(req.Variables.Data.ThreadID)
	messages := c.service.Messages(r.Context(), org, threadID).Messages
	encodedMessages := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		createdAt := any(nil)
		if message.CreatedAt != nil {
			createdAt = message.CreatedAt.Format(time.RFC3339Nano)
		}
		encodedMessages = append(encodedMessages, map[string]any{
			"id":        message.ID,
			"role":      message.Role,
			"content":   message.Content.Content,
			"createdAt": createdAt,
		})
	}
	rawMessages, _ := json.Marshal(encodedMessages)
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"loadAgentState": map[string]any{
				"threadId":     threadID,
				"threadExists": len(messages) > 0,
				"state":        "{}",
				"messages":     string(rawMessages),
			},
		},
	})
}

type copilotGraphQLRequest struct {
	OperationName string `json:"operationName"`
	Query         string `json:"query"`
	Variables     struct {
		Data       copilotGraphQLData `json:"data"`
		Properties map[string]any     `json:"properties"`
	} `json:"variables"`
}

type copilotGraphQLData struct {
	ThreadID string                  `json:"threadId"`
	RunID    string                  `json:"runId"`
	Messages []copilotGraphQLMessage `json:"messages"`
}

type copilotGraphQLMessage struct {
	ID          string `json:"id"`
	CreatedAt   string `json:"createdAt"`
	TextMessage *struct {
		Content         string `json:"content"`
		Role            string `json:"role"`
		ParentMessageID string `json:"parentMessageId"`
	} `json:"textMessage"`
}

func (r copilotGraphQLRequest) isGenerateCopilotResponse() bool {
	return r.OperationName == "generateCopilotResponse" || strings.Contains(r.Query, "generateCopilotResponse")
}

func (r copilotGraphQLRequest) isAvailableAgents() bool {
	return r.OperationName == "availableAgents" || strings.Contains(r.Query, "availableAgents")
}

func (r copilotGraphQLRequest) isLoadAgentState() bool {
	return r.OperationName == "loadAgentState" || strings.Contains(r.Query, "loadAgentState")
}

func (r copilotGraphQLRequest) runtimeMessages() []copilot.RuntimeTextMessage {
	messages := make([]copilot.RuntimeTextMessage, 0, len(r.Variables.Data.Messages))
	for _, message := range r.Variables.Data.Messages {
		if message.TextMessage == nil {
			continue
		}
		var createdAt time.Time
		if strings.TrimSpace(message.CreatedAt) != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, message.CreatedAt); err == nil {
				createdAt = parsed
			}
		}
		messages = append(messages, copilot.RuntimeTextMessage{
			ID:              message.ID,
			Role:            message.TextMessage.Role,
			Content:         message.TextMessage.Content,
			ParentMessageID: message.TextMessage.ParentMessageID,
			CreatedAt:       createdAt,
		})
	}
	return messages
}

func copilotGraphQLGenerateResponse(resp copilot.RuntimeGenerateResponse) map[string]any {
	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	if resp.Message.CreatedAt != nil {
		createdAt = resp.Message.CreatedAt.Format(time.RFC3339Nano)
	}
	return map[string]any{
		"data": map[string]any{
			"generateCopilotResponse": map[string]any{
				"__typename": "CopilotResponse",
				"threadId":   resp.ThreadID,
				"runId":      resp.RunID,
				"extensions": map[string]any{
					"__typename":         "ExtensionsResponse",
					"openaiAssistantAPI": nil,
				},
				"status": map[string]any{
					"__typename": "SuccessResponseStatus",
					"code":       "Success",
				},
				"messages": []map[string]any{{
					"__typename":      "TextMessageOutput",
					"id":              resp.Message.ID,
					"createdAt":       createdAt,
					"status":          map[string]any{"__typename": "SuccessMessageStatus", "code": "Success"},
					"content":         []string{resp.Message.Content.Content},
					"role":            resp.Message.Role,
					"parentMessageId": nullIfEmpty(resp.ParentMessageID),
				}},
				"metaEvents": []any{},
			},
		},
	}
}

func nullIfEmpty(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}
