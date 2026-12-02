package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Transcentive/PhoenixEvent/backend/internal/accounts"
)

// Stations and their spots (16B.2 feature 7): screens 1, 3, 4, S3, S5, D3, D4.

func (h *handlers) eventStations(c *gin.Context) {
	out, err := h.accounts.EventStations(c.Request.Context(), organization(c), account(c).ID, c.Param("id"))
	if h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *handlers) createStation(c *gin.Context) {
	var body accounts.NewStation
	if err := c.ShouldBindJSON(&body); err != nil {
		abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
		return
	}
	st, err := h.accounts.CreateStation(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), body)
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	c.JSON(http.StatusCreated, st)
}

func (h *handlers) station(c *gin.Context) {
	d, err := h.accounts.GetStation(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"))
	if h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, d)
}

func (h *handlers) updateStation(c *gin.Context) {
	var body accounts.NewStation
	if err := c.ShouldBindJSON(&body); err != nil {
		abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
		return
	}
	_, err := h.accounts.UpdateStation(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"), body)
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.station(c)
}

func (h *handlers) appointStationChair(c *gin.Context) {
	var body appointBody
	if err := c.ShouldBindJSON(&body); err != nil {
		abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
		return
	}
	err := h.accounts.AppointStationChair(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"), body.Person)
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.station(c)
}

// addToStation is Assign member (D3) with a person, and Join station with
// none: the signed-in person joins.
func (h *handlers) addToStation(c *gin.Context) {
	var body appointBody
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&body); err != nil {
			abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
			return
		}
	}
	person := body.Person
	if person == "" {
		person = account(c).ID
	}
	err := h.accounts.AddToStation(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"), person)
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.station(c)
}

func (h *handlers) removeFromStation(c *gin.Context) {
	err := h.accounts.RemoveFromStation(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"), c.Param("person"))
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.station(c)
}

func (h *handlers) deleteStation(c *gin.Context) {
	err := h.accounts.DeleteStation(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"))
	if h.refused(c, err) {
		return
	}
	c.Status(http.StatusNoContent)
}

// Joining a station with approval (feature 11; screens 7, 8, 9).

func (h *handlers) getStationApproval(c *gin.Context) {
	a, err := h.accounts.GetStationApproval(c.Request.Context(), organization(c), account(c).ID, c.Param("id"))
	if h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, a)
}

func (h *handlers) setStationApproval(c *gin.Context) {
	var body accounts.NewStationApproval
	if err := c.ShouldBindJSON(&body); err != nil {
		abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
		return
	}
	a, err := h.accounts.SetStationApproval(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), body)
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, a)
}

func (h *handlers) requestToJoin(c *gin.Context) {
	err := h.accounts.RequestToJoin(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"))
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.station(c)
}

func (h *handlers) withdrawRequest(c *gin.Context) {
	err := h.accounts.WithdrawRequest(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"))
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.station(c)
}

func (h *handlers) stationRequests(c *gin.Context) {
	r, err := h.accounts.GetStationRequests(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"))
	if h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, r)
}

func (h *handlers) decideRequest(c *gin.Context) {
	var body struct {
		Approve bool   `json:"approve"`
		Reason  string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
		return
	}
	err := h.accounts.DecideRequest(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"), c.Param("request"), body.Approve, body.Reason)
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.stationRequests(c)
}
