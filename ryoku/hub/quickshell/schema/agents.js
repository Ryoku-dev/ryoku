.pragma library

var title = "Agents & automation";
var lead = "Shape a bot's purpose and boundaries before it can act.";
var sections = [
    { id: "bots", title: "Bots" },
    { id: "controller", title: "Controller" },
    { id: "knowledge", title: "Knowledge & discovery" },
    { id: "permissions", title: "Permissions" },
    { id: "connections", title: "Vault & connections" },
    { id: "activity", title: "Activity" }
];
var rows = [
    { id: "bot-draft", section: "bots", label: "Draft a bot", template: true,
      detail: "Name, purpose and requested permissions. A local draft, not a created bot.",
      keywords: ["create", "name", "purpose", "scope", "pi.dev", "harness", "settings"] },
    { id: "controller-admin", section: "controller", label: "Controller administration", template: true,
      detail: "Bot creation, start, stop and delete require an agent engine.",
      keywords: ["master", "admin", "manage", "chat", "tasks", "overview"] },
    { id: "prowl", section: "knowledge", label: "Prowl", template: true,
      detail: "Planned code discovery with source references. Not connected to agents.",
      keywords: ["index", "code", "search", "references", "built in"] },
    { id: "ryoku-vault", section: "knowledge", label: "Ryoku vault", template: true,
      detail: "Planned access to the machine map and Ryoku guidance. No files read here.",
      keywords: ["system", "knowledge", "machine", "wiki", "memory"] },
    { id: "commands", section: "knowledge", label: "Command discovery", template: true,
      detail: "Planned discovery from authoritative command help, not guessed commands or flags.",
      keywords: ["cli", "flags", "help", "tools"] },
    { id: "permission-boundaries", section: "permissions", label: "User-granted boundaries", template: true,
      detail: "No permissions granted. The Controller cannot expand its own rights or bypass approvals.",
      keywords: ["root", "approval", "execution", "files", "network", "shell", "access"] },
    { id: "local-vault", section: "connections", label: "Local vault", template: true,
      detail: "Infisical is a local candidate requiring validation, not an installed integration.",
      keywords: ["secrets", "infisical", "credentials", "local"] },
    { id: "cloud-connections", section: "connections", label: "Cloud connections", template: true,
      detail: "Composio is planned and unvalidated. No accounts connected.",
      keywords: ["composio", "oauth", "cloud", "services"] },
    { id: "agent-activity", section: "activity", label: "Agent activity", template: true,
      detail: "No engine connected, no action records. Draft edits are not runtime activity.",
      keywords: ["history", "audit", "requested", "decisions", "verified", "outcomes", "approvals"] }
];
var related = ["shortcuts", "style"];

var knowledge = rows.filter(function (row) { return row.section === "knowledge"; });
