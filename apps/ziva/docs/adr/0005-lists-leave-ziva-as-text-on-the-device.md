# A grocery list leaves ziva as text shared or copied on the device

A grocery list leaves ziva only as list text, made by the browser on the device that shows the list and handed to the system share sheet (**Share list**) or the clipboard (**Copy list**). The server takes no part: it sends nothing, holds no settings or secrets for it and still makes no outbound network calls. The Things export is removed, and with it the server's integration framework, which had no integrations left.

The goals are a backup of the list outside ziva, in case the phone's offline copy is gone or unusable in the shop, and handing a list to another person. Both are met by text the person can put in Notes, Messages or AirDrop. Making it on the device means it works offline, from the list as the phone shows it, waiting changes included, whatever state the server is in. ziva is served over HTTPS through Tailscale Serve, so the share sheet and clipboard are available.

## Considered Options

- **Email over SMTP, sent by the server**: needs a separate mail account, an SMTP password kept on the server as a secret, and ziva's first outbound connection. It also needs the server, so it fails offline, when a backup matters most.
- **A `mailto:` link**: opens a mail app with the list prefilled, but only reaches mail; it is limited by URL length and adds nothing that sharing to Mail doesn't already give.
- **Keep the Things export**: no longer used, and it ties the way out of ziva to one app.
- **Download a file**: a file on the phone is harder to find and read in the shop than a note, and sharing already reaches Files.
- **Print**: no help in the shop and no way to hand a list over at a distance; it would also need a print stylesheet.

## Consequences

- Only plain text is produced, in the view mode the device is showing; there is no order picker, rich text or file.
- **Share list** is shown only where the browser can share text; **Copy list** is always offered.
- The server needs no mail account, config file or secret, and keeps making no outbound network calls. A future way out that needs the server would reopen this decision.
- Because the offline copy is what list text is made from on the phone, the phone asks the browser to keep ziva's stored data and shows when each grocery list was last saved on it.
