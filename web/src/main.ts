import pageList from "../pages.json";
import "./style.css";
import { get, Unreachable, type Health } from "./api";
import { button, h, skeleton } from "./dom";
import { statusView } from "./status";

interface Page {
  path: string;
  title: string;
  nav: boolean;
  ticket?: string;
  about?: string;
}

const pages: Page[] = pageList;
const byId = (id: string) => document.getElementById(id)!;
const main = byId("page");
const banner = byId("banner");
const nav = byId("nav");
const menu = byId("menu");

// Each visit gets a number, so a slow answer never replaces a newer page.
let visit = 0;

async function show(): Promise<void> {
  const mine = ++visit;
  const page = pages.find((p) => p.path === location.pathname);
  document.title = page && page.path !== "/" ? `${page.title} · FeedOptima` : page ? "FeedOptima" : "Page not found · FeedOptima";
  for (const link of nav.querySelectorAll("a")) {
    if (link.getAttribute("href") === page?.path) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  main.replaceChildren(...view(page));

  // Every visit checks the service, so a stopped service is noticed at once.
  try {
    const health = await get<Health>("/api/health");
    if (mine !== visit) return;
    banner.replaceChildren();
    if (health.database.state !== "ok" && page?.path !== "/status") main.replaceChildren(...databaseProblem(health));
    else if (page?.path === "/status") main.replaceChildren(...statusView(health, () => void show()));
  } catch (error) {
    if (mine !== visit) return;
    const text = error instanceof Unreachable ? "Can't reach the FeedOptima service" : (error as Error).message;
    banner.replaceChildren(h("p", {}, text), button("Retry", () => void show()));
    if (page?.path === "/status") main.replaceChildren(h("h1", {}, "System status"), h("p", {}, "Status will appear here once the service answers."));
  }
}

function view(page?: Page): Node[] {
  if (!page) {
    return [h("h1", {}, "Page not found"), h("p", {}, "There is no page at this address."), h("p", {}, h("a", { href: "/" }, "Go to the home page"))];
  }
  if (page.path === "/") return home();
  if (page.path === "/status") return [h("h1", {}, page.title), skeleton()];
  return [
    h("h1", {}, page.title),
    h("p", { class: "lead" }, page.about ?? ""),
    h("p", { class: "unbuilt" }, h("strong", {}, "Not built yet"), ` This page arrives with ${page.ticket}.`),
  ];
}

function home(): Node[] {
  const items = pages.filter((p) => p.nav && p.about).map((p) => h("li", {}, h("a", { href: p.path }, p.title), h("p", {}, p.about!)));
  return [
    h("h1", {}, "Good feed at the lowest cost"),
    h("p", { class: "lead" }, "Plan poultry, pig and fish feed from ingredients you can buy nearby."),
    h("ul", { class: "directory" }, ...items),
  ];
}

function databaseProblem(health: Health): Node[] {
  return [
    h("h1", {}, "The database can't be used"),
    h("p", { class: "lead" }, health.database.problem ?? ""),
    h("p", {}, "File: ", h("code", {}, health.database.path)),
    h("p", {}, "Fix or move the file, restart FeedOptima, then try again."),
    button("Try again", () => void show()),
  ];
}

function closeMenu(): void {
  menu.setAttribute("aria-expanded", "false");
}

nav.append(...pages.filter((p) => p.nav).map((p) => h("a", { href: p.path }, p.title)));
menu.addEventListener("click", () => menu.setAttribute("aria-expanded", String(menu.getAttribute("aria-expanded") !== "true")));

// Follow links inside the app without a reload. Leave new-tab clicks alone.
document.addEventListener("click", (event) => {
  const link = (event.target as Element).closest("a");
  if (!link || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
  if (link.origin !== location.origin || link.getAttribute("href")?.startsWith("#")) return;
  event.preventDefault();
  if (link.pathname !== location.pathname) history.pushState(null, "", link.pathname);
  closeMenu();
  scrollTo(0, 0);
  void show();
  main.focus();
});
addEventListener("popstate", () => void show());

void show();
