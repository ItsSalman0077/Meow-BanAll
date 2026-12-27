package ui

import (
	"fmt"
	"html"
	"strings"
)

var smallCapMap = map[rune]rune{
	'a': 'ᴀ', 'b': 'ʙ', 'c': 'ᴄ', 'd': 'ᴅ', 'e': 'ᴇ', 'f': 'ғ',
	'g': 'ɢ', 'h': 'ʜ', 'i': 'ɪ', 'j': 'ᴊ', 'k': 'ᴋ', 'l': 'ʟ',
	'm': 'ᴍ', 'n': 'ɴ', 'o': 'ᴏ', 'p': 'ᴘ', 'q': 'ǫ', 'r': 'ʀ',
	's': 's', 't': 'ᴛ', 'u': 'ᴜ', 'v': 'ᴠ', 'w': 'ᴡ', 'x': 'x',
	'y': 'ʏ', 'z': 'ᴢ',
	'A': 'ᴀ', 'B': 'ʙ', 'C': 'ᴄ', 'D': 'ᴅ', 'E': 'ᴇ', 'F': 'ғ',
	'G': 'ɢ', 'H': 'ʜ', 'I': 'ɪ', 'J': 'ᴊ', 'K': 'ᴋ', 'L': 'ʟ',
	'M': 'ᴍ', 'N': 'ɴ', 'O': 'ᴏ', 'P': 'ᴘ', 'Q': 'ǫ', 'R': 'ʀ',
	'S': 's', 'T': 'ᴛ', 'U': 'ᴜ', 'V': 'ᴠ', 'W': 'ᴡ', 'X': 'x',
	'Y': 'ʏ', 'Z': 'ᴢ',
}

// SC converts English text into clean Unicode SmallCaps.
func SC(s string) string {
	var b strings.Builder
	for _, r := range s {
		if mr, ok := smallCapMap[r]; ok {
			b.WriteRune(mr)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// B returns bold HTML wrapped SmallCaps English text.
func B(s string) string {
	return "<b>" + SC(s) + "</b>"
}

// UserMention returns a clickable HTML mention link for a Telegram user.
func UserMention(id int64, name string) string {
	label := strings.TrimSpace(name)
	if label == "" {
		label = "USER"
	}
	return fmt.Sprintf(`<a href="tg://user?id=%d"><b>%s</b></a>`, id, html.EscapeString(SC(label)))
}

// BotMention returns a clickable HTML link for the bot itself.
func BotMention(username, name string) string {
	label := strings.TrimSpace(name)
	if label == "" {
		label = username
	}
	if username != "" {
		return fmt.Sprintf(`<a href="https://t.me/%s"><b>%s</b></a>`, html.EscapeString(username), html.EscapeString(SC(label)))
	}
	return fmt.Sprintf("<b>%s</b>", html.EscapeString(SC(label)))
}

// KanhaLink returns the clickable Kanha-Team branding link.
func KanhaLink() string {
	return fmt.Sprintf(`<a href="https://github.com/Kanha-Team"><b>%s</b></a>`, SC("KANHA-TEAM"))
}

// ProgressBar renders a sleek 10-slot progress bar for live bulk updates.
func ProgressBar(done, total int) string {
	if total <= 0 {
		return "<code>[░░░░░░░░░░] 0%</code>"
	}
	pct := (done * 100) / total
	if pct > 100 {
		pct = 100
	}
	filled := pct / 10
	return fmt.Sprintf("<code>[%s%s] %d%%</code>", strings.Repeat("█", filled), strings.Repeat("░", 10-filled), pct)
}

func StartText(userID int64, userName, botUsername, botName string) string {
	return fmt.Sprintf(
		"<b>❖ %s ❖</b>\n\n"+
			"<b>%s</b> %s\n"+
			"<b>%s</b> %s\n\n"+
			"<u><b>%s</b></u>\n"+
			"• <b>%s</b>\n"+
			"• <b>%s</b>\n"+
			"• <b>%s</b>\n"+
			"• <b>%s</b>\n"+
			"• <b>%s</b>\n"+
			"• <b>%s</b>\n\n"+
			"<b>%s</b>\n\n"+
			"<b>❖ %s :</b> %s",
		SC("WELCOME TO MEOW-BANALL"),
		SC("HEY"), UserMention(userID, userName),
		SC("I AM"), BotMention(botUsername, botName)+", "+B("A HIGH-SPEED GROUP CONTROL BOT BUILT IN GO."),
		SC("CORE CAPABILITIES :"),
		SC("BULK BANALL, UNBANALL & KICKALL"),
		SC("BULK MUTEALL & UNMUTEALL ACTIONS"),
		SC("UNPINALL GROUP CLEANUP SUPPORT"),
		SC("OWNER & BAN-RIGHT ADMIN GUARD"),
		SC("LIVE PROGRESS BAR WITH FLOODWAIT SHIELD"),
		SC("MONGODB STATS & REAL-TIME LOGGER ALERTS"),
		SC("ADD ME TO YOUR GROUP WITH BAN RIGHTS AND TAP HELP AND COMMANDS."),
		SC("POWERED BY"), KanhaLink(),
	)
}

func HelpMenuText(botUsername, botName string) string {
	return fmt.Sprintf(
		"<b>❖ %s %s ❖</b>\n\n"+
			"<b>%s</b>\n\n"+
			"• <u><b>%s</b></u> : <b>%s</b>\n"+
			"• <u><b>%s</b></u> : <b>%s</b>\n\n"+
			"<b>❖ %s :</b> %s",
		BotMention(botUsername, botName),
		SC("HELP PANEL"),
		SC("CHOOSE A SECTION BELOW TO EXPLORE ALL AVAILABLE COMMANDS."),
		SC("GROUP CONTROL"), SC("BANALL, UNBANALL, MUTEALL, UNMUTEALL, KICKALL, UNPINALL & CANCEL."),
		SC("CORE & SYSTEM"), SC("START, HELP, PING, ID & OWNER STATS."),
		SC("POWERED BY"), KanhaLink(),
	)
}

func HelpGroupControlText(botUsername, botName string) string {
	return fmt.Sprintf(
		"<b>❖ %s — %s ❖</b>\n\n"+
			"<u><b>%s</b></u>\n\n"+
			"• <code>/banall</code> — <b>%s</b>\n"+
			"• <code>/unbanall</code> — <b>%s</b>\n"+
			"• <code>/muteall</code> — <b>%s</b>\n"+
			"• <code>/unmuteall</code> — <b>%s</b>\n"+
			"• <code>/kickall</code> — <b>%s</b>\n"+
			"• <code>/unpinall</code> — <b>%s</b>\n"+
			"• <code>/cancel</code> — <b>%s</b>\n\n"+
			"<b>%s</b>\n\n"+
			"<b>❖ %s :</b> %s",
		BotMention(botUsername, botName),
		SC("GROUP CONTROL"),
		SC("BULK ACTION COMMANDS :"),
		SC("BAN ALL TRACKED NON-ADMIN MEMBERS."),
		SC("UNBAN ALL BANNED MEMBERS."),
		SC("MUTE ALL TRACKED NON-ADMIN MEMBERS."),
		SC("UNMUTE ALL MUTED MEMBERS."),
		SC("KICK ALL TRACKED NON-ADMIN MEMBERS."),
		SC("UNPIN ALL PINNED GROUP MESSAGES."),
		SC("ABORT AN ACTIVE BULK OPERATION."),
		SC("NOTE : ONLY WORKS IN GROUPS FOR OWNER OR ADMINS WITH BAN RIGHTS."),
		SC("POWERED BY"), KanhaLink(),
	)
}

func HelpCoreSystemText(botUsername, botName string) string {
	return fmt.Sprintf(
		"<b>❖ %s — %s ❖</b>\n\n"+
			"<u><b>%s</b></u>\n\n"+
			"• <code>/start</code> — <b>%s</b>\n"+
			"• <code>/help</code> — <b>%s</b>\n"+
			"• <code>/ping</code> — <b>%s</b>\n"+
			"• <code>/id</code> — <b>%s</b>\n\n"+
			"<u><b>%s</b></u>\n\n"+
			"• <code>/stats</code> — <b>%s</b>\n"+
			"• <code>/broadcast</code> — <b>%s</b>\n\n"+
			"<b>❖ %s :</b> %s",
		BotMention(botUsername, botName),
		SC("CORE & SYSTEM"),
		SC("GENERAL COMMANDS :"),
		SC("OPEN THE MAIN BOT PANEL."),
		SC("OPEN THIS HELP PANEL."),
		SC("CHECK BOT LATENCY, UPTIME & STATUS."),
		SC("FETCH USER ID & CHAT ID INSTANTLY."),
		SC("OWNER ONLY :"),
		SC("VIEW TOTAL USERS, GROUPS & DATABASE STATUS."),
		SC("REPLY TO A MESSAGE TO BROADCAST (-user / -chat)."),
		SC("POWERED BY"), KanhaLink(),
	)
}
