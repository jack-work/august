package sdk

import (
	"cmp"
	"context"
	"time"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/figaro"
)

type (
	Order    = august.Order
	Finding  = august.Finding
	Closing  = august.Closing
	Edit     = august.Edit
	Filter   = august.Filter
	View     = august.View
	Listing  = august.Listing
	Report   = august.Report
	Moved    = august.Moved
	Delivery = august.Delivery
	Break    = august.Break
	Refused  = august.Refused
)

var (
	ErrNoForm  = august.ErrNoForm
	ErrNoIssue = august.ErrNoIssue
	ErrMoved   = august.ErrMoved
	ErrInput   = august.ErrInput
	ErrSecret  = august.ErrSecret
)

type Options struct {
	Socket string
	Person string
	As     string
}

type Client struct {
	desk *august.Desk
}

func Open(o Options) (*Client, error) {
	spec, err := august.Load()
	if err != nil {
		return nil, err
	}
	return &Client{&august.Desk{
		Spec:  spec,
		Forms: &figaro.Forms{Socket: cmp.Or(o.Socket, figaro.Socket()), Person: o.Person},
		Now:   time.Now,
		NewID: august.RandomID,
		As:    o.As,
	}}, nil
}

func (c *Client) New(ctx context.Context, o Order) (ref string, err error) {
	return c.desk.New(ctx, o)
}

func (c *Client) Praxis(ctx context.Context, ref string, f Finding, items []Order) (string, error) {
	return c.desk.Praxis(ctx, ref, f, items)
}

func (c *Client) Claim(ctx context.Context, ref string, term time.Duration) (string, error) {
	hours := int(term / time.Hour)
	if term > 0 && hours == 0 {
		hours = 1
	}
	return c.desk.Claim(ctx, ref, hours)
}

func (c *Client) GiveUp(ctx context.Context, ref, why string) (string, error) {
	return c.desk.GiveUp(ctx, ref, why)
}

func (c *Client) Review(ctx context.Context, ref, proof, value, comment string) (string, error) {
	return c.desk.Review(ctx, ref, proof, value, comment)
}

func (c *Client) SendBack(ctx context.Context, ref, why string) (string, error) {
	return c.desk.SendBack(ctx, ref, why)
}

func (c *Client) Move(ctx context.Context, ref, under string) (Moved, error) {
	return c.desk.Move(ctx, ref, under)
}

func (c *Client) Deliver(ctx context.Context, ref string) (Delivery, error) {
	return c.desk.Deliver(ctx, ref)
}

func (c *Client) Comment(ctx context.Context, ref, text string) (string, error) {
	return c.desk.Comment(ctx, ref, text)
}

func (c *Client) Edit(ctx context.Context, ref string, e Edit) (string, error) {
	return c.desk.Edit(ctx, ref, e)
}

func (c *Client) Close(ctx context.Context, ref string, cl Closing) (string, error) {
	return c.desk.Close(ctx, ref, cl)
}

func (c *Client) Reopen(ctx context.Context, ref, why string) (string, error) {
	return c.desk.Reopen(ctx, ref, why)
}

func (c *Client) Show(ctx context.Context, ref string) (View, error) { return c.desk.Show(ctx, ref) }

func (c *Client) List(ctx context.Context, f Filter) (Listing, error) {
	f.Standing = cmp.Or(f.Standing, "open")
	return c.desk.List(ctx, f)
}

func (c *Client) Validate(ctx context.Context, refs ...string) (Report, error) {
	return c.desk.Validate(ctx, refs)
}

func (c *Client) Behind() []error {
	behind := c.desk.Behind
	c.desk.Behind = nil
	return behind
}
