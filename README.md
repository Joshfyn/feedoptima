# FeedOptima

Finds the lowest-cost feed recipe for poultry, pigs and fish from local ingredients, and plans where to buy them. All market, supplier and order data is simulated.

This is the first stage: the web app shell (FO-101), and the database with its sample data (FO-102). Pages that are not built yet name the ticket they arrive with. Open System status to see the database.

## Run it

You need Go 1.26 or newer, Node 20 or newer, and `make`. The Go dependencies are included in `vendor`, so Go downloads no modules.

    make run

Open http://localhost:8080. Press Ctrl+C to stop.

| Setting | Default | Meaning |
| --- | --- | --- |
| `FEEDOPTIMA_PORT` | `8080` | Port to listen on |
| `FEEDOPTIMA_DATA_DIR` | `data` | Folder for the SQLite file |
| `FEEDOPTIMA_HOST` | `127.0.0.1` | Address to listen on. There is no login, so keep the default unless you trust the network. |

## Test it

    make test   # Go tests
    make e2e    # browser tests, downloads Chromium the first time

## Layout

- `cmd/feedoptima`: starts the service
- `internal/api`: JSON API and page serving
- `internal/store`: SQLite database and migrations
- `internal/seed`: sample data, with editable tables in `data/*.csv`
- `internal/{solver,formulate,money,market,orders}`: placeholders for later tickets
- `web`: TypeScript frontend, built into the Go binary. `web/pages.json` lists the pages.
- `e2e`: Playwright tests
- `vendor`: Go dependencies, with their licenses. Do not edit it by hand.

## Sample data

A new database is filled on first start: 2,050 ingredients (60 typed in, 1,990 generated to test scale), 12 animal profiles, 12 baseline feeds and 520 suppliers. To start again, stop the service and delete the `data` folder.

- **Nothing in it is real contact data.** Suppliers have names like "Sample Oil Mill 001", addresses like `user1@example.com` and phone numbers like `1234990001`.
- **Nutrient values, targets and prices are approximate.** They are for development. An animal nutritionist must check them before any recipe is fed to animals.

API errors always look like `{"code": "...", "message": "...", "field": "..."}`, where `field` is optional.

## License

[MIT](LICENSE)
