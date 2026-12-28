package dav

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/stubbedev/lys/lib/mediatype"
)

// scheduleType is a calendar as it is sent to an outbox.
const scheduleType = mediatype.Calendar + "; charset=utf-8"

// utcTime is a moment as CalDAV writes it.
const utcTime = "20060102T150405Z"

// FreeBusy asks the calendar at u when its owner is busy between from
// and to (RFC 4791 section 7.10). The answer is a calendar that holds a
// VFREEBUSY.
func (c *Client) FreeBusy(ctx context.Context, u *url.URL, from, to time.Time) ([]byte, error) {
	span := Node(ElemTimeRange)
	span.Attrs = []xml.Attr{
		{Name: xml.Name{Local: "start"}, Value: from.UTC().Format(utcTime)},
		{Name: xml.Name{Local: "end"}, Value: to.UTC().Format(utcTime)},
	}
	r, err := xmlRequest(MethodReport, u, Node(ElemFreeBusy, span))
	if err != nil {
		return nil, err
	}
	r.Header.Set(HeaderDepth, "1")
	r.Accept = []int{http.StatusOK}
	var out []byte
	err = c.exchange(ctx, r, func(resp *http.Response) error {
		out, err = io.ReadAll(resp.Body)
		return err
	})
	return out, err
}

// Delivery is what became of a message to one recipient.
type Delivery struct {
	// Recipient is the address, such as mailto:ada@example.org.
	Recipient string
	// Status is the request status of RFC 5545 section 3.8.8.3, such as
	// 2.0;Success.
	Status string
	// Data is the calendar the server answers a free-busy request with.
	Data []byte
}

// Schedule posts message, a calendar with a METHOD, to the user's outbox,
// and the server delivers it to the attendees it names (RFC 6638 section
// 5). An event with attendees needs no post: a server that schedules
// sends the invitations when the event is written.
func (c *Client) Schedule(ctx context.Context, outbox *url.URL, message []byte) ([]Delivery, error) {
	var out []Delivery
	err := c.exchange(ctx, Request{
		Method: http.MethodPost, URL: outbox, Header: http.Header{"Content-Type": {scheduleType}},
		Body: bytes.NewReader(message), Accept: []int{http.StatusOK},
	}, func(resp *http.Response) error {
		root, err := Decode(resp.Body, ElemScheduleAnswer)
		if err != nil {
			return err
		}
		for r := range root.All(ElemScheduleResponse) {
			recipient, _ := r.Child(ElemRecipient)
			href, _ := recipient.Child(ElemHref)
			status, _ := r.Child(ElemRequestStatus)
			data, _ := r.Child(PropCalendarData)
			out = append(out, Delivery{Recipient: href.Trimmed(), Status: status.Trimmed(), Data: []byte(data.Text)})
		}
		return nil
	})
	return out, err
}
