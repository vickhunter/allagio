package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"affilio-api/internal/database"
	"affilio-api/internal/orp"

	"github.com/gin-gonic/gin"
)

// permissionSteps maps the names on the permissions screen to stored steps.
var permissionSteps = map[string]string{
	"match":       database.StepOfferMatch,
	"list":        database.StepList,
	"propose":     database.StepPropose,
	"counter":     database.StepCounter,
	"accept":      database.StepAccept,
	"publish":     database.StepPlacementPublish,
	"link_change": database.StepLinkChange,
	"pay":         database.StepPayout,
	"share":       database.StepShare,
	"stop":        database.StepRevoke,
}

type permissionsView struct {
	Steps       map[string]string `json:"steps"`
	MaxPerDeal  *orp.Money        `json:"max_per_deal"`
	MaxPerMonth *orp.Money        `json:"max_per_month"`
	AskAbove    *orp.Money        `json:"ask_above"`
	MinPrice    *orp.Money        `json:"min_price"`
}

type agentPermissionsView struct {
	ID        string          `json:"id"`
	OwnerID   string          `json:"owner_id"`
	Name      string          `json:"name"`
	Kind      string          `json:"kind"`
	ExpiresAt string          `json:"expires_at"`
	Own       permissionsView `json:"own"`
	Effective permissionsView `json:"effective"`
}

func limitsView(steps map[string]string, l database.PermissionLimits) permissionsView {
	money := func(amount *int64) *orp.Money {
		if amount == nil {
			return nil
		}
		return &orp.Money{AmountMinor: *amount, Currency: l.Currency}
	}
	return permissionsView{
		Steps: steps, MaxPerDeal: money(l.MaxPerDealMinor), MaxPerMonth: money(l.MaxPerMonthMinor),
		AskAbove: money(l.AskAboveMinor), MinPrice: money(l.MinPriceMinor),
	}
}

func generalView(modes database.StepModes, l database.PermissionLimits) permissionsView {
	steps := make(map[string]string, len(permissionSteps))
	for name, step := range permissionSteps {
		steps[name] = modes.Get(step)
	}
	return limitsView(steps, l)
}

func ownView(own database.AgentPermissions) permissionsView {
	steps := map[string]string{}
	for name, step := range permissionSteps {
		if mode := own.Steps[step]; mode != "" {
			steps[name] = mode
		}
	}
	return limitsView(steps, own.Limits)
}

func (h *HostedHandler) agentView(c *gin.Context, agent database.OwnerAgent) (agentPermissionsView, error) {
	own, err := h.DB.AgentPermissions(c.Request.Context(), agent.OwnerID, agent.ID)
	if err != nil {
		return agentPermissionsView{}, err
	}
	effective, err := h.DB.LoadPermissions(c.Request.Context(), agent.OwnerID, agent.ID)
	if err != nil {
		return agentPermissionsView{}, err
	}
	return agentPermissionsView{
		ID: agent.ID, OwnerID: agent.OwnerID, Name: agent.Name, Kind: agent.Kind, ExpiresAt: orp.Stamp(agent.ExpiresAt),
		Own: ownView(own), Effective: generalView(effective.Modes, effective.Limits),
	}, nil
}

func (h *HostedHandler) getPermissions(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	o, ctx := ownerFrom(c), c.Request.Context()
	modes, err := h.DB.LoadStepModes(ctx, o.ID, o.SiteID)
	if err != nil {
		permissionsUnavailable(c)
		return
	}
	limits, paused, err := h.DB.GeneralPermissions(ctx, o.ID)
	if err != nil {
		permissionsUnavailable(c)
		return
	}
	agents, err := h.DB.OwnerAgents(ctx, o.ID)
	if err != nil {
		permissionsUnavailable(c)
		return
	}
	views := make([]agentPermissionsView, 0, len(agents))
	for _, agent := range agents {
		view, err := h.agentView(c, agent)
		if err != nil {
			permissionsUnavailable(c)
			return
		}
		views = append(views, view)
	}
	c.JSON(http.StatusOK, gin.H{"general": generalView(modes, limits), "paused": paused, "agents": views})
}

func (h *HostedHandler) putPermissions(c *gin.Context) {
	patch, ok := readPermissionPatch(c)
	if !ok {
		return
	}
	o, ctx := ownerFrom(c), c.Request.Context()
	modes, err := h.DB.LoadStepModes(ctx, o.ID, o.SiteID)
	if err != nil {
		permissionsUnavailable(c)
		return
	}
	limits, _, err := h.DB.GeneralPermissions(ctx, o.ID)
	if err != nil {
		permissionsUnavailable(c)
		return
	}
	for step, mode := range patch.steps {
		if mode == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "a general step is auto, ask, or off"})
			return
		}
		modes.Set(step, mode)
	}
	if limits, err = patch.apply(limits); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err = h.DB.SaveGeneralPermissions(ctx, o.ID, modes, limits); err != nil {
		permissionsUnavailable(c)
		return
	}
	h.getPermissions(c)
}

func (h *HostedHandler) putAgentsPaused(c *gin.Context) {
	var body struct {
		Paused *bool `json:"paused"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Paused == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "paused is true or false"})
		return
	}
	if err := h.DB.SetAgentsPaused(c.Request.Context(), ownerFrom(c).ID, *body.Paused); err != nil {
		permissionsUnavailable(c)
		return
	}
	h.getPermissions(c)
}

func (h *HostedHandler) ownedAgent(c *gin.Context) (database.OwnerAgent, bool) {
	agents, err := h.DB.OwnerAgents(c.Request.Context(), ownerFrom(c).ID)
	if err != nil {
		permissionsUnavailable(c)
		return database.OwnerAgent{}, false
	}
	for _, agent := range agents {
		if agent.ID == c.Param("id") {
			return agent, true
		}
	}
	c.JSON(http.StatusNotFound, gin.H{"error": "no such connected agent"})
	return database.OwnerAgent{}, false
}

func (h *HostedHandler) disconnectAgent(c *gin.Context) { h.changeAgentAccess(c, h.DB.DisconnectAgent) }

func (h *HostedHandler) reconnectAgent(c *gin.Context) { h.changeAgentAccess(c, h.DB.ReconnectAgent) }

func (h *HostedHandler) changeAgentAccess(c *gin.Context, change func(context.Context, string, string) (bool, error)) {
	if !uuidPattern.MatchString(c.Param("id")) {
		c.JSON(http.StatusNotFound, gin.H{"error": "no such connected agent"})
		return
	}
	done, err := change(c.Request.Context(), ownerFrom(c).ID, c.Param("id"))
	if err != nil {
		permissionsUnavailable(c)
		return
	}
	if !done {
		c.JSON(http.StatusNotFound, gin.H{"error": "no such connected agent"})
		return
	}
	h.getPermissions(c)
}

func (h *HostedHandler) writeAgentPermissions(c *gin.Context, agent database.OwnerAgent) {
	view, err := h.agentView(c, agent)
	if err != nil {
		permissionsUnavailable(c)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, view)
}

func (h *HostedHandler) getAgentPermissions(c *gin.Context) {
	if agent, ok := h.ownedAgent(c); ok {
		h.writeAgentPermissions(c, agent)
	}
}

func (h *HostedHandler) putAgentPermissions(c *gin.Context) {
	agent, ok := h.ownedAgent(c)
	if !ok {
		return
	}
	patch, ok := readPermissionPatch(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	own, err := h.DB.AgentPermissions(ctx, agent.OwnerID, agent.ID)
	if err != nil {
		permissionsUnavailable(c)
		return
	}
	for step, mode := range patch.steps {
		if mode == "" {
			delete(own.Steps, step)
			continue
		}
		own.Steps[step] = mode
	}
	if own.Limits, err = patch.apply(own.Limits); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err = h.DB.SaveAgentPermissions(ctx, agent.OwnerID, agent.ID, own); err != nil {
		permissionsUnavailable(c)
		return
	}
	h.writeAgentPermissions(c, agent)
}

// permissionPatch holds only the fields a request names. An empty step and a
// nil amount clear the stored value.
type permissionPatch struct {
	steps  map[string]string
	limits map[string]*orp.Money
}

func readPermissionPatch(c *gin.Context) (permissionPatch, bool) {
	patch := permissionPatch{steps: map[string]string{}, limits: map[string]*orp.Money{}}
	refuse := func(message string) (permissionPatch, bool) {
		c.JSON(http.StatusBadRequest, gin.H{"error": message})
		return patch, false
	}
	var body map[string]json.RawMessage
	if err := c.ShouldBindJSON(&body); err != nil || len(body) == 0 {
		return refuse("invalid permissions")
	}
	for name, raw := range body {
		switch name {
		case "steps":
			var steps map[string]*string
			if json.Unmarshal(raw, &steps) != nil {
				return refuse("steps maps a step to auto, ask, or off")
			}
			for key, mode := range steps {
				step, known := permissionSteps[key]
				if !known || (mode != nil && !database.ValidStepMode(*mode)) {
					return refuse("steps maps a step to auto, ask, or off")
				}
				patch.steps[step] = ""
				if mode != nil {
					patch.steps[step] = *mode
				}
			}
		case "max_per_deal", "max_per_month", "ask_above", "min_price":
			var amount *orp.Money
			if json.Unmarshal(raw, &amount) != nil || (amount != nil && (amount.AmountMinor < 0 || !standingCurrency.MatchString(amount.Currency))) {
				return refuse(name + " is an amount in minor units and a currency code, or null")
			}
			patch.limits[name] = amount
		default:
			return refuse("unknown permission " + name)
		}
	}
	return patch, true
}

func (p permissionPatch) apply(l database.PermissionLimits) (database.PermissionLimits, error) {
	fields := map[string]**int64{
		"max_per_deal": &l.MaxPerDealMinor, "max_per_month": &l.MaxPerMonthMinor,
		"ask_above": &l.AskAboveMinor, "min_price": &l.MinPriceMinor,
	}
	for name := range p.limits {
		*fields[name] = nil
	}
	if !l.Set() {
		l.Currency = ""
	}
	for name, amount := range p.limits {
		if amount == nil {
			continue
		}
		if l.Currency != "" && l.Currency != amount.Currency {
			return l, errors.New("all amounts use one currency")
		}
		l.Currency = amount.Currency
		minor := amount.AmountMinor
		*fields[name] = &minor
	}
	return l, nil
}

func permissionsUnavailable(c *gin.Context) {
	c.JSON(http.StatusInternalServerError, gin.H{"error": "permissions unavailable"})
}
