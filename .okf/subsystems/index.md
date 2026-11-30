# Subsystems

* [Mail service and groupware](mail-service.md) - OwnMail's own mail server for receiving, sending, filtering and sharing mail plus calendars, contacts, scheduling and MCP per mailbox, configured by the control plane over the admin socket.
* [Control plane](control-plane.md) - internal/control: the desired state, operations and permission checks, the push and the sync loop, events, the mail host's certificate and the DNS records to enter.
* [Store on ablage](store-ablage.md) - internal/store keeps ownmail.db as typed ablage repositories with string ids, no joins and Go-side validation; mail tables keep ownpanel's column names.
* [Web UI](web-ui.md) - The React app ported from ownpanel, embedded with the webui build tag, with lazy-loaded modules, a strict CSP and a reload after an update.
* [Packaging and deployment](packaging.md) - One image and one binary; the generic Docker Compose setup with Caddy in front, systemd, and Coolify as one option.
