package xmppclient

import (
	"context"
	"fmt"

	"mellium.im/xmpp/bookmarks"
	"mellium.im/xmpp/jid"
)

// Bookmark is a PEP conference bookmark.
type Bookmark struct {
	JID      string
	Name     string
	Nick     string
	Autojoin bool
}

// FetchBookmarks loads PEP native bookmarks.
func (c *Client) FetchBookmarks(ctx context.Context) ([]Bookmark, error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return nil, fmt.Errorf("not connected")
	}
	iter := bookmarks.Fetch(ctx, session)
	defer iter.Close()
	var out []Bookmark
	for iter.Next() {
		ch := iter.Bookmark()
		out = append(out, Bookmark{
			JID:      ch.JID.Bare().String(),
			Name:     ch.Name,
			Nick:     ch.Nick,
			Autojoin: ch.Autojoin,
		})
	}
	if err := iter.Err(); err != nil {
		return out, err
	}
	return out, nil
}

// PublishBookmark stores or updates a conference bookmark.
func (c *Client) PublishBookmark(ctx context.Context, roomJID, name, nick string, autojoin bool) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	j, err := jid.Parse(roomJID)
	if err != nil {
		return err
	}
	if name == "" {
		name = j.Bare().String()
	}
	if nick == "" {
		nick = c.jid.Localpart()
	}
	return bookmarks.Publish(ctx, session, bookmarks.Channel{
		JID: j.Bare(), Name: name, Nick: nick, Autojoin: autojoin,
	})
}

// DeleteBookmark removes a conference bookmark.
func (c *Client) DeleteBookmark(ctx context.Context, roomJID string) error {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session == nil {
		return fmt.Errorf("not connected")
	}
	j, err := jid.Parse(roomJID)
	if err != nil {
		return err
	}
	return bookmarks.Delete(ctx, session, j.Bare())
}

// AutoJoinBookmarks joins all bookmarked rooms with autojoin=true.
func (c *Client) AutoJoinBookmarks(ctx context.Context) {
	list, err := c.FetchBookmarks(ctx)
	if err != nil {
		c.log.Warn("bookmarks fetch", "err", err)
		c.emit(Event{Type: EventStatus, Message: "bookmarks unavailable"})
		return
	}
	infos := make([]BookmarkInfo, 0, len(list))
	for _, b := range list {
		infos = append(infos, BookmarkInfo{
			JID: b.JID, Name: b.Name, Nick: b.Nick, Autojoin: b.Autojoin,
		})
	}
	c.emit(Event{Type: EventBookmarks, Bookmarks: infos, Message: fmt.Sprintf("%d bookmarks", len(list))})
	for _, b := range list {
		if !b.Autojoin {
			continue
		}
		if err := c.JoinRoom(ctx, b.JID, b.Nick); err != nil {
			c.log.Warn("autojoin", "room", b.JID, "err", err)
			continue
		}
	}
}
