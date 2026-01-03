An executable wrapper that obtains an auth key that can register an ephemeral node.

## Prerequisites

1. A Tailscale account
2. A Tailscale tag defined in your [ACL policy](https://login.tailscale.com/admin/acls)
3. OAuth credentials from Tailscale:
   - Go to the [Tailscale Admin Console](https://login.tailscale.com/admin/settings/oauth)
   - Create a new OAuth client with the "devices:create" scope
   - Note down your Client ID and Client Secret

### Configuration Options

| Flag             | Environment Variable | Default    | Description                   |
|------------------|----------------------|------------|-------------------------------|
| `-client-id`     | `CLIENT_ID`          | (required) | Tailscale OAuth client ID     |
| `-client-secret` | `CLIENT_SECRET`      | (required) | Tailscale OAuth client secret |
| `-tag`           | `TAG`                | (required) | Tag for the node              |
