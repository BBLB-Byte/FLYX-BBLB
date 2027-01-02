<div align="center">

<img src="doc/public/logo.png" width="88" alt="FLYX-BBLB" />

# FLYX-BBLB

**FLYX-BBLB Private Edition — a forwarding-only control panel**

Manage your own servers, tunnels, and port-forwarding rules without proxy nodes, subscriptions, multi-user management, or panel sharing.

[![Release](https://img.shields.io/github/v/release/BBLB-Byte/FLYX-BBLB?style=flat-square&color=111827)](https://github.com/BBLB-Byte/FLYX-BBLB/releases)
[![License](https://img.shields.io/github/license/BBLB-Byte/FLYX-BBLB?style=flat-square&color=2563eb)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.25-00ADD8?style=flat-square&logo=go&logoColor=white)](go-backend/go.mod)
[![React](https://img.shields.io/badge/React-Vite%20%2B%20Tailwind-61DAFB?style=flat-square&logo=react&logoColor=111827)](vite-frontend/package.json)

[English](README_EN.md) · **简体中文**

[📖 Documentation](https://bblb-byte.github.io/FLYX-BBLB/) · [⚡ Quick start](https://bblb-byte.github.io/FLYX-BBLB/guide/getting-started) · [📦 Releases](https://github.com/BBLB-Byte/FLYX-BBLB/releases)

</div>

---

## Version 2.1.1

Version 2.1.1 fixes four edge cases: deleting a rule now cleans its entry deploy status across normal, batch, force and rollback paths; bare IPv6 addresses are no longer mistaken for addresses that already include a port, while invalid numeric dotted IPv4 hosts are rejected by the form, both import formats and the backend API; target-address validation is aligned between frontend and backend; and timeout warnings now distinguish an offline server, a connection timeout and a command that was sent but whose reply timed out with its actual state still unconfirmed.

Version 2.0.0 is the milestone release that collects everything since the 1.1.0 pure-forwarding slim-down: per-entry deploy status, background job status, compact dashboard overview endpoints (forwards / servers / tunnels), the large-file splits and the consistency regression tests. This release finishes the frontend split (forward batch actions hook, server monitor modal components) and adds a multi-entry offline / reconnect consistency test.

Version 1.1.10 adds a compact `dashboard/overview` endpoint so the home page no longer pulls the full server and tunnel lists every 15 seconds (300 servers + 300 tunnels benchmark: about 437 KB -> 35 KB and 15 ms -> 2 ms). The settings page upgrade logic moves into a dedicated hook with no behaviour change.

Version 1.1.9 adds a Background Jobs card under Settings -> System & Upgrade. It shows the last run and success time, duration, consecutive failure count and last error for cleanup retries, traffic guards, reach probes, reconnect probes, Gist backups and nftables traffic collection.

Version 1.1.8 shows the latest deploy outcome per entry server in the forward rule details: synced / pending / failed, the last success time, why an entry is pending, and the consecutive retry count. The list flags rules whose entries are pending or failed, and stale rows are removed when a rule, server, or tunnel is deleted or moved to another tunnel.

Version 1.1.7 deletes the old kernel / inbound / subscription / sharing handlers and background loops that have had no callers since 1.1.0 (1372 lines), while keeping the legacy tables, old service-name resolution and shared-runtime reconciliation for upgrades.

Version 1.1.6 fixes the NY importer dropping unparsable fragments, mis-numbered lines, and rejected IPv6 targets. Creation rollback now covers entries whose command was applied but whose reply timed out, and late replies no longer confuse the next command. Cleanup tasks are dropped when their server is deleted, claimed exclusively between timer and reconnect retries, backed off after failures, and can be inspected or retried through admin endpoints. The overview now lists recent rules by creation time and shows complete counts for pending items and expiring servers.

Version 1.1.5 finishes the large-file split: the forwarding, server, settings, and tunnel pages plus the server/tunnel monitor views extract their state, models, and widgets into dedicated modules, and the Agent's WebSocket reporter is split into seven files by responsibility. Page behaviour and the agent protocol are unchanged.

Version 1.1.4 adds a dedicated forwarding overview endpoint so the dashboard no longer fetches the full rule list every 15 seconds. The traffic section now states what each figure counts and when it was updated; frontend API code is split by domain with leftover calls and demo fixtures for removed features deleted; regression tests cover paused-rule replay and repeated reconnects without duplicate services, and the PostgreSQL contract job now runs every PostgreSQL test.

Version 1.1.3 fixes runtime rollback when a multi-entry forward fails to create and adds persisted cleanup retries. Both bulk-import formats now show per-line warnings, rule names, and outcome totals; the overview reports data freshness and supports per-source retries; E2E navigation coverage and unified LF formatting are included.

Version 1.1.2 restores retained functionality that was accidentally removed during the forwarding-only cleanup: per-server monitoring detail access, HTTP / TLS / SOCKS protocol blocking, server latency and cycle traffic on the overview, expiry reminders, and the status theme development guide.

Version 1.1.1 restores the overview traffic statistics for the forwarding-only scope: per-server cycle traffic, cumulative forwarding traffic, 24-hour / 30-day / 12-month history charts, and a ranked list of forwarding rules by traffic.

Version 1.1.0 narrows the panel to a **private, forwarding-only tool**:

- Removed proxy-node/inbound/kernel functionality, including the Kernels tab under Servers.
- Removed subscriptions, user management, the normal-user portal, panel sharing/federation, and the inbound-dependent Relay page.
- New servers no longer require an IPv4, IPv6, or domain name. Once the Agent is installed, the panel detects and fills them in automatically.
- Detected values only fill empty fields; manually entered values are never overwritten.
- README, documentation, online demo, and registered API routes now match the forwarding-only scope.

See the [changelog](doc/changelog.md) for details.

## Retained functionality

- **Servers and Agent**: add servers, generate install commands, monitor online state, upgrade/roll back the Agent, tune the system, and track expirations.
- **Automatic address detection**: the Agent reports its hostname, FQDN domain, and interface addresses. The panel combines that data with the Agent WebSocket peer address and a public-IP probe to fill empty IPv4, IPv6, and domain fields.
- **Tunnels**: entry/exit servers, multi-hop chains, IPv4/IPv6 preference, tunnel diagnostics, and quality monitoring.
- **Forwarding rules**: TCP/UDP port forwarding, batch actions, ordering, import/export with per-line delivery warnings, traffic counters, diagnostics, and redeployment.
- **Forwarding engines**: Agent mode and nftables mode, with existing forwarding protocol support preserved.
- **Single-administrator mode**: one administrator account, with password, passkey, and GitHub sign-in.
- **Operations**: notifications, public status page, JSON/Gist backups, PostgreSQL, HTTPS installation, and in-panel upgrades.

## Removed scope

| Feature | Status |
| --- | --- |
| Proxy nodes/inbounds and Xray, sing-box, Snell, Mieru kernel management | Removed from UI and API |
| Subscriptions, node groups, subscription sources, and templates | Removed |
| Multi-user management, user portal, quotas, and per-user rule assignment | Removed |
| Panel sharing, federation, and remote-server import | Removed |
| Inbound-dependent Relay page | Removed |

Historical database tables and internal types needed by forwarding compatibility remain so existing deployments can upgrade safely, but removed features are no longer registered or exposed.

## Quick deployment

### 1. Install the panel

Requires Linux, Docker, and Docker Compose:

```bash
curl -L https://github.com/BBLB-Byte/FLYX-BBLB/releases/latest/download/panel_install.sh -o panel_install.sh \
  && chmod +x panel_install.sh \
  && ./panel_install.sh
```

Open `http://<panel-server-ip>:6366`. The initial credentials are `admin_user / admin_user`; change them immediately after the first sign-in.

The installer also provides update, uninstall, PostgreSQL migration, and HTTPS management menus. See [Install the panel](https://bblb-byte.github.io/FLYX-BBLB/guide/install).

### 2. Set the panel backend address

Open **Settings → Basic → Panel backend address** and enter an address reachable by Agents, for example:

```text
203.0.113.10:6365
panel.example.com:6365
```

### 3. Add a server and install the Agent

Open **Servers → New server**. Only the name is required; IPv4, IPv6, and domain may all be left blank. After creating the server, open **Install command** and run the generated command as root on the target Linux server.

When the Agent comes online, the panel fills in the detected address. You can still enter an address manually in the server editor at any time; manual values take precedence.

### 4. Create a tunnel and forwarding rule

1. Create an entry-to-exit tunnel on the **Tunnels** page. Multi-hop chains are supported.
2. Create a rule on the **Forwarding rules** page to forward an entry port to the destination address.
3. Enable, pause, diagnose, redeploy, and inspect traffic from the same page.

## Documentation

- [Concepts](https://bblb-byte.github.io/FLYX-BBLB/guide/concepts)
- [Quick start](https://bblb-byte.github.io/FLYX-BBLB/guide/getting-started)
- [Install the panel](https://bblb-byte.github.io/FLYX-BBLB/guide/install)
- [Install the Agent](https://bblb-byte.github.io/FLYX-BBLB/guide/agent)
- [Servers and automatic detection](https://bblb-byte.github.io/FLYX-BBLB/guide/servers)
- [Tunnels and forwarding rules](https://bblb-byte.github.io/FLYX-BBLB/guide/forward)
- [Backup and restore](https://bblb-byte.github.io/FLYX-BBLB/guide/backup)
- [FAQ](https://bblb-byte.github.io/FLYX-BBLB/guide/faq)

## Upgrading from 1.0.x

- Upgrade both the panel and Agent to 1.1.0. Automatic address detection uses the expanded Agent host facts.
- Existing databases can be reused without manual table cleanup.
- Node, subscription, user, and sharing entry points disappear after the upgrade; forwarding rules, tunnels, servers, and system settings are preserved.

## License and notice

- Licensed under GPLv3. See [LICENSE](LICENSE), [LICENSE-APACHE](LICENSE-APACHE), and [NOTICE](NOTICE).
- This project is intended for personal learning, research, and lawful network administration. You are responsible for complying with applicable laws and regulations.
