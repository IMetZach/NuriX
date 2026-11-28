package xmppclient

import (
	"context"
	"fmt"

	"mellium.im/xmpp/history"
	"mellium.im/xmpp/jid"
	"mellium.im/xmpp/stanza"
)

// FetchHistory loads the latest MAM page for a 1:1 conversation or MUC archive.
func (c *Client) FetchHistory(ctx context.Context, withJID string) error {
	c.mu.Lock()
	if c.mamOldest == nil {
		c.mamOldest = make(map[string]string)
	}
	if c.mamComplete == nil {
		c.mamComplete = make(map[string]bool)
	}
	delete(c.mamOldest, withJID)
	delete(c.mamComplete, withJID)
	c.mu.Unlock()
	return c.fetchHistoryPage(ctx, withJID, false)
}

// mamQuery collects the results of one archive query. The stanza tap fills
// it, because results arrive on the stream before the IQ reply.
type mamQuery struct {
	archive string
	results []parsedMessage
}

// collectMAM keeps an archive result that belongs to a query this client sent.
func (c *Client) collectMAM(p parsedMessage) {
	c.mamMu.Lock()
	defer c.mamMu.Unlock()
	q := c.mamPending[p.ResultQuery]
	if q == nil || p.Forwarded == nil {
		return
	}
	from := bareString(p.Msg.From)
	if from != "" && from != q.archive {
		return
	}
	q.results = append(q.results, p)
}

// fetchHistoryPage runs one MAM page and updates RSM cursors.
func (c *Client) fetchHistoryPage(ctx context.Context, withJID string, more bool) error {
	c.mu.Lock()
	session := c.session
	domain := c.jid.Bare()
	_, isRoom := c.rooms[withJID]
	oldest := c.mamOldest[withJID]
	complete := c.mamComplete[withJID]
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	if more && complete {
		return fmt.Errorf("archive complete for %s", withJID)
	}
	if more && oldest == "" {
		return fmt.Errorf("fetch history first")
	}
	with, err := jid.Parse(withJID)
	if err != nil {
		return err
	}
	archive := domain
	q := history.Query{ID: randomID(), With: with.Bare(), Limit: 50, Last: true}
	if isRoom {
		archive = with.Bare()
		q = history.Query{ID: randomID(), Limit: 50, Last: true}
	}
	if more {
		q.PageID = oldest
	}
	c.mamMu.Lock()
	if c.mamPending == nil {
		c.mamPending = map[string]*mamQuery{}
	}
	c.mamPending[q.ID] = &mamQuery{archive: archive.String()}
	c.mamMu.Unlock()
	res, err := history.FetchIQ(ctx, q, stanza.IQ{To: archive}, session)
	c.mamMu.Lock()
	pending := c.mamPending[q.ID]
	delete(c.mamPending, q.ID)
	c.mamMu.Unlock()
	if err != nil {
		return err
	}
	count := 0
	for _, p := range pending.results {
		c.handleInbound(*p.Forwarded, inbound{history: true, archiveID: p.ResultID})
		count++
	}
	c.mu.Lock()
	if c.mamOldest == nil {
		c.mamOldest = make(map[string]string)
	}
	if c.mamComplete == nil {
		c.mamComplete = make(map[string]bool)
	}
	key := with.Bare().String()
	if res.Set.First.ID != "" {
		c.mamOldest[key] = res.Set.First.ID
	}
	c.mamComplete[key] = res.Complete
	done := res.Complete
	c.mu.Unlock()
	msg := fmt.Sprintf("history: %d messages", count)
	if more {
		msg = fmt.Sprintf("history more: %d messages", count)
	}
	if done {
		msg += " (complete)"
	}
	c.emit(Event{Type: EventStatus, Message: msg})
	return nil
}

// Backfill loads the newest archive page the first time, then one older page
// on each later call.
func (c *Client) Backfill(ctx context.Context, withJID string) error {
	c.mu.Lock()
	cursor := c.mamOldest[withJID]
	c.mu.Unlock()
	if cursor == "" {
		return c.FetchHistory(ctx, withJID)
	}
	return c.FetchMoreHistory(ctx, withJID)
}

// FetchMoreHistory loads the next older MAM page for a conversation.
func (c *Client) FetchMoreHistory(ctx context.Context, withJID string) error {
	return c.fetchHistoryPage(ctx, withJID, true)
}
