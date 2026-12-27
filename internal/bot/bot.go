package bot

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log"
	"math/rand"
	"runtime"
	"strings"
	"sync"
	"time"

	"meow-banall-go/internal/config"
	"meow-banall-go/internal/mtproto"
	"meow-banall-go/internal/store"
	"meow-banall-go/internal/tg"
	"meow-banall-go/internal/ui"
)

type Bot struct {
	cfg       *config.Config
	client    *tg.Client
	store     *store.Store
	mt        *mtproto.Client
	me        tg.User
	startedAt time.Time

	mu      sync.Mutex
	members map[int64]map[int64]bool // chatID -> userIDs seen
	banned  map[int64]map[int64]bool // chatID -> userIDs banned by bot
	muted   map[int64]map[int64]bool // chatID -> userIDs muted by bot
	cancels map[int64]context.CancelFunc
}

func New(cfg *config.Config, client *tg.Client, st *store.Store, mt *mtproto.Client, me tg.User) *Bot {
	return &Bot{
		cfg:       cfg,
		client:    client,
		store:     st,
		mt:        mt,
		me:        me,
		startedAt: time.Now(),
		members:   make(map[int64]map[int64]bool),
		banned:    make(map[int64]map[int64]bool),
		muted:     make(map[int64]map[int64]bool),
		cancels:   make(map[int64]context.CancelFunc),
	}
}

func (b *Bot) helpMenuMarkup() *tg.InlineKeyboardMarkup {
	return &tg.InlineKeyboardMarkup{
		InlineKeyboard: [][]tg.InlineButton{
			{
				{Text: ui.SC("GROUP CONTROL"), CallbackData: "ui:grp"},
				{Text: ui.SC("CORE & SYSTEM"), CallbackData: "ui:core"},
			},
			{{Text: ui.SC("BACK TO MENU"), CallbackData: "ui:start"}},
		},
	}
}

func (b *Bot) helpSubMarkup() *tg.InlineKeyboardMarkup {
	return &tg.InlineKeyboardMarkup{
		InlineKeyboard: [][]tg.InlineButton{
			{
				{Text: ui.SC("SUPPORT"), URL: b.cfg.SupportURL},
				{Text: ui.SC("BACK"), CallbackData: "ui:help"},
			},
		},
	}
}

func (b *Bot) SendStartupLog(ctx context.Context) {
	if b.cfg.LoggerID == 0 {
		return
	}
	dbStatus := "MEMORY ONLY"
	if b.store.Connected() {
		dbStatus = "CONNECTED"
	}
	text := fmt.Sprintf(
		"<b>❖ %s ❖</b>\n\n"+
			"• <b>%s</b> : %s\n"+
			"• <b>%s</b> : <code>%s</code>\n"+
			"• <b>%s</b> : <code>%s</code>\n"+
			"• <b>%s</b> : %s\n\n"+
			"<b>❖ %s :</b> %s",
		ui.SC("MEOW-BANALL STARTED SUCCESSFULLY"),
		ui.SC("BOT"), ui.BotMention(b.me.Username, b.me.FirstName),
		ui.SC("GO VERSION"), runtime.Version(),
		ui.SC("DATABASE"), ui.SC(dbStatus),
		ui.SC("OWNER"), ui.UserMention(b.cfg.PrimaryOwner, fmt.Sprintf("%d", b.cfg.PrimaryOwner)),
		ui.SC("POWERED BY"), ui.KanhaLink(),
	)
	if _, err := b.client.SendMessage(ctx, b.cfg.LoggerID, text, nil, 0); err != nil {
		log.Printf("Failed to send startup log to %d: %v", b.cfg.LoggerID, err)
	}
}

func (b *Bot) logUserStart(ctx context.Context, msg *tg.Message, isNew bool) {
	if b.cfg.LoggerID == 0 || msg.From == nil {
		return
	}
	tag := "NEW USER STARTED"
	if !isNew {
		tag = "USER STARTED"
	}
	uname := "N/A"
	if msg.From.Username != "" {
		uname = "@" + msg.From.Username
	}
	where := "PRIVATE DM"
	if msg.Chat.ID < 0 {
		where = fmt.Sprintf("%s (%d)", html.EscapeString(msg.Chat.Title), msg.Chat.ID)
	}
	text := fmt.Sprintf(
		"<b>❖ %s ❖</b>\n\n"+
			"• <b>%s</b> : %s\n"+
			"• <b>%s</b> : <code>%s</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : %s\n"+
			"• <b>%s</b> : <code>%s</code>",
		ui.SC(tag),
		ui.SC("USER"), ui.UserMention(msg.From.ID, msg.From.FirstName),
		ui.SC("USERNAME"), uname,
		ui.SC("USER ID"), msg.From.ID,
		ui.SC("BOT"), ui.BotMention(b.me.Username, b.me.FirstName),
		ui.SC("CHAT"), where,
	)
	if _, err := b.client.SendMessage(ctx, b.cfg.LoggerID, text, nil, 0); err != nil {
		log.Printf("Failed to send user start log: %v", err)
	}
}

func (b *Bot) logBotAdded(ctx context.Context, upd *tg.ChatMemberUpdate) {
	if b.cfg.LoggerID == 0 || upd == nil {
		return
	}
	status := strings.ToUpper(upd.NewChatMember.Status)
	if status != "MEMBER" && status != "ADMINISTRATOR" {
		return
	}
	b.store.AddChat(ctx, upd.Chat.ID, upd.Chat.Title)
	uname := "N/A"
	if upd.From.Username != "" {
		uname = "@" + upd.From.Username
	}
	text := fmt.Sprintf(
		"<b>❖ %s ❖</b>\n\n"+
			"• <b>%s</b> : <b>%s</b>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : %s\n"+
			"• <b>%s</b> : <code>%s</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%s</code>",
		ui.SC("BOT ADDED TO GROUP"),
		ui.SC("GROUP"), html.EscapeString(upd.Chat.Title),
		ui.SC("GROUP ID"), upd.Chat.ID,
		ui.SC("ADDED BY"), ui.UserMention(upd.From.ID, upd.From.FirstName),
		ui.SC("USERNAME"), uname,
		ui.SC("USER ID"), upd.From.ID,
		ui.SC("STATUS"), ui.SC(status),
	)
	if _, err := b.client.SendMessage(ctx, b.cfg.LoggerID, text, nil, 0); err != nil {
		log.Printf("Failed to send bot added log: %v", err)
	}
}

func (b *Bot) logActionStart(ctx context.Context, chatID int64, actor tg.User, action string, total int) {
	if b.cfg.LoggerID == 0 {
		return
	}
	text := fmt.Sprintf(
		"<b>❖ %s ❖</b>\n\n"+
			"• <b>%s</b> : <code>%s</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : %s (<code>%d</code>)\n"+
			"• <b>%s</b> : <code>%d</code>",
		ui.SC("BULK ACTION STARTED"),
		ui.SC("ACTION"), strings.ToUpper(action),
		ui.SC("GROUP ID"), chatID,
		ui.SC("BY"), ui.UserMention(actor.ID, actor.FirstName), actor.ID,
		ui.SC("TARGETS"), total,
	)
	_, _ = b.client.SendMessage(ctx, b.cfg.LoggerID, text, nil, 0)
}

func (b *Bot) logActionFinish(ctx context.Context, chatID int64, actor tg.User, action string, total, okCount, failCount int, elapsed time.Duration) {
	if b.cfg.LoggerID == 0 {
		return
	}
	remaining := total - okCount
	if remaining < 0 {
		remaining = 0
	}
	text := fmt.Sprintf(
		"<b>❖ %s ❖</b>\n\n"+
			"• <b>%s</b> : <code>%s</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : %s (<code>%d</code>)\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%s</code>\n\n"+
			"<b>❖ %s :</b> %s",
		ui.SC("BULK ACTION COMPLETED"),
		ui.SC("ACTION"), strings.ToUpper(action),
		ui.SC("GROUP ID"), chatID,
		ui.SC("BY"), ui.UserMention(actor.ID, actor.FirstName), actor.ID,
		ui.SC("SUCCESS"), okCount,
		ui.SC("FAILED"), failCount,
		ui.SC("REMAINING"), remaining,
		ui.SC("TIME"), elapsed.String(),
		ui.SC("POWERED BY"), ui.KanhaLink(),
	)
	_, _ = b.client.SendMessage(ctx, b.cfg.LoggerID, text, nil, 0)
}

var startEffectIDs = []string{
	"5046509860389126442",
	"5107584321108051014",
	"5104841245755180586",
	"5159385139981059251",
}

func (b *Bot) registerCommands(ctx context.Context) {
	base := []tg.BotCommand{
		{Command: "start", Description: "Start the bot"},
		{Command: "help", Description: "Open help & commands menu"},
		{Command: "ping", Description: "Check bot latency & uptime"},
		{Command: "id", Description: "Get user & chat ID details"},
		{Command: "banall", Description: "Ban all non-admin members"},
		{Command: "unbanall", Description: "Unban all banned members"},
		{Command: "muteall", Description: "Mute all non-admin members"},
		{Command: "unmuteall", Description: "Unmute all muted members"},
		{Command: "kickall", Description: "Kick all non-admin members"},
		{Command: "unpinall", Description: "Unpin all messages in group"},
		{Command: "cancel", Description: "Cancel active bulk operation"},
	}
	if err := b.client.SetMyCommands(ctx, base, nil); err != nil {
		log.Printf("setMyCommands (default) error: %v", err)
	} else {
		log.Printf("Registered %d bot commands.", len(base))
	}

	ownerCmds := append(append([]tg.BotCommand{}, base...),
		tg.BotCommand{Command: "stats", Description: "View bot statistics (owner)"},
		tg.BotCommand{Command: "broadcast", Description: "Broadcast to users & groups (owner)"},
	)
	for oid := range b.cfg.OwnerIDs {
		_ = b.client.SetMyCommands(ctx, ownerCmds, map[string]any{
			"type":    "chat",
			"chat_id": oid,
		})
	}
}

func (b *Bot) Run(ctx context.Context) error {
	offset := 0
	log.Printf("Meow-BanAll running as @%s (id=%d)", b.me.Username, b.me.ID)
	go b.registerCommands(ctx)
	b.SendStartupLog(ctx)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		updates, err := b.client.GetUpdates(ctx, offset, 25)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("getUpdates error: %v", err)
			time.Sleep(2 * time.Second)
			continue
		}
		for _, upd := range updates {
			if upd.UpdateID >= offset {
				offset = upd.UpdateID + 1
			}
			b.handleUpdate(ctx, upd)
		}
	}
}

func (b *Bot) trackMember(chatID, userID int64) {
	if chatID >= 0 || userID == 0 || userID == b.me.ID {
		return
	}
	b.mu.Lock()
	if b.members[chatID] == nil {
		b.members[chatID] = make(map[int64]bool)
	}
	b.members[chatID][userID] = true
	b.mu.Unlock()
	go b.store.TrackGroupMember(context.Background(), chatID, userID)
}

func (b *Bot) handleUpdate(ctx context.Context, upd tg.Update) {
	if upd.MyChatMember != nil && upd.MyChatMember.Chat.ID < 0 {
		go b.logBotAdded(ctx, upd.MyChatMember)
		return
	}
	if upd.ChatMember != nil && upd.ChatMember.Chat.ID < 0 {
		u := upd.ChatMember.NewChatMember.User
		if !u.IsBot && u.ID != b.me.ID {
			b.trackMember(upd.ChatMember.Chat.ID, u.ID)
		}
		return
	}
	if upd.CallbackQuery != nil {
		go b.handleCallback(ctx, upd.CallbackQuery)
		return
	}
	if upd.Message != nil {
		if upd.Message.Chat.ID < 0 {
			b.store.AddChat(ctx, upd.Message.Chat.ID, upd.Message.Chat.Title)
		}
		if upd.Message.From != nil && !upd.Message.From.IsBot {
			b.trackMember(upd.Message.Chat.ID, upd.Message.From.ID)
		}
		if upd.Message.ReplyToMessage != nil && upd.Message.ReplyToMessage.From != nil && !upd.Message.ReplyToMessage.From.IsBot {
			b.trackMember(upd.Message.Chat.ID, upd.Message.ReplyToMessage.From.ID)
		}
		for _, nm := range upd.Message.NewChatMembers {
			if !nm.IsBot && nm.ID != b.me.ID {
				b.trackMember(upd.Message.Chat.ID, nm.ID)
			}
		}
		go b.handleMessage(ctx, upd.Message)
	}
}

func (b *Bot) isAuthorized(ctx context.Context, chatID, userID int64) bool {
	if b.cfg.OwnerIDs[userID] {
		return true
	}
	cm, err := b.client.GetChatMember(ctx, chatID, userID)
	if err != nil {
		return false
	}
	if cm.Status == "creator" {
		return true
	}
	return cm.Status == "administrator" && cm.CanRestrictMembers
}

func (b *Bot) botCanRestrict(ctx context.Context, chatID int64) bool {
	cm, err := b.client.GetChatMember(ctx, chatID, b.me.ID)
	if err != nil {
		return false
	}
	return cm.Status == "administrator" && cm.CanRestrictMembers
}

func (b *Bot) startMarkup() *tg.InlineKeyboardMarkup {
	addURL := fmt.Sprintf("https://t.me/%s?startgroup=true&admin=restrict_members+delete_messages", b.me.Username)
	ownerURL := b.cfg.OwnerURL
	if ownerURL == "" {
		ownerURL = b.cfg.SupportURL
	}
	return &tg.InlineKeyboardMarkup{
		InlineKeyboard: [][]tg.InlineButton{
			{{Text: ui.SC("ADD ME TO YOUR GROUP"), URL: addURL}},
			{
				{Text: ui.SC("OWNER"), URL: ownerURL},
				{Text: ui.SC("SOURCE"), URL: b.cfg.SourceURL},
			},
			{
				{Text: ui.SC("SUPPORT"), URL: b.cfg.SupportURL},
				{Text: ui.SC("UPDATE"), URL: b.cfg.ChannelURL},
			},
			{{Text: ui.SC("HELP AND COMMANDS"), CallbackData: "ui:help"}},
		},
	}
}

func (b *Bot) handleMessage(ctx context.Context, msg *tg.Message) {
	text := strings.TrimSpace(msg.Text)
	if text == "" || !strings.HasPrefix(text, "/") {
		return
	}
	fields := strings.Fields(text)
	cmd := strings.ToLower(fields[0])
	if at := strings.IndexByte(cmd, '@'); at >= 0 {
		target := cmd[at+1:]
		if b.me.Username != "" && !strings.EqualFold(target, b.me.Username) {
			return
		}
		cmd = cmd[:at]
	}

	switch cmd {
	case "/start":
		var uid int64
		uname := "FRIEND"
		if msg.From != nil {
			uid = msg.From.ID
			uname = msg.From.FirstName
			isNew := b.store.AddUser(ctx, msg.From.ID, msg.From.FirstName, msg.From.Username)
			go b.logUserStart(ctx, msg, isNew)
		}
		isPrivate := msg.Chat.ID > 0
		if isPrivate {
			go func(cid int64, mid int) {
				_ = b.client.SetMessageReaction(ctx, cid, mid, "🍓", true)
			}(msg.Chat.ID, msg.MessageID)
		}

		caption := ui.StartText(uid, uname, b.me.Username, b.me.FirstName)
		if b.cfg.StartImage != "" {
			if isPrivate {
				effectID := startEffectIDs[rand.Intn(len(startEffectIDs))]
				if _, err := b.client.SendPhotoWithEffect(ctx, msg.Chat.ID, b.cfg.StartImage, caption, b.startMarkup(), 0, effectID); err == nil {
					return
				}
			}
			if _, err := b.client.SendPhoto(ctx, msg.Chat.ID, b.cfg.StartImage, caption, b.startMarkup(), 0); err == nil {
				return
			}
		}
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, caption, b.startMarkup(), 0)

	case "/stats":
		if msg.From == nil || !b.cfg.OwnerIDs[msg.From.ID] {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("OWNER ONLY COMMAND."), nil, msg.MessageID)
			return
		}
		users, chats := b.store.Counts(ctx)
		dbStatus := "MEMORY ONLY"
		if b.store.Connected() {
			dbStatus = "MONGODB"
		}
		text := fmt.Sprintf(
			"<b>❖ %s ❖</b>\n\n"+
				"• <b>%s</b> : <code>%d</code>\n"+
				"• <b>%s</b> : <code>%d</code>\n"+
				"• <b>%s</b> : <code>%s</code>\n"+
				"• <b>%s</b> : <code>%s</code>\n\n"+
				"<b>❖ %s :</b> %s",
			ui.SC("MEOW-BANALL STATS"),
			ui.SC("TOTAL USERS"), users,
			ui.SC("TOTAL GROUPS"), chats,
			ui.SC("DATABASE"), ui.SC(dbStatus),
			ui.SC("GO VERSION"), runtime.Version(),
			ui.SC("POWERED BY"), ui.KanhaLink(),
		)
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, text, nil, msg.MessageID)

	case "/help":
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.HelpMenuText(b.me.Username, b.me.FirstName), b.helpMenuMarkup(), msg.MessageID)

	case "/ping":
		start := time.Now()
		sent, err := b.client.SendMessage(ctx, msg.Chat.ID, ui.B("CHECKING STATUS..."), nil, msg.MessageID)
		if err != nil {
			return
		}
		latency := time.Since(start).Milliseconds()
		uptime := time.Since(b.startedAt).Round(time.Second)
		dbStatus := "MEMORY ONLY"
		if b.store.Connected() {
			dbStatus = "MONGODB"
		}
		statusTxt := fmt.Sprintf(
			"<b>❖ %s ❖</b>\n\n"+
				"• <b>%s</b> : <code>%dms</code>\n"+
				"• <b>%s</b> : <code>%s</code>\n"+
				"• <b>%s</b> : <code>%s</code>\n"+
				"• <b>%s</b> : <code>%s</code>\n\n"+
				"<b>❖ %s :</b> %s",
			ui.SC("SYSTEM STATUS"),
			ui.SC("LATENCY"), latency,
			ui.SC("UPTIME"), uptime.String(),
			ui.SC("GO VERSION"), runtime.Version(),
			ui.SC("DATABASE"), ui.SC(dbStatus),
			ui.SC("POWERED BY"), ui.KanhaLink(),
		)
		_ = b.client.EditMessage(ctx, msg.Chat.ID, sent.MessageID, statusTxt, nil)

	case "/id":
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("<b>❖ %s ❖</b>\n\n", ui.SC("ID DETAILS")))
		if msg.From != nil {
			sb.WriteString(fmt.Sprintf("• <b>%s</b> : <code>%d</code> (%s)\n", ui.SC("USER ID"), msg.From.ID, ui.UserMention(msg.From.ID, msg.From.FirstName)))
		}
		sb.WriteString(fmt.Sprintf("• <b>%s</b> : <code>%d</code>\n", ui.SC("CHAT ID"), msg.Chat.ID))
		if msg.ReplyToMessage != nil && msg.ReplyToMessage.From != nil {
			ru := msg.ReplyToMessage.From
			sb.WriteString(fmt.Sprintf("• <b>%s</b> : <code>%d</code> (%s)\n", ui.SC("REPLIED USER"), ru.ID, ui.UserMention(ru.ID, ru.FirstName)))
		}
		sb.WriteString(fmt.Sprintf("\n<b>❖ %s :</b> %s", ui.SC("POWERED BY"), ui.KanhaLink()))
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, sb.String(), nil, msg.MessageID)

	case "/broadcast":
		if msg.From == nil || !b.cfg.OwnerIDs[msg.From.ID] {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("OWNER ONLY COMMAND."), nil, msg.MessageID)
			return
		}
		// Extract optional flags & inline text
		onlyUsers := false
		onlyChats := false
		var textParts []string
		for _, f := range fields[1:] {
			lf := strings.ToLower(f)
			switch lf {
			case "-user":
				onlyUsers = true
			case "-chat":
				onlyChats = true
			default:
				textParts = append(textParts, f)
			}
		}
		if !onlyUsers && !onlyChats {
			onlyUsers = true
			onlyChats = true
		}
		broadcastText := strings.TrimSpace(strings.Join(textParts, " "))
		if msg.ReplyToMessage == nil && broadcastText == "" {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID,
				fmt.Sprintf("<b>❖ %s ❖</b>\n\n<b>%s</b>\n\n• <code>/broadcast &lt;text&gt;</code> — %s\n• <code>/broadcast</code> (reply) — %s\n• <code>-user</code> / <code>-chat</code> — %s",
					ui.SC("BROADCAST USAGE"),
					ui.SC("REPLY TO ANY MESSAGE OR PASS TEXT."),
					ui.SC("SEND TEXT"),
					ui.SC("FORWARD / AUTO-COPY"),
					ui.SC("FILTER TARGETS"),
				), nil, msg.MessageID)
			return
		}
		sent, err := b.client.SendMessage(ctx, msg.Chat.ID, ui.B("STARTING BROADCAST..."), nil, msg.MessageID)
		if err != nil {
			return
		}
		replyMsgID := 0
		if msg.ReplyToMessage != nil {
			replyMsgID = msg.ReplyToMessage.MessageID
		}
		go b.runBroadcast(ctx, msg.Chat.ID, sent.MessageID, replyMsgID, broadcastText, *msg.From, onlyUsers, onlyChats)

	case "/unpinall":
		if msg.Chat.ID >= 0 || msg.From == nil {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("THIS COMMAND WORKS IN GROUPS ONLY."), nil, msg.MessageID)
			return
		}
		if !b.isAuthorized(ctx, msg.Chat.ID, msg.From.ID) {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("PERMISSION DENIED — BAN RIGHT OR OWNER REQUIRED."), nil, msg.MessageID)
			return
		}
		if err := b.client.UnpinAllMessages(ctx, msg.Chat.ID); err != nil {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("FAILED TO UNPIN MESSAGES — CHECK PIN RIGHTS."), nil, msg.MessageID)
			return
		}
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("ALL PINNED MESSAGES UNPINNED."), nil, msg.MessageID)

	case "/cancel":
		if msg.Chat.ID >= 0 || msg.From == nil {
			return
		}
		if !b.isAuthorized(ctx, msg.Chat.ID, msg.From.ID) {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("OWNER OR ADMIN WITH BAN RIGHT ONLY."), nil, msg.MessageID)
			return
		}
		b.mu.Lock()
		cancel, ok := b.cancels[msg.Chat.ID]
		if ok {
			cancel()
			delete(b.cancels, msg.Chat.ID)
		}
		b.mu.Unlock()
		if ok {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("ACTIVE OPERATION CANCELLED."), nil, msg.MessageID)
		} else {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("NO ACTIVE OPERATION RUNNING."), nil, msg.MessageID)
		}

	case "/banall", "/unbanall", "/muteall", "/unmuteall", "/kickall":
		if msg.Chat.ID >= 0 || msg.From == nil {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("THIS COMMAND WORKS IN GROUPS ONLY."), nil, msg.MessageID)
			return
		}
		if !b.isAuthorized(ctx, msg.Chat.ID, msg.From.ID) {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("PERMISSION DENIED — BAN RIGHT OR OWNER REQUIRED."), nil, msg.MessageID)
			return
		}
		if !b.botCanRestrict(ctx, msg.Chat.ID) {
			_, _ = b.client.SendMessage(ctx, msg.Chat.ID, ui.B("PROMOTE ME WITH BAN / RESTRICT MEMBERS RIGHT FIRST."), nil, msg.MessageID)
			return
		}
		action := strings.TrimPrefix(cmd, "/")
		prompt := fmt.Sprintf(
			"<b>❖ %s ❖</b>\n\n• %s : <code>%s</code>\n• %s : <b>%s</b>\n• %s : %s\n\n<b>%s</b>",
			ui.SC("CONFIRM BULK ACTION"),
			ui.B("ACTION"), strings.ToUpper(action),
			ui.B("GROUP"), html.EscapeString(ui.SC(msg.Chat.Title)),
			ui.B("BY"), ui.UserMention(msg.From.ID, msg.From.FirstName),
			ui.SC("TAP CONFIRM TO START OR CANCEL TO ABORT."),
		)
		kb := &tg.InlineKeyboardMarkup{
			InlineKeyboard: [][]tg.InlineButton{
				{
					{Text: ui.SC("CONFIRM"), CallbackData: fmt.Sprintf("do:%s:%d", action, msg.From.ID)},
					{Text: ui.SC("CANCEL"), CallbackData: fmt.Sprintf("no:%d", msg.From.ID)},
				},
			},
		}
		_, _ = b.client.SendMessage(ctx, msg.Chat.ID, prompt, kb, msg.MessageID)
	}
}

func (b *Bot) handleCallback(ctx context.Context, cb *tg.CallbackQuery) {
	if cb.Message == nil {
		return
	}
	chatID := cb.Message.Chat.ID
	msgID := cb.Message.MessageID
	data := cb.Data

	switch {
	case data == "ui:help":
		_ = b.client.AnswerCallback(ctx, cb.ID, "", false)
		txt := ui.HelpMenuText(b.me.Username, b.me.FirstName)
		if err := b.client.EditCaption(ctx, chatID, msgID, txt, b.helpMenuMarkup()); err != nil {
			_ = b.client.EditMessage(ctx, chatID, msgID, txt, b.helpMenuMarkup())
		}

	case data == "ui:grp":
		_ = b.client.AnswerCallback(ctx, cb.ID, "", false)
		txt := ui.HelpGroupControlText(b.me.Username, b.me.FirstName)
		if err := b.client.EditCaption(ctx, chatID, msgID, txt, b.helpSubMarkup()); err != nil {
			_ = b.client.EditMessage(ctx, chatID, msgID, txt, b.helpSubMarkup())
		}

	case data == "ui:core":
		_ = b.client.AnswerCallback(ctx, cb.ID, "", false)
		txt := ui.HelpCoreSystemText(b.me.Username, b.me.FirstName)
		if err := b.client.EditCaption(ctx, chatID, msgID, txt, b.helpSubMarkup()); err != nil {
			_ = b.client.EditMessage(ctx, chatID, msgID, txt, b.helpSubMarkup())
		}

	case data == "ui:start":
		_ = b.client.AnswerCallback(ctx, cb.ID, "", false)
		startTxt := ui.StartText(cb.From.ID, cb.From.FirstName, b.me.Username, b.me.FirstName)
		if err := b.client.EditCaption(ctx, chatID, msgID, startTxt, b.startMarkup()); err != nil {
			_ = b.client.EditMessage(ctx, chatID, msgID, startTxt, b.startMarkup())
		}

	case strings.HasPrefix(data, "no:"):
		if !b.isAuthorized(ctx, chatID, cb.From.ID) {
			_ = b.client.AnswerCallback(ctx, cb.ID, ui.SC("OWNER OR ADMIN ONLY."), true)
			return
		}
		_ = b.client.AnswerCallback(ctx, cb.ID, ui.SC("CANCELLED."), false)
		_ = b.client.EditMessage(ctx, chatID, msgID, ui.B("OPERATION CANCELLED."), nil)

	case strings.HasPrefix(data, "do:"):
		parts := strings.Split(data, ":")
		if len(parts) < 2 {
			return
		}
		action := parts[1]
		if !b.isAuthorized(ctx, chatID, cb.From.ID) {
			_ = b.client.AnswerCallback(ctx, cb.ID, ui.SC("BAN RIGHT OR OWNER REQUIRED."), true)
			return
		}
		if !b.botCanRestrict(ctx, chatID) {
			_ = b.client.AnswerCallback(ctx, cb.ID, ui.SC("BOT NEEDS BAN RIGHT."), true)
			return
		}
		_ = b.client.AnswerCallback(ctx, cb.ID, ui.SC("STARTING..."), false)
		go b.runBulkAction(ctx, chatID, msgID, action, cb.From)
	}
}

func (b *Bot) runBulkAction(parentCtx context.Context, chatID int64, msgID int, action string, actor tg.User) {
	b.mu.Lock()
	if _, busy := b.cancels[chatID]; busy {
		b.mu.Unlock()
		_ = b.client.EditMessage(parentCtx, chatID, msgID, ui.B("ANOTHER OPERATION IS ALREADY RUNNING."), nil)
		return
	}
	ctx, cancel := context.WithCancel(parentCtx)
	b.cancels[chatID] = cancel
	b.mu.Unlock()
	defer func() {
		cancel()
		b.mu.Lock()
		delete(b.cancels, chatID)
		b.mu.Unlock()
	}()

	adminSet := make(map[int64]bool)
	if admins, err := b.client.GetChatAdministrators(ctx, chatID); err == nil {
		for _, a := range admins {
			adminSet[a.User.ID] = true
		}
	}

	b.mu.Lock()
	targetSet := make(map[int64]bool)
	switch action {
	case "unbanall":
		for uid := range b.banned[chatID] {
			targetSet[uid] = true
		}
	case "unmuteall":
		for uid := range b.muted[chatID] {
			targetSet[uid] = true
		}
	default:
		for uid := range b.members[chatID] {
			targetSet[uid] = true
		}
	}
	b.mu.Unlock()

	if action != "unbanall" && action != "unmuteall" {
		for _, uid := range b.store.GetGroupMembers(ctx, chatID) {
			targetSet[uid] = true
		}
	}

	// Fetch full member list over MTProto
	if b.mt != nil && b.mt.Ready() {
		_ = b.client.EditMessage(ctx, chatID, msgID,
			fmt.Sprintf("<b>❖ %s ❖</b>\n\n<b>%s</b>",
				ui.SC("FETCHING MEMBERS"),
				ui.SC("SCANNING FULL GROUP MEMBER LIST VIA MTPROTO..."),
			), nil)
		filter := "recent"
		if action == "unbanall" {
			filter = "kicked"
		} else if action == "unmuteall" {
			filter = "banned"
		}
		if mtIDs, err := b.mt.FetchParticipants(ctx, chatID, filter); err != nil {
			log.Printf("MTProto FetchParticipants(%d, %s) error: %v", chatID, filter, err)
		} else {
			for _, uid := range mtIDs {
				targetSet[uid] = true
			}
			log.Printf("MTProto FetchParticipants(%d, %s): fetched %d members", chatID, filter, len(mtIDs))
		}
	}

	targets := make([]int64, 0, len(targetSet))
	for uid := range targetSet {
		if uid == b.me.ID || b.cfg.OwnerIDs[uid] {
			continue
		}
		if action != "unbanall" && adminSet[uid] {
			continue
		}
		targets = append(targets, uid)
	}

	if len(targets) == 0 {
		_ = b.client.EditMessage(ctx, chatID, msgID,
			fmt.Sprintf("<b>❖ %s ❖</b>\n\n<b>%s</b>\n\n• <b>%s</b>",
				ui.SC("NO TARGET USERS FOUND"),
				ui.SC("NO TRACKED NON-ADMIN MEMBERS AVAILABLE YET."),
				ui.SC("NOTE: ADMINS & OWNER ARE SKIPPED. TELEGRAM BOT API ONLY TRACKS MEMBERS WHO SEND A MESSAGE OR JOIN AFTER THE BOT IS ADDED."),
			), nil)
		return
	}

	start := time.Now()
	okCount, failCount := 0, 0
	total := len(targets)
	go b.logActionStart(parentCtx, chatID, actor, action, total)

	_ = b.client.EditMessage(ctx, chatID, msgID,
		fmt.Sprintf("<b>❖ %s — %s ❖</b>\n\n%s\n\n• <b>%s</b> : <code>0 / %d</code>",
			ui.SC("RUNNING"), ui.SC(strings.ToUpper(action)),
			ui.ProgressBar(0, total), ui.SC("PROGRESS"), total,
		), nil)

	unmutePerms := tg.ChatPermissions{
		CanSendMessages: true, CanSendAudios: true, CanSendDocuments: true,
		CanSendPhotos: true, CanSendVideos: true, CanSendVideoNotes: true,
		CanSendVoiceNotes: true, CanSendPolls: true, CanSendOtherMessages: true,
		CanAddWebPagePreviews: true,
	}
	mutePerms := tg.ChatPermissions{}

	for i, uid := range targets {
		if ctx.Err() != nil {
			break
		}
		var err error
		for attempt := 0; attempt < 2; attempt++ {
			switch action {
			case "banall":
				err = b.client.BanMember(ctx, chatID, uid)
				if err == nil {
					b.markState(b.banned, chatID, uid, true)
				}
			case "unbanall":
				err = b.client.UnbanMember(ctx, chatID, uid)
				if err == nil {
					b.markState(b.banned, chatID, uid, false)
				}
			case "muteall":
				err = b.client.RestrictMember(ctx, chatID, uid, mutePerms)
				if err == nil {
					b.markState(b.muted, chatID, uid, true)
				}
			case "unmuteall":
				err = b.client.RestrictMember(ctx, chatID, uid, unmutePerms)
				if err == nil {
					b.markState(b.muted, chatID, uid, false)
				}
			case "kickall":
				err = b.client.BanMember(ctx, chatID, uid)
				if err == nil {
					_ = b.client.UnbanMember(ctx, chatID, uid)
				}
			}
			var fw tg.FloodWaitError
			if errors.As(err, &fw) {
				time.Sleep(time.Duration(fw.RetryAfter+1) * time.Second)
				continue
			}
			break
		}

		if err != nil {
			failCount++
		} else {
			okCount++
		}

		done := i + 1
		if done%5 == 0 || done == total {
			_ = b.client.EditMessage(ctx, chatID, msgID,
				fmt.Sprintf("<b>❖ %s — %s ❖</b>\n\n%s\n\n• <b>%s</b> : <code>%d</code>\n• <b>%s</b> : <code>%d</code>\n• <b>%s</b> : <code>%d</code>",
					ui.SC("RUNNING"), ui.SC(strings.ToUpper(action)),
					ui.ProgressBar(done, total),
					ui.SC("SUCCESS"), okCount, ui.SC("FAILED"), failCount, ui.SC("REMAINING"), total-done,
				), nil)
		}
		time.Sleep(time.Duration(b.cfg.ActionDelay) * time.Millisecond)
	}

	elapsed := time.Since(start).Round(100 * time.Millisecond)
	remaining := total - okCount
	if remaining < 0 {
		remaining = 0
	}
	go b.logActionFinish(parentCtx, chatID, actor, action, total, okCount, failCount, elapsed)
	summary := fmt.Sprintf(
		"<b>❖ %s ❖</b>\n\n"+
			"• <b>%s</b> : <code>%s</code>\n"+
			"• <b>%s</b> : %s\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%s</code>\n\n"+
			"<b>❖ %s :</b> %s",
		ui.SC("OPERATION COMPLETED"),
		ui.SC("ACTION"), strings.ToUpper(action),
		ui.SC("BY"), ui.UserMention(actor.ID, actor.FirstName),
		ui.SC("TOTAL"), total,
		ui.SC("SUCCESS"), okCount,
		ui.SC("FAILED"), failCount,
		ui.SC("REMAINING"), remaining,
		ui.SC("TIME"), elapsed.String(),
		ui.SC("POWERED BY"), ui.KanhaLink(),
	)
	_ = b.client.EditMessage(parentCtx, chatID, msgID, summary, nil)
}

func (b *Bot) runBroadcast(parentCtx context.Context, fromChatID int64, statusMsgID, copyMsgID int, broadcastText string, actor tg.User, sendUsers, sendChats bool) {
	seen := make(map[int64]bool)
	targets := make([]int64, 0)
	if sendUsers {
		for _, uid := range b.store.ListUsers(parentCtx) {
			if !seen[uid] {
				seen[uid] = true
				targets = append(targets, uid)
			}
		}
	}
	if sendChats {
		for _, cid := range b.store.ListChats(parentCtx) {
			if !seen[cid] {
				seen[cid] = true
				targets = append(targets, cid)
			}
		}
	}

	if len(targets) == 0 {
		_ = b.client.EditMessage(parentCtx, fromChatID, statusMsgID, ui.B("NO USERS OR GROUPS FOUND IN DATABASE."), nil)
		return
	}

	start := time.Now()
	total := len(targets)
	okCount, failCount := 0, 0
	lastErr := ""
	useCopyFallback := false

	_ = b.client.EditMessage(parentCtx, fromChatID, statusMsgID,
		fmt.Sprintf("<b>❖ %s ❖</b>\n\n%s\n\n• <b>%s</b> : <code>0 / %d</code>",
			ui.SC("BROADCASTING"), ui.ProgressBar(0, total), ui.SC("PROGRESS"), total,
		), nil)

	for i, tid := range targets {
		var err error
		for attempt := 0; attempt < 2; attempt++ {
			if copyMsgID == 0 && broadcastText != "" {
				_, err = b.client.SendMessage(parentCtx, tid, broadcastText, nil, 0)
			} else if useCopyFallback {
				err = b.client.CopyMessage(parentCtx, tid, fromChatID, copyMsgID)
			} else {
				err = b.client.ForwardMessage(parentCtx, tid, fromChatID, copyMsgID)
				if err != nil && strings.Contains(strings.ToLower(err.Error()), "can't be forwarded") {
					useCopyFallback = true
					err = b.client.CopyMessage(parentCtx, tid, fromChatID, copyMsgID)
				}
			}
			var fw tg.FloodWaitError
			if errors.As(err, &fw) {
				time.Sleep(time.Duration(fw.RetryAfter+1) * time.Second)
				continue
			}
			break
		}
		if err != nil {
			failCount++
			lastErr = err.Error()
			log.Printf("Broadcast failed target=%d from=%d msg=%d: %v", tid, fromChatID, copyMsgID, err)
		} else {
			okCount++
		}
		done := i + 1
		if done%10 == 0 || done == total {
			_ = b.client.EditMessage(parentCtx, fromChatID, statusMsgID,
				fmt.Sprintf("<b>❖ %s ❖</b>\n\n%s\n\n• <b>%s</b> : <code>%d</code>\n• <b>%s</b> : <code>%d</code>\n• <b>%s</b> : <code>%d</code>",
					ui.SC("BROADCASTING"), ui.ProgressBar(done, total),
					ui.SC("SENT"), okCount, ui.SC("FAILED"), failCount, ui.SC("REMAINING"), total-done,
				), nil)
		}
		time.Sleep(80 * time.Millisecond)
	}

	elapsed := time.Since(start).Round(100 * time.Millisecond)
	errLine := ""
	if lastErr != "" && okCount == 0 {
		errLine = fmt.Sprintf("• <b>%s</b> : <code>%s</code>\n", ui.SC("LAST ERROR"), html.EscapeString(lastErr))
	}
	summary := fmt.Sprintf(
		"<b>❖ %s ❖</b>\n\n"+
			"• <b>%s</b> : %s\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%d</code>\n"+
			"• <b>%s</b> : <code>%s</code>\n"+
			"%s\n"+
			"<b>❖ %s :</b> %s",
		ui.SC("BROADCAST COMPLETED"),
		ui.SC("BY"), ui.UserMention(actor.ID, actor.FirstName),
		ui.SC("TOTAL"), total,
		ui.SC("SENT"), okCount,
		ui.SC("FAILED"), failCount,
		ui.SC("TIME"), elapsed.String(),
		errLine,
		ui.SC("POWERED BY"), ui.KanhaLink(),
	)
	_ = b.client.EditMessage(parentCtx, fromChatID, statusMsgID, summary, nil)
}

func (b *Bot) markState(m map[int64]map[int64]bool, chatID, userID int64, add bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if add {
		if m[chatID] == nil {
			m[chatID] = make(map[int64]bool)
		}
		m[chatID][userID] = true
		return
	}
	delete(m[chatID], userID)
}
