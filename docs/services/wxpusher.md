# WxPusher

Use [WxPusher](https://wxpusher.zjiecode.com/?utm_source=shoutrrr&utm_medium=integration&utm_campaign=shoutrrr-spt&utm_content=guide-home)
to send plain-text notifications to one personal account.

## URL Format

!!! info ""
    wxpusher://:__`spt`__@wxpusher/?title=Backup

--8<-- "docs/services/wxpusher/config.md"

## Setup

1. Follow the [personal push instructions](https://wxpusher.zjiecode.com/docs/spt.html?utm_source=shoutrrr&utm_medium=integration&utm_campaign=shoutrrr-spt&utm_content=guide-spt#get) to obtain your Simple Push Token (SPT).
2. Replace `spt` with the full token, including the `SPT_` prefix. Keep the colon before the token and the literal host `wxpusher`. An application token cannot be used here.
3. Store the entire URL as a secret. Anyone with the token can send notifications to this account. Keep it out of logs, screenshots and notification text. Avoid `--verbose`, which prints the configured URL. Do not publish command output or URL parsing errors.

The optional `title` becomes the notification summary. A successful send indicates that WxPusher accepted the message for the recipient. Check the client to confirm delivery before retrying a timed-out request.
