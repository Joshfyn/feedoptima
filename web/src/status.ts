import { get, post, type Attempt, type Health, type Schema } from "./api";
import { button, facts, h, skeleton, table } from "./dom";

export function statusView(health: Health, again: () => void): Node[] {
  const db = health.database;
  const ready = db.state === "ok";
  return [
    h("h1", {}, "System status"),
    facts(["Service", "Running", true], ["Version", health.version], ["Commit", health.commit], ["Database", ready ? "Ready" : `Not working. ${db.problem ?? ""}`, ready]),
    button("Check again", again),
    h("h2", {}, "Database"),
    facts(["File", db.path], ...(db.engine ? [["SQLite", db.engine] as [string, string]] : [])),
    ...(ready ? [schemaPanel()] : []),
  ];
}

function schemaPanel(): HTMLElement {
  const panel = h("div", {}, skeleton());
  const load = async () => {
    panel.replaceChildren(skeleton());
    try {
      panel.replaceChildren(...schemaView(await get<Schema>("/api/schema")));
    } catch {
      panel.replaceChildren(h("p", {}, "Couldn't load the database details."), button("Retry", () => void load()));
    }
  };
  void load();
  return panel;
}

function schemaView(schema: Schema): Node[] {
  const onOff = (on: boolean) => (on ? "On" : "Off");
  return [
    facts(
      ["Schema version", String(schema.version)],
      ["Foreign keys", onOff(schema.foreign_keys), schema.foreign_keys],
      ["Event log protection", onOff(schema.event_log_protected), schema.event_log_protected],
      ["Money columns", schema.money_ok ? "All whole kobo" : "Problem found", schema.money_ok],
    ),
    selfTest(),
    table("Tables", ["Table", "Rows"], schema.tables.map((t) => [t.name, t.rows.toLocaleString("en")])),
    table(
      "Money columns",
      ["Column", "Type", "Unit"],
      schema.money_columns.map((c) => [`${c.table}.${c.column}`, c.ok ? c.type : `${c.type} (not safe for money)`, "kobo"]),
    ),
  ];
}

function selfTest(): HTMLElement {
  const result = h("div", { role: "status" });
  const run = button("Run schema self-test", async () => {
    run.setAttribute("disabled", "");
    result.replaceChildren(h("p", {}, "Testing"));
    try {
      const attempts = await post<Attempt[]>("/api/schema/self-test");
      result.replaceChildren(facts(...attempts.map((a): [string, string, boolean] => [a.name, a.blocked ? "Blocked" : "Accepted, which is wrong", a.blocked])));
    } catch {
      result.replaceChildren(h("p", {}, "The self-test couldn't run. Try again."));
    }
    run.removeAttribute("disabled");
  });
  return h("div", {}, run, h("p", { class: "hint" }, "Tries to save three things the database must refuse. Nothing is kept."), result);
}
