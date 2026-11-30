package server

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Transcentive/PhoenixEvent/backend/internal/accounts"
)

// Register for event (16B.2 feature 6): screens 1, 2, 6, S4 and the Event
// participants list.

func (h *handlers) registration(c *gin.Context) {
	st, err := h.accounts.Registration(c.Request.Context(), organization(c), account(c).ID, c.Param("id"))
	if h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, st)
}

func (h *handlers) registerForEvent(c *gin.Context) {
	err := h.accounts.RegisterForEvent(c.Request.Context(), organization(c), account(c).ID, c.Param("id"))
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.registration(c)
}

func (h *handlers) cancelRegistration(c *gin.Context) {
	err := h.accounts.CancelRegistration(c.Request.Context(), organization(c), account(c).ID, c.Param("id"))
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.registration(c)
}

func (h *handlers) approvalQueue(c *gin.Context) {
	q, err := h.accounts.ApprovalQueue(c.Request.Context(), organization(c), account(c).ID, c.Param("id"))
	if h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, q)
}

func (h *handlers) decideRegistration(c *gin.Context) {
	var body struct {
		Approve *bool `json:"approve"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || body.Approve == nil {
		abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
		return
	}
	err := h.accounts.DecideRegistration(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("registration"), *body.Approve)
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.approvalQueue(c)
}

func (h *handlers) myRegistrations(c *gin.Context) {
	list, err := h.accounts.MyRegistrations(c.Request.Context(), organization(c), account(c).ID)
	if err != nil {
		h.internal(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"registrations": list})
}

func (h *handlers) eventParticipants(c *gin.Context) {
	p, err := h.accounts.EventParticipants(c.Request.Context(), organization(c), account(c).ID, c.Param("id"))
	if h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, p)
}

// Invitations (4A.11; D6).

func (h *handlers) invitationOptions(c *gin.Context) {
	o, err := h.accounts.InvitationOptions(c.Request.Context(), organization(c), account(c).ID)
	if err != nil {
		h.internal(c, err)
		return
	}
	c.JSON(http.StatusOK, o)
}

func (h *handlers) sendInvitation(c *gin.Context) {
	var body accounts.NewInvitation
	if err := c.ShouldBindJSON(&body); err != nil {
		abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
		return
	}
	err := h.accounts.SendInvitation(c.Request.Context(), organization(c), account(c).ID, body)
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	c.Status(http.StatusNoContent)
}

// getInvitation is open without signing in, so an invitee with no account
// learns what they are invited to.
func (h *handlers) getInvitation(c *gin.Context) {
	inv, err := h.accounts.GetInvitation(c.Request.Context(), organization(c), c.Query("token"))
	if errors.Is(err, accounts.ErrNotFound) {
		abort(c, http.StatusNotFound, "link_invalid", "This invitation link does not work.")
		return
	}
	if err != nil {
		h.internal(c, err)
		return
	}
	c.JSON(http.StatusOK, inv)
}

func (h *handlers) acceptInvitation(c *gin.Context) {
	var body struct {
		Token string `json:"token"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
		return
	}
	inv, err := h.accounts.AcceptInvitation(c.Request.Context(), organization(c), account(c).ID, body.Token)
	if errors.Is(err, accounts.ErrNotFound) {
		abort(c, http.StatusNotFound, "link_invalid", "This invitation link does not work.")
		return
	}
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, inv)
}

// setTheme is C5, Theme (feature 9).
func (h *handlers) setTheme(c *gin.Context) {
	var body struct {
		Theme string `json:"theme"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
		return
	}
	org := organization(c)
	err := h.accounts.SetTheme(c.Request.Context(), org, account(c).ID, body.Theme)
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"theme": org.Theme})
}
