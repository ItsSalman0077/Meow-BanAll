package tg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	Token      string
	BaseURL    string
	HTTPClient *http.Client
}

func NewClient(token string) *Client {
	return &Client{
		Token:   token,
		BaseURL: "https://api.telegram.org/bot" + token,
		HTTPClient: &http.Client{
			Timeout: 45 * time.Second,
		},
	}
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
	ErrorCode   int             `json:"error_code"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

type Chat struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

type Message struct {
	MessageID      int      `json:"message_id"`
	From           *User    `json:"from"`
	Chat           Chat     `json:"chat"`
	Text           string   `json:"text"`
	ReplyToMessage *Message `json:"reply_to_message"`
	NewChatMembers []User   `json:"new_chat_members"`
}

type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

type ChatMemberUpdate struct {
	Chat          Chat       `json:"chat"`
	From          User       `json:"from"`
	NewChatMember ChatMember `json:"new_chat_member"`
}

type ChatMember struct {
	Status             string `json:"status"`
	User               User   `json:"user"`
	CanRestrictMembers bool   `json:"can_restrict_members"`
}

type Update struct {
	UpdateID      int               `json:"update_id"`
	Message       *Message          `json:"message"`
	CallbackQuery *CallbackQuery    `json:"callback_query"`
	ChatMember    *ChatMemberUpdate `json:"chat_member"`
	MyChatMember  *ChatMemberUpdate `json:"my_chat_member"`
}

type InlineButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
	URL          string `json:"url,omitempty"`
}

type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineButton `json:"inline_keyboard"`
}

type ChatPermissions struct {
	CanSendMessages       bool `json:"can_send_messages"`
	CanSendAudios         bool `json:"can_send_audios"`
	CanSendDocuments      bool `json:"can_send_documents"`
	CanSendPhotos         bool `json:"can_send_photos"`
	CanSendVideos         bool `json:"can_send_videos"`
	CanSendVideoNotes     bool `json:"can_send_video_notes"`
	CanSendVoiceNotes     bool `json:"can_send_voice_notes"`
	CanSendPolls          bool `json:"can_send_polls"`
	CanSendOtherMessages  bool `json:"can_send_other_messages"`
	CanAddWebPagePreviews bool `json:"can_add_web_page_previews"`
}

func (c *Client) Call(ctx context.Context, method string, payload any, out any) error {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/"+method, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	var ar apiResponse
	if err := json.Unmarshal(data, &ar); err != nil {
		return fmt.Errorf("%s invalid json: %w", method, err)
	}
	if !ar.OK {
		if ar.ErrorCode == 429 && ar.Parameters.RetryAfter > 0 {
			return FloodWaitError{RetryAfter: ar.Parameters.RetryAfter, Description: ar.Description}
		}
		return fmt.Errorf("%s (%d): %s", method, ar.ErrorCode, ar.Description)
	}
	if out != nil && len(ar.Result) > 0 {
		return json.Unmarshal(ar.Result, out)
	}
	return nil
}

type FloodWaitError struct {
	RetryAfter  int
	Description string
}

func (e FloodWaitError) Error() string {
	return fmt.Sprintf("flood wait %ds: %s", e.RetryAfter, e.Description)
}

func (c *Client) GetMe(ctx context.Context) (User, error) {
	var u User
	err := c.Call(ctx, "getMe", nil, &u)
	return u, err
}

func (c *Client) GetUpdates(ctx context.Context, offset, timeout int) ([]Update, error) {
	var updates []Update
	err := c.Call(ctx, "getUpdates", map[string]any{
		"offset":          offset,
		"timeout":         timeout,
		"allowed_updates": []string{"message", "callback_query", "chat_member", "my_chat_member"},
	}, &updates)
	return updates, err
}

func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, markup *InlineKeyboardMarkup, replyTo int) (Message, error) {
	payload := map[string]any{
		"chat_id":                  chatID,
		"text":                     text,
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	}
	if markup != nil {
		payload["reply_markup"] = markup
	}
	if replyTo > 0 {
		payload["reply_to_message_id"] = replyTo
	}
	var m Message
	err := c.Call(ctx, "sendMessage", payload, &m)
	return m, err
}

func (c *Client) SendPhoto(ctx context.Context, chatID int64, photo, caption string, markup *InlineKeyboardMarkup, replyTo int) (Message, error) {
	return c.SendPhotoWithEffect(ctx, chatID, photo, caption, markup, replyTo, "")
}

func (c *Client) SendPhotoWithEffect(ctx context.Context, chatID int64, photo, caption string, markup *InlineKeyboardMarkup, replyTo int, effectID string) (Message, error) {
	payload := map[string]any{
		"chat_id":    chatID,
		"photo":      photo,
		"caption":    caption,
		"parse_mode": "HTML",
	}
	if markup != nil {
		payload["reply_markup"] = markup
	}
	if replyTo > 0 {
		payload["reply_to_message_id"] = replyTo
	}
	if effectID != "" {
		payload["message_effect_id"] = effectID
	}
	var m Message
	err := c.Call(ctx, "sendPhoto", payload, &m)
	return m, err
}

func (c *Client) EditMessage(ctx context.Context, chatID int64, msgID int, text string, markup *InlineKeyboardMarkup) error {
	payload := map[string]any{
		"chat_id":                  chatID,
		"message_id":               msgID,
		"text":                     text,
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	}
	if markup != nil {
		payload["reply_markup"] = markup
	}
	return c.Call(ctx, "editMessageText", payload, nil)
}

func (c *Client) EditCaption(ctx context.Context, chatID int64, msgID int, caption string, markup *InlineKeyboardMarkup) error {
	payload := map[string]any{
		"chat_id":    chatID,
		"message_id": msgID,
		"caption":    caption,
		"parse_mode": "HTML",
	}
	if markup != nil {
		payload["reply_markup"] = markup
	}
	return c.Call(ctx, "editMessageCaption", payload, nil)
}

func (c *Client) AnswerCallback(ctx context.Context, cbID, text string, alert bool) error {
	return c.Call(ctx, "answerCallbackQuery", map[string]any{
		"callback_query_id": cbID,
		"text":              text,
		"show_alert":        alert,
	}, nil)
}

func (c *Client) GetChatMember(ctx context.Context, chatID, userID int64) (ChatMember, error) {
	var cm ChatMember
	err := c.Call(ctx, "getChatMember", map[string]any{
		"chat_id": chatID,
		"user_id": userID,
	}, &cm)
	return cm, err
}

func (c *Client) GetChatAdministrators(ctx context.Context, chatID int64) ([]ChatMember, error) {
	var admins []ChatMember
	err := c.Call(ctx, "getChatAdministrators", map[string]any{
		"chat_id": chatID,
	}, &admins)
	return admins, err
}

func (c *Client) BanMember(ctx context.Context, chatID, userID int64) error {
	return c.Call(ctx, "banChatMember", map[string]any{
		"chat_id":         chatID,
		"user_id":         userID,
		"revoke_messages": false,
	}, nil)
}

func (c *Client) UnbanMember(ctx context.Context, chatID, userID int64) error {
	return c.Call(ctx, "unbanChatMember", map[string]any{
		"chat_id":        chatID,
		"user_id":        userID,
		"only_if_banned": true,
	}, nil)
}

func (c *Client) RestrictMember(ctx context.Context, chatID, userID int64, perms ChatPermissions) error {
	return c.Call(ctx, "restrictChatMember", map[string]any{
		"chat_id":     chatID,
		"user_id":     userID,
		"permissions": perms,
	}, nil)
}

func (c *Client) UnpinAllMessages(ctx context.Context, chatID int64) error {
	return c.Call(ctx, "unpinAllChatMessages", map[string]any{
		"chat_id": chatID,
	}, nil)
}

func (c *Client) CopyMessage(ctx context.Context, toChatID, fromChatID int64, msgID int) error {
	return c.Call(ctx, "copyMessage", map[string]any{
		"chat_id":      toChatID,
		"from_chat_id": fromChatID,
		"message_id":   msgID,
	}, nil)
}

func (c *Client) ForwardMessage(ctx context.Context, toChatID, fromChatID int64, msgID int) error {
	return c.Call(ctx, "forwardMessage", map[string]any{
		"chat_id":      toChatID,
		"from_chat_id": fromChatID,
		"message_id":   msgID,
	}, nil)
}

func (c *Client) SetMessageReaction(ctx context.Context, chatID int64, msgID int, emoji string, isBig bool) error {
	return c.Call(ctx, "setMessageReaction", map[string]any{
		"chat_id":    chatID,
		"message_id": msgID,
		"reaction": []map[string]any{
			{
				"type":  "emoji",
				"emoji": emoji,
			},
		},
		"is_big": isBig,
	}, nil)
}

func (c *Client) DeleteMessage(ctx context.Context, chatID int64, msgID int) error {
	return c.Call(ctx, "deleteMessage", map[string]any{
		"chat_id":    chatID,
		"message_id": msgID,
	}, nil)
}

type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

func (c *Client) SetMyCommands(ctx context.Context, commands []BotCommand, scope map[string]any) error {
	payload := map[string]any{
		"commands": commands,
	}
	if scope != nil {
		payload["scope"] = scope
	}
	return c.Call(ctx, "setMyCommands", payload, nil)
}
