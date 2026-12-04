package server

import (
	"errors"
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

// resignStationChair: the Station Chair resigns the seat and keeps the spot
// (5D.3).
func (h *handlers) resignStationChair(c *gin.Context) {
	err := h.accounts.ResignSeat(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), accounts.SeatStation, c.Param("station"))
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.station(c)
}

// vacateStationChair is D2, Replace chair, for a Station Chair (5D.3): it
// records why the chair leaves and opens the seat.
func (h *handlers) vacateStationChair(c *gin.Context) {
	var body struct {
		Why string `json:"why"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		abort(c, http.StatusBadRequest, "bad_request", "The form did not arrive. Try again.")
		return
	}
	err := h.accounts.VacateStationChair(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"), body.Why)
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	h.station(c)
}

// succession is the vacant seat: offers, volunteers and the vote.
func (h *handlers) succession(c *gin.Context) {
	out, err := h.accounts.GetSuccession(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"))
	if h.refused(c, err) {
		return
	}
	c.JSON(http.StatusOK, out)
}

// successionAction runs one action on the vacant seat, then answers with
// the seat as it stands, or 204 once it is filled.
func (h *handlers) successionAction(act func(c *gin.Context, person string) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Person string `json:"person"`
		}
		_ = c.ShouldBindJSON(&body)
		if err := act(c, body.Person); h.fieldErrors(c, err) || h.refused(c, err) {
			return
		}
		out, err := h.accounts.GetSuccession(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), c.Param("station"))
		if errors.Is(err, accounts.ErrNotFound) {
			c.Status(http.StatusNoContent)
			return
		}
		if h.refused(c, err) {
			return
		}
		c.JSON(http.StatusOK, out)
	}
}

func (h *handlers) successionRoutes(r gin.IRoutes) {
	base := "/events/:id/stations/:station/succession"
	a := h.accounts
	ids := func(c *gin.Context) (string, string, string) { return account(c).ID, c.Param("id"), c.Param("station") }
	r.GET(base, h.succession)
	r.POST(base+"/offer", h.successionAction(func(c *gin.Context, p string) error {
		me, e, st := ids(c)
		return a.OfferStationChair(c.Request.Context(), organization(c), me, e, st, p)
	}))
	r.DELETE(base+"/offer", h.successionAction(func(c *gin.Context, _ string) error {
		me, e, st := ids(c)
		return a.WithdrawChairOffer(c.Request.Context(), organization(c), me, e, st)
	}))
	r.POST(base+"/accept", h.successionAction(func(c *gin.Context, _ string) error {
		me, e, st := ids(c)
		return a.AnswerChairOffer(c.Request.Context(), organization(c), me, e, st, true)
	}))
	r.POST(base+"/decline", h.successionAction(func(c *gin.Context, _ string) error {
		me, e, st := ids(c)
		return a.AnswerChairOffer(c.Request.Context(), organization(c), me, e, st, false)
	}))
	r.POST(base+"/volunteer", h.successionAction(func(c *gin.Context, _ string) error {
		me, e, st := ids(c)
		return a.VolunteerForChair(c.Request.Context(), organization(c), me, e, st)
	}))
	r.DELETE(base+"/volunteer", h.successionAction(func(c *gin.Context, _ string) error {
		me, e, st := ids(c)
		return a.WithdrawVolunteer(c.Request.Context(), organization(c), me, e, st)
	}))
	r.POST(base+"/appoint-volunteer", h.successionAction(func(c *gin.Context, p string) error {
		me, e, st := ids(c)
		return a.AppointVolunteer(c.Request.Context(), organization(c), me, e, st, p)
	}))
	r.POST(base+"/record-election", h.successionAction(func(c *gin.Context, p string) error {
		me, e, st := ids(c)
		return a.RecordElection(c.Request.Context(), organization(c), me, e, st, p)
	}))
	r.POST(base+"/vote", h.successionAction(func(c *gin.Context, _ string) error {
		me, e, st := ids(c)
		return a.StartVote(c.Request.Context(), organization(c), me, e, st)
	}))
	r.PUT(base+"/vote", h.successionAction(func(c *gin.Context, p string) error {
		me, e, st := ids(c)
		return a.CastVote(c.Request.Context(), organization(c), me, e, st, p)
	}))
	r.POST(base+"/vote/close", h.successionAction(func(c *gin.Context, _ string) error {
		me, e, st := ids(c)
		_, err := a.CloseVote(c.Request.Context(), organization(c), me, e, st)
		return err
	}))
}

// resignBoardSeat: a Board Member or the Event Administrator resigns their
// seat on the event board and stays a participant (5D.3).
func (h *handlers) resignBoardSeat(c *gin.Context) {
	err := h.accounts.ResignSeat(c.Request.Context(), organization(c), account(c).ID, c.Param("id"), accounts.SeatBoard, "")
	if h.fieldErrors(c, err) || h.refused(c, err) {
		return
	}
	c.Status(http.StatusNoContent)
}
