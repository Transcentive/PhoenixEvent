package server

import (
	"net/http"

	"github.com/gin-gonic/gin"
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
