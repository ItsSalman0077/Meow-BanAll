package mtproto

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

type Client struct {
	apiID    int
	apiHash  string
	botToken string

	client *telegram.Client
	api    *tg.Client
	ready  atomic.Bool

	mu           sync.RWMutex
	accessHashes map[int64]int64 // channelID -> accessHash
}

func New(apiID int, apiHash, botToken string) *Client {
	return &Client{
		apiID:        apiID,
		apiHash:      apiHash,
		botToken:     botToken,
		accessHashes: make(map[int64]int64),
	}
}

func (c *Client) Enabled() bool {
	return c != nil && c.apiID > 0 && c.apiHash != "" && c.botToken != ""
}

func (c *Client) Ready() bool {
	return c != nil && c.ready.Load() && c.api != nil
}

func (c *Client) cacheEntities(u tg.UpdatesClass) {
	if u == nil {
		return
	}
	var chans []tg.ChatClass
	switch v := u.(type) {
	case *tg.Updates:
		chans = v.Chats
	case *tg.UpdatesCombined:
		chans = v.Chats
	default:
		return
	}
	c.mu.Lock()
	for _, ch := range chans {
		if chObj, ok := ch.(*tg.Channel); ok && chObj.AccessHash != 0 {
			c.accessHashes[chObj.ID] = chObj.AccessHash
		}
	}
	c.mu.Unlock()
}

// Start connects the MTProto bot client in the background and keeps it alive until ctx ends.
func (c *Client) Start(ctx context.Context) {
	if !c.Enabled() {
		log.Println("MTProto disabled (API_ID / API_HASH not set); using tracked members fallback.")
		return
	}

	c.client = telegram.NewClient(c.apiID, c.apiHash, telegram.Options{
		SessionStorage: &session.StorageMemory{},
		UpdateHandler: telegram.UpdateHandlerFunc(func(_ context.Context, u tg.UpdatesClass) error {
			c.cacheEntities(u)
			return nil
		}),
	})

	go func() {
		err := c.client.Run(ctx, func(runCtx context.Context) error {
			status, err := c.client.Auth().Status(runCtx)
			if err != nil {
				return fmt.Errorf("auth status: %w", err)
			}
			if !status.Authorized {
				if _, err := c.client.Auth().Bot(runCtx, c.botToken); err != nil {
					return fmt.Errorf("bot auth: %w", err)
				}
			}
			c.api = c.client.API()
			c.ready.Store(true)
			log.Println("MTProto bot client connected (full member fetching enabled).")
			<-runCtx.Done()
			return runCtx.Err()
		})
		c.ready.Store(false)
		if err != nil && ctx.Err() == nil {
			log.Printf("MTProto client exited: %v", err)
		}
	}()
}

func (c *Client) resolveInputChannel(ctx context.Context, channelID int64) (*tg.InputChannel, error) {
	c.mu.RLock()
	hash := c.accessHashes[channelID]
	c.mu.RUnlock()

	if hash != 0 {
		return &tg.InputChannel{ChannelID: channelID, AccessHash: hash}, nil
	}

	// Fallback: ask Telegram directly for channel entity (works for groups where bot is a member/admin).
	res, err := c.api.ChannelsGetChannels(ctx, []tg.InputChannelClass{
		&tg.InputChannel{ChannelID: channelID, AccessHash: 0},
	})
	if err != nil {
		return nil, fmt.Errorf("channels.getChannels: %w", err)
	}
	for _, ch := range res.GetChats() {
		if chObj, ok := ch.(*tg.Channel); ok && chObj.ID == channelID && chObj.AccessHash != 0 {
			c.mu.Lock()
			c.accessHashes[channelID] = chObj.AccessHash
			c.mu.Unlock()
			return &tg.InputChannel{ChannelID: channelID, AccessHash: chObj.AccessHash}, nil
		}
	}
	return &tg.InputChannel{ChannelID: channelID, AccessHash: 0}, nil
}

// FetchParticipants returns all user IDs in a group/supergroup for the given filter:
// "recent" (all members), "kicked" (banned users), or "banned" (restricted/muted users).
func (c *Client) FetchParticipants(ctx context.Context, chatID int64, filter string) ([]int64, error) {
	if !c.Ready() {
		return nil, fmt.Errorf("mtproto client not ready")
	}

	// Supergroup / channel ID format: -100XXXXXXXXXX
	if chatID <= -1000000000000 {
		channelID := -(chatID + 1000000000000)
		inCh, err := c.resolveInputChannel(ctx, channelID)
		if err != nil {
			return nil, err
		}

		var partFilter tg.ChannelParticipantsFilterClass
		switch filter {
		case "kicked":
			partFilter = &tg.ChannelParticipantsKicked{}
		case "banned":
			partFilter = &tg.ChannelParticipantsBanned{}
		default:
			partFilter = &tg.ChannelParticipantsRecent{}
		}

		seen := make(map[int64]bool)
		out := make([]int64, 0, 200)
		offset := 0
		const limit = 200

		for offset < 10000 {
			reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			res, err := c.api.ChannelsGetParticipants(reqCtx, &tg.ChannelsGetParticipantsRequest{
				Channel: inCh,
				Filter:  partFilter,
				Offset:  offset,
				Limit:   limit,
			})
			cancel()
			if err != nil {
				return out, fmt.Errorf("channels.getParticipants(offset=%d): %w", offset, err)
			}

			slice, ok := res.(*tg.ChannelsChannelParticipants)
			if !ok || len(slice.Participants) == 0 {
				break
			}

			for _, p := range slice.Participants {
				var uid int64
				switch pt := p.(type) {
				case *tg.ChannelParticipant:
					uid = pt.UserID
				case *tg.ChannelParticipantSelf:
					uid = pt.UserID
				case *tg.ChannelParticipantCreator:
					uid = pt.UserID
				case *tg.ChannelParticipantAdmin:
					uid = pt.UserID
				case *tg.ChannelParticipantBanned:
					if peer, ok := pt.Peer.(*tg.PeerUser); ok {
						uid = peer.UserID
					}
				case *tg.ChannelParticipantLeft:
					if peer, ok := pt.Peer.(*tg.PeerUser); ok {
						uid = peer.UserID
					}
				}
				if uid != 0 && !seen[uid] {
					seen[uid] = true
					out = append(out, uid)
				}
			}

			if len(slice.Participants) < limit {
				break
			}
			offset += len(slice.Participants)
		}
		return out, nil
	}

	// Basic group ID format: -XXXXXXXXXX
	if chatID < 0 && filter == "recent" {
		reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		res, err := c.api.MessagesGetFullChat(reqCtx, -chatID)
		cancel()
		if err != nil {
			return nil, fmt.Errorf("messages.getFullChat: %w", err)
		}
		full, ok := res.FullChat.(*tg.ChatFull)
		if !ok {
			return nil, fmt.Errorf("unexpected full chat type")
		}
		parts, ok := full.Participants.(*tg.ChatParticipants)
		if !ok {
			return nil, nil
		}
		seen := make(map[int64]bool)
		out := make([]int64, 0, len(parts.Participants))
		for _, p := range parts.Participants {
			var uid int64
			switch pt := p.(type) {
			case *tg.ChatParticipant:
				uid = pt.UserID
			case *tg.ChatParticipantCreator:
				uid = pt.UserID
			case *tg.ChatParticipantAdmin:
				uid = pt.UserID
			}
			if uid != 0 && !seen[uid] {
				seen[uid] = true
				out = append(out, uid)
			}
		}
		return out, nil
	}

	return nil, nil
}
