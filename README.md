# Meow-BanAll

Fast Go Telegram group moderation bot powered by **MTProto (`gotd/td`)** for full member fetching, **Bot API** for responsive UI, and **MongoDB** for persistent tracking.

## Features

- `/banall` — Ban all non-admin members in a group (fetched via MTProto)
- `/unbanall` — Unban all kicked/banned members
- `/muteall` — Mute all non-admin members
- `/unmuteall` — Unmute all restricted members
- `/kickall` — Kick all non-admin members (`ban` + `unban`)
- `/unpinall` — Unpin all messages in the group
- `/cancel` — Cancel an active bulk action
- `/broadcast` — Owner-only broadcast (`/broadcast <text>` or reply to any message; supports `-user` / `-chat`, auto-falls back to `copyMessage` if a message cannot be forwarded)
- `/stats` — Owner-only user, group, database, and Go runtime stats
- `/ping` & `/id` — Latency/uptime check and user/chat ID lookup
- `/start` & `/help` — Inline command menu with `LOGGER_ID` alerts

## Permissions

Bulk moderation commands require either:
- **Bot Owner** (`OWNER_ID` / `OWNER_IDS`), or
- **Group Creator / Admin** with `can_restrict_members` permission

`/stats` and `/broadcast` are restricted to **Bot Owner** only.

## Configuration

Copy `.env.example` to `.env` or set config vars on Heroku:

- `BOT_TOKEN` — Telegram bot token from `@BotFather`
- `API_ID` / `API_HASH` — From [my.telegram.org](https://my.telegram.org) (enables MTProto member fetching)
- `OWNER_ID` — Numeric Telegram user ID of the bot owner
- `MONGO_URL` — MongoDB connection URI (`DB_NAME` defaults to `meow_banall`)
- `LOGGER_ID` — Group/channel ID for startup, `/start`, bot-added, and bulk action logs
- `ACTION_DELAY_MS` — Delay between actions in ms (default `150`)

## Deploy

Ready for Heroku (`stack: container`, branch `master`) and Docker using `Dockerfile`, `heroku.yml`, `Procfile`, and `app.json`.

---
Maintained by [Kanha-Team](https://github.com/Kanha-Team).

[![Deploy to Heroku](https://www.herokucdn.com/deploy/button.svg)](https://www.heroku.com/deploy?template=https://github.com/ItsSalman0077/Meow-BanAll)


