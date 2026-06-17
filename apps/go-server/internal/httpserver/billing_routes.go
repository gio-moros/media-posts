package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gitroomhq/postiz-app/apps/go-server/internal/account"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/billing"
	"github.com/gitroomhq/postiz-app/apps/go-server/internal/config"
)

type billingRoutes struct {
	cfg      config.Config
	resolver *account.ContextResolver
	service  *billing.Service
}

func RegisterBillingRoutes(mux *http.ServeMux, cfg config.Config, resolver *account.ContextResolver, service *billing.Service) {
	routes := billingRoutes{cfg: cfg, resolver: resolver, service: service}
	mux.HandleFunc("GET /billing/check/{id}", routes.check)
	mux.HandleFunc("GET /billing/check-discount", routes.checkDiscount)
	mux.HandleFunc("POST /billing/apply-discount", routes.applyDiscount)
	mux.HandleFunc("POST /billing/finish-trial", routes.finishTrial)
	mux.HandleFunc("GET /billing/is-trial-finished", routes.isTrialFinished)
	mux.HandleFunc("POST /billing/embedded", routes.embedded)
	mux.HandleFunc("POST /billing/subscribe", routes.subscribe)
	mux.HandleFunc("GET /billing/portal", routes.portal)
	mux.HandleFunc("GET /billing", routes.current)
	mux.HandleFunc("GET /billing/", routes.current)
	mux.HandleFunc("POST /billing/cancel", routes.cancel)
	mux.HandleFunc("POST /billing/prorate", routes.prorate)
	mux.HandleFunc("POST /billing/lifetime", routes.lifetime)
	mux.HandleFunc("GET /billing/charges", routes.charges)
	mux.HandleFunc("POST /billing/refund-charges", routes.refundCharges)
	mux.HandleFunc("POST /billing/cancel-subscription", routes.cancelSubscription)
	mux.HandleFunc("GET /billing/chatbase-refund/preview", routes.chatbaseRefundPreview)
	mux.HandleFunc("POST /billing/chatbase-refund", routes.chatbaseRefund)
	mux.HandleFunc("POST /billing/add-subscription", routes.addSubscription)
}

func (b billingRoutes) check(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	result, err := b.service.Check(r.Context(), authContext.Organization.ID, r.PathValue("id"))
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) checkDiscount(w http.ResponseWriter, r *http.Request) {
	if _, ok := b.authContext(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, b.service.CheckDiscount(r.Context()))
}

func (b billingRoutes) applyDiscount(w http.ResponseWriter, r *http.Request) {
	if _, ok := b.authContext(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (b billingRoutes) finishTrial(w http.ResponseWriter, r *http.Request) {
	if _, ok := b.authContext(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, b.service.FinishTrial(r.Context()))
}

func (b billingRoutes) isTrialFinished(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, b.service.IsTrialFinished(authContext.Organization.IsTrailing))
}

func (b billingRoutes) embedded(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	var req billing.SubscribeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	result, err := b.service.Embedded(r.Context(), b.checkoutRequest(r, authContext, req))
	if err != nil {
		b.writeStripeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) subscribe(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	var req billing.SubscribeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}

	result, err := b.service.Subscribe(r.Context(), b.checkoutRequest(r, authContext, req))
	if err != nil {
		b.writeStripeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) portal(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	result, err := b.service.Portal(r.Context(), authContext.Organization.ID)
	if err != nil {
		b.writeStripeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) current(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	result, err := b.service.Current(r.Context(), authContext.Organization.ID)
	if err != nil {
		writeTextError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) cancel(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	var req billing.CancelRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeTextError(w, http.StatusBadRequest, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, b.service.Cancel(r.Context(), authContext.Organization.ID, req))
}

func (b billingRoutes) prorate(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	var req billing.SubscribeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := b.service.Prorate(r.Context(), b.checkoutRequest(r, authContext, req))
	if err != nil {
		b.writeStripeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) lifetime(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	var req billing.LifetimeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, b.service.Lifetime(r.Context(), authContext.Organization.ID, req))
}

func (b billingRoutes) charges(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.superAdminContext(w, r)
	if !ok {
		return
	}
	result, err := b.service.Charges(r.Context(), authContext.Organization.ID)
	if err != nil {
		b.writeStripeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) refundCharges(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.superAdminContext(w, r)
	if !ok {
		return
	}
	var req billing.RefundChargesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	result, err := b.service.RefundCharges(r.Context(), authContext.Organization.ID, req)
	if err != nil {
		b.writeStripeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) cancelSubscription(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.superAdminContext(w, r)
	if !ok {
		return
	}
	result, err := b.service.CancelSubscription(r.Context(), authContext.Organization.ID)
	if err != nil {
		b.writeStripeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) chatbaseRefundPreview(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	result, err := b.service.ChatbaseRefundPreview(r.Context(), authContext.Organization.ID)
	if err != nil {
		b.writeStripeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) chatbaseRefund(w http.ResponseWriter, r *http.Request) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return
	}
	result, err := b.service.ChatbaseRefund(r.Context(), authContext.Organization.ID)
	if err != nil {
		b.writeStripeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (b billingRoutes) addSubscription(w http.ResponseWriter, r *http.Request) {
	if _, ok := b.superAdminContext(w, r); !ok {
		return
	}
	var req struct {
		Subscription string `json:"subscription"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeTextError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (b billingRoutes) authContext(w http.ResponseWriter, r *http.Request) (account.AuthContext, bool) {
	authContext, ok := resolveAuthContext(w, r, b.cfg, b.resolver)
	if !ok {
		return account.AuthContext{}, false
	}
	return authContext, true
}

func (b billingRoutes) checkoutRequest(r *http.Request, authContext account.AuthContext, req billing.SubscribeRequest) billing.CheckoutRequest {
	return billing.CheckoutRequest{
		SubscribeRequest: req,
		TrackID:          cookieValue(r, "track"),
		OrganizationID:   authContext.Organization.ID,
		OrganizationName: authContext.Organization.Name,
		AllowTrial:       authContext.Organization.AllowTrial,
		UserID:           authContext.User.ID,
		UserEmail:        authContext.User.Email,
	}
}

func (b billingRoutes) writeStripeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, billing.ErrStripeNotConfigured):
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": billing.ErrStripeNotConfigured.Error()})
	case errors.Is(err, billing.ErrInvalidCheckoutRequest):
		writeTextError(w, http.StatusBadRequest, err)
	default:
		writeTextError(w, http.StatusBadGateway, err)
	}
}

func (b billingRoutes) superAdminContext(w http.ResponseWriter, r *http.Request) (account.AuthContext, bool) {
	authContext, ok := b.authContext(w, r)
	if !ok {
		return account.AuthContext{}, false
	}
	if !authContext.User.IsSuperAdmin {
		writeTextError(w, http.StatusBadRequest, errors.New("Unauthorized"))
		return account.AuthContext{}, false
	}
	return authContext, true
}
